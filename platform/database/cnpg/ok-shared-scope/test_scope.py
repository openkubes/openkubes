#!/usr/bin/env python3
"""Offline fixtures for the pinned renderer and CNPG scope transitions."""
import copy
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import unittest
from types import SimpleNamespace
from unittest.mock import Mock, patch

from render import DATABASE_NS, OPERATOR, OPERATOR_NS, SCOPE_NAME, WATCH, manager, one, render, upstream
from rollout import BINDING, CONFIG, DEPLOY, ORIGIN, ROLE, Kubectl, Refusal, Scope

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parents[3]
MANIFEST = pathlib.Path(os.environ["CNPG_TEST_MANIFEST"])
SOURCE = upstream(MANIFEST.read_bytes())
UID = "11111111-2222-3333-4444-555555555555"


def obj_with_id(obj):
    obj = copy.deepcopy(obj)
    meta = obj["metadata"]
    meta.update(uid="id-" + meta["name"], resourceVersion="42")
    return obj


def simple_obj(kind, name, namespace=None, **rest):
    meta = {"name": name}
    if namespace is not None:
        meta["namespace"] = namespace
    return obj_with_id({"kind": kind, "metadata": meta, **rest})


def expanded(rules):
    return {(g, r, v, tuple(rule.get("resourceNames", []))) for rule in rules
            for g in rule["apiGroups"] for r in rule["resources"] for v in rule["verbs"]}


class Fake:
    def __init__(self, state="baseline"):
        self.args = SimpleNamespace(cluster_uid=UID, timeout=1)
        scope = Scope(self, SOURCE)
        self.calls = []
        self.writes = []
        self.objects = {(None, "namespace/kube-system"): simple_obj("Namespace", "kube-system")}
        self.objects[None, "namespace/kube-system"]["metadata"]["uid"] = UID
        for ns in (*DATABASE_NS, OPERATOR_NS):
            self.objects[None, f"namespace/{ns}"] = simple_obj("Namespace", ns, status={"phase": "Active"})
        self.objects[None, "crd"] = {"items": [obj_with_id(d) for d in SOURCE if d["kind"] == "CustomResourceDefinition"] if state != "clean" else []}
        for resource in scope.crds:
            self.objects[None, resource] = {"items": []}
        if state != "clean":
            self.objects[OPERATOR_NS, DEPLOY] = obj_with_id(one(scope.operator if state == "scoped" else SOURCE, "Deployment", OPERATOR))
            env = manager(self.objects[OPERATOR_NS, DEPLOY])["env"]
            next(x for x in env if x["name"] == "OPERATOR_NAMESPACE")["valueFrom"]["fieldRef"]["apiVersion"] = "v1"
            self.objects[None, ROLE] = obj_with_id(scope.narrow if state == "scoped" else scope.broad)
            self.objects[None, BINDING] = obj_with_id(scope.binding)
            self.objects[None, "clusters.postgresql.cnpg.io"]["items"].append(simple_obj("Cluster", "console", DATABASE_NS[1]))
        if state == "scoped":
            for want in scope.prereqs:
                want = obj_with_id(want)
                meta = want["metadata"]
                meta["annotations"] = {ORIGIN: "existing"}
                self.objects[meta["namespace"], f"{want['kind'].lower()}/{meta['name']}"] = want

    def get(self, resource, namespace=None, optional=False, all_namespaces=False):
        self.calls.append((resource, namespace, all_namespaces))
        if optional:
            return self.objects.get((namespace, resource))
        return self.objects[namespace, resource]

    def create(self, docs):
        for obj in docs:
            obj = obj_with_id(obj)
            meta = obj["metadata"]
            if obj["kind"] == "CustomResourceDefinition":
                self.objects[None, "crd"]["items"].append(obj)
            else:
                key = (meta.get("namespace"), f"{obj['kind'].lower()}/{meta['name']}")
                if key in self.objects:
                    raise AssertionError(f"refusing duplicate fixture create: {key}")
                self.objects[key] = obj
            self.writes.append(("create", obj["kind"], meta["name"]))

    def patch(self, resource, obj, ops, namespace=None):
        doc = self.objects[namespace, resource]
        for op in ops:
            path = op["path"].split("/")[1:]
            node = doc
            for segment in path[:-1]:
                node = node[int(segment)] if isinstance(node, list) else node[segment]
            if op["op"] == "test":
                assert node[path[-1]] == op["value"]
            else:
                node[path[-1]] = copy.deepcopy(op["value"])
        self.writes.append(("patch", resource, copy.deepcopy(ops[-1]["value"])))

    def run(self, *argv, **kwargs):
        if argv[0] == "delete":
            _, ns, kind, name = argv[2].rsplit("/", 3)
            old = self.objects.pop((ns, f"{kind.removesuffix('s')}/{name}"))
            assert json.loads(kwargs["stdin"])["preconditions"] == {
                k: old["metadata"][k] for k in ("uid", "resourceVersion")}
            self.writes.append(("delete", kind, name))
        else:
            assert argv[0] == "wait", argv


class Renderer(unittest.TestCase):
    def test_invalid_input_is_silent(self):
        with tempfile.TemporaryDirectory() as directory:
            valid_but_unpinned = pathlib.Path(directory) / "unpinned.yaml"
            valid_but_unpinned.write_bytes(MANIFEST.read_bytes() + b"\n")
            for inp in ("/missing.yaml", "/dev/null", str(HERE / "README.md"), str(valid_but_unpinned)):
                with self.subTest(inp=inp):
                    p = subprocess.run([sys.executable, str(HERE / "render.py"), "operator", inp], capture_output=True, timeout=5)
                    self.assertNotEqual(p.returncode, 0)
                    self.assertEqual(p.stdout, b"")

    def test_only_expected_documents_are_modified(self):
        prerequisites, operator = render(SOURCE)
        self.assertEqual(len(operator), len(SOURCE))
        allowed = {("Deployment", OPERATOR), ("ClusterRole", "cnpg-manager")}
        for old, new in zip(SOURCE, operator):
            key = (old["kind"], old["metadata"]["name"])
            if key not in allowed:
                self.assertEqual(old, new)
        dep = copy.deepcopy(one(operator, "Deployment", OPERATOR))
        self.assertEqual(manager(dep)["env"].pop(), {"name": WATCH, "value": "keycloak,openkubes-console"})
        self.assertEqual(dep, one(SOURCE, "Deployment", OPERATOR))
        self.assertEqual(len(prerequisites), 6)
        global_rules = expanded(one(operator, "ClusterRole", "cnpg-manager")["rules"])
        self.assertEqual(global_rules, {
            (group, resource, verb, names)
            for group, resource, verbs, names in (
                ("", "nodes", ("get", "list", "watch"), ()),
                ("postgresql.cnpg.io", "clusterimagecatalogs", ("get", "list", "watch"), ()),
                ("admissionregistration.k8s.io", "mutatingwebhookconfigurations", ("get", "patch"), ("cnpg-mutating-webhook-configuration",)),
                ("admissionregistration.k8s.io", "validatingwebhookconfigurations", ("get", "patch"), ("cnpg-validating-webhook-configuration",)),
            ) for verb in verbs})
        broad = expanded(one(SOURCE, "ClusterRole", "cnpg-manager")["rules"])
        broad_cluster = {(g, r, v, ()) for g, r, v, _ in global_rules}
        for ns in DATABASE_NS:
            role, = (d for d in prerequisites if d["kind"] == "Role" and d["metadata"]["namespace"] == ns)
            self.assertEqual(expanded(role["rules"]), broad - broad_cluster)
        own, = (d for d in prerequisites if d["kind"] == "Role" and d["metadata"]["namespace"] == OPERATOR_NS)
        self.assertEqual({resource for _, resource, _, _ in expanded(own["rules"])},
                         {"configmaps", "secrets", "services", "events", "deployments", "leases", "endpointslices"})
        self.assertLess(expanded(own["rules"]), broad - broad_cluster)
        for binding in (d for d in prerequisites if d["kind"] == "RoleBinding"):
            self.assertEqual(binding["subjects"], [{"kind": "ServiceAccount", "name": "cnpg-manager", "namespace": OPERATOR_NS}])
            self.assertEqual(binding["roleRef"]["name"], SCOPE_NAME)

    def test_existing_env_refused(self):
        source = copy.deepcopy(SOURCE)
        manager(one(source, "Deployment", OPERATOR))["env"].append({"name": WATCH, "value": ",".join(DATABASE_NS)})
        with self.assertRaisesRegex(ValueError, "already includes"):
            render(source)


class Transition(unittest.TestCase):
    def fixture(self, state="baseline"):
        kube = Fake(state)
        scope = Scope(kube, SOURCE)
        scope.wait_healthy = Mock()
        scope.leader = Mock(return_value="leader")
        return kube, scope

    def test_clean_scoped_from_first_start(self):
        kube, scope = self.fixture("clean")
        scope.apply()
        self.assertEqual(scope.preflight()[0], "scoped")
        self.assertEqual(kube.writes[-1], ("create", "Deployment", OPERATOR))
        self.assertTrue(all(op[0] == "create" for op in kube.writes))
        self.assertEqual(kube.objects[None, ROLE]["rules"], scope.narrow["rules"])
        self.assertEqual(scope.wait_healthy.call_count, 1)
        kube.writes.clear()
        with self.assertRaisesRegex(Refusal, "no verified broad"):
            scope.rollback()
        self.assertFalse(kube.writes)

    def test_upgrade_and_rollback_order(self):
        kube, scope = self.fixture()
        seen = []
        scope.wait_healthy.side_effect = lambda scoped, *_args, **_kw: seen.append((scoped, len(kube.writes)))
        scope.apply()
        self.assertEqual(seen, [(False, 0), (True, 7), (True, 9)])
        self.assertEqual([x[1] for x in kube.writes[6:]], [DEPLOY, ROLE, DEPLOY])
        kube.writes.clear()
        seen.clear()
        scope.rollback()
        self.assertEqual(seen, [(False, 2)])
        self.assertEqual([x[1] for x in kube.writes[:2]], [ROLE, DEPLOY])
        self.assertEqual(next(x for x in kube.writes[1][2] if x["name"] == "OPERATOR_NAMESPACE")
                         ["valueFrom"]["fieldRef"]["apiVersion"], "v1")
        self.assertEqual([x[0] for x in kube.writes[2:]], ["delete"] * 6)
        self.assertEqual(scope.preflight()[0], "baseline")

    def test_repeat_no_persisted_writes(self):
        kube, scope = self.fixture("scoped")
        scope.apply()
        self.assertFalse(kube.writes)
        self.assertEqual(scope.wait_healthy.call_count, 1)

    def test_outside_cluster_image_catalog_is_not_a_namespaced_resource(self):
        kube, scope = self.fixture()
        scope.preflight()
        self.assertNotIn(("clusterimagecatalogs.postgresql.cnpg.io", None, True), kube.calls)

    def test_preflight_refusals(self):
        def change_inventory(k, objs):
            k.objects[None, "clusters.postgresql.cnpg.io"] = {"items": objs}

        def set_crd(k, docs):
            k.objects[None, "crd"]["items"] = docs

        def foreign_scope(k):
            for ns in (*DATABASE_NS, OPERATOR_NS):
                for kind in ("role", "rolebinding"):
                    k.objects[ns, f"{kind}/{SCOPE_NAME}"]["metadata"]["annotations"][ORIGIN] = "foreign"

        for name, state, mutate in (
            ("wrong UID", "baseline", lambda k: k.objects[None, "namespace/kube-system"]["metadata"].update(uid="wrong")),
            ("inactive namespace", "baseline", lambda k: k.objects[None, "namespace/keycloak"]["status"].update(phase="Terminating")),
            ("partial discovery", "baseline", lambda k: set_crd(k, k.objects[None, "crd"]["items"][:1])),
            ("foreign CRD", "baseline", lambda k: k.objects[None, "crd"]["items"].append(simple_obj("CustomResourceDefinition", "foreign", spec={"group":"postgresql.cnpg.io", "scope":"Namespaced"}))),
            ("null inventory", "baseline", lambda k: change_inventory(k, None)),
            ("wrong inventory type", "baseline", lambda k: change_inventory(k, "Cluster")),
            ("outside Cluster", "baseline", lambda k: change_inventory(k, [simple_obj("Cluster", "lab", "outside")])),
            ("reserved Cluster", "baseline", lambda k: change_inventory(k, [simple_obj("Cluster", SCOPE_NAME, DATABASE_NS[0])])),
            ("conflicting configmap", "baseline", lambda k: k.objects.update({(OPERATOR_NS, f"configmap/{CONFIG}"): simple_obj("ConfigMap", CONFIG, OPERATOR_NS, data={WATCH: ""})})),
            ("conflicting secret", "baseline", lambda k: k.objects.update({(OPERATOR_NS, f"secret/{CONFIG}"): simple_obj("Secret", CONFIG, OPERATOR_NS, data={WATCH: None})})),
            ("null config data", "baseline", lambda k: k.objects.update({(OPERATOR_NS, f"configmap/{CONFIG}"): simple_obj("ConfigMap", CONFIG, OPERATOR_NS, data=None)})),
            ("conflicting env", "baseline", lambda k: manager(k.objects[OPERATOR_NS, DEPLOY])["env"].append({"name": WATCH, "value": "zot"})),
            ("valueFrom env", "baseline", lambda k: manager(k.objects[OPERATOR_NS, DEPLOY])["env"].append({"name": WATCH, "valueFrom": {}})),
            ("duplicate env", "scoped", lambda k: manager(k.objects[OPERATOR_NS, DEPLOY])["env"].append({"name": WATCH, "value": ",".join(DATABASE_NS)})),
            ("foreign binding", "baseline", lambda k: k.objects[None, BINDING].update(subjects=[])),
            ("extra rule", "scoped", lambda k: k.objects[None, ROLE]["rules"].append({"apiGroups": [""], "resources": ["secrets"], "verbs": ["get"]})),
            ("stale role", "scoped", lambda k: k.objects[DATABASE_NS[0], f"role/{SCOPE_NAME}"]["metadata"].update(annotations={ORIGIN: "foreign"})),
            ("foreign scope", "scoped", foreign_scope),
            ("controller-owned role", "scoped", lambda k: k.objects[DATABASE_NS[0], f"role/{SCOPE_NAME}"]["metadata"].update(ownerReferences=[{"name": "another"}])),
            ("drifted RoleBinding", "scoped", lambda k: k.objects[DATABASE_NS[0], f"rolebinding/{SCOPE_NAME}"].update(subjects=[])),
            ("partially scoped", "scoped", lambda k: k.objects.pop((DATABASE_NS[0], f"role/{SCOPE_NAME}"))),
            ("partial boot", "baseline", lambda k: k.objects.pop((None, ROLE))),
            ("orphan pinned object", "clean", lambda k: k.objects.update({(OPERATOR_NS, "serviceaccount/cnpg-manager"): obj_with_id(one(SOURCE, "ServiceAccount", "cnpg-manager"))})),
        ):
            with self.subTest(name=name):
                kube, scope = self.fixture(state)
                mutate(kube)
                with self.assertRaises(Refusal):
                    scope.apply()
                self.assertFalse(kube.writes)

    def test_rollback_refuses_new_outside_object(self):
        kube, scope = self.fixture("scoped")
        kube.objects[None, "clusters.postgresql.cnpg.io"]["items"].append(simple_obj("Cluster", "new", "outside"))
        with self.assertRaisesRegex(Refusal, "outside"):
            scope.rollback()
        self.assertFalse(kube.writes)

    def test_make_shared_teardown_does_not_delete_second_database(self):
        # Inspect the actual scoped branch, without Make prerequisites, git or kubectl.
        makefile = (ROOT / "platform/identity/keycloak/Makefile").read_text()
        teardown = makefile.split("\nteardown-database:", 1)[1].split("\nteardown-vso-wiring:", 1)[0]
        safe, legacy = teardown.split("\nelse\n", 1)
        self.assertIn("delete cluster.postgresql.cnpg.io/keycloak-db -n keycloak", safe)
        self.assertNotIn("CNPG_MANIFEST", safe)
        self.assertIn('delete -f "$(CNPG_MANIFEST)"', legacy)
        parent = makefile.split("\nteardown:", 1)[1]
        self.assertLess(parent.index("Full teardown is disabled on ok-shared"), parent.index("teardown-keycloak"))
        if not shutil.which("make"):
            self.skipTest("GNU Make not available for the two-database teardown simulation")
        with tempfile.TemporaryDirectory() as temp:
            directory = pathlib.Path(temp)
            keycloak = directory / "keycloak-db"
            console = directory / "ok-console-db"
            for db in (keycloak, console):
                db.touch()
            kubectl = directory / "kubectl"
            kubectl.write_text('''#!/bin/bash
set -eu
shift 2
if [[ $* == 'get namespace kube-system -o jsonpath={.metadata.uid}' ]]; then
    printf '%s' "$FIXTURE_UID"
elif [[ $* == 'delete cluster.postgresql.cnpg.io/keycloak-db -n keycloak --wait=true' ]]; then
    rm -- "$FIXTURE_DIR/keycloak-db"
else
    exit 7
fi
''')
            kubectl.chmod(0o700)
            recipe = "SHELL := /bin/bash\nteardown-database:" + teardown + "\nrequire-inputs require-tools require-confirm require-cnpg: ; @true\n"
            args = ["make", "-f", "-", "teardown-database", "CLUSTER=ok-shared", "KUBECONFIG=fixture",
                    f"KUBECTL={kubectl}", f"CNPG_SCOPE_UID={UID}"]
            env = dict(os.environ, FIXTURE_UID=UID, FIXTURE_DIR=temp)
            rejected = subprocess.run(args + ["NAMESPACE=openkubes-console", "CNPG_CLUSTER=ok-console-db"],
                                      input=recipe, text=True, capture_output=True, env=env, timeout=5)
            self.assertNotEqual(rejected.returncode, 0)
            self.assertTrue(keycloak.exists() and console.exists())
            accepted = subprocess.run(args + ["NAMESPACE=keycloak", "CNPG_CLUSTER=keycloak-db"],
                                      input=recipe, text=True, capture_output=True, env=env, timeout=5)
            self.assertEqual(accepted.returncode, 0, accepted.stderr)
            self.assertFalse(keycloak.exists())
            self.assertTrue(console.exists())


class Health(unittest.TestCase):
    def fixture(self):
        kube = Mock()
        kube.args.timeout = 10
        leader = f"{OPERATOR}-abc-xyz"
        prior = simple_obj("Cluster", "console", "openkubes-console", status={"operatorCertificateFingerprint": "old"})
        pod = simple_obj("Pod", leader, OPERATOR_NS, status={"conditions": [{"type": "Ready", "status": "True"}]})
        ready = copy.deepcopy(prior)
        ready["status"] = {"operatorCertificateFingerprint": "new", "phase": "Cluster in healthy state",
                           "conditions": [{"type": "Ready", "status": "True"}]}
        kube.get.side_effect = lambda resource, *_args: {f"pod/{leader}": pod, "clusters.postgresql.cnpg.io/console": ready}[resource]
        self.record = {"msg": "Listening for changes", "watchNamespaces": list(DATABASE_NS)}
        self.metric = 'controller_runtime_reconcile_total{controller="cluster",result="success"} 1\n'
        kube.run.side_effect = lambda action, *_args, **_kw: {"logs": json.dumps(self.record), "get": self.metric}.get(action, "")
        scope = Scope(kube, SOURCE)
        scope.leader = Mock(return_value=leader + "_unique")
        return scope, {(DATABASE_NS[1], "console"): prior}

    def test_checks_watch_scope_and_admission(self):
        scope, prior = self.fixture()
        scope.wait_healthy(True, "older", prior, fresh=True)
        admission = [o for o in scope.k.run.call_args_list if o.args[0] == "create"]
        self.assertEqual(len(admission), 2)
        self.assertTrue(all("--dry-run=server" in o.args for o in admission))
        self.assertTrue(admission[1].kwargs["expect_webhook_rejection"])
        self.record["watchNamespaces"].append("zot")
        with self.assertRaisesRegex(Refusal, "watch scope"):
            scope.wait_healthy(True, "older", prior, fresh=True)

    @patch("time.sleep")
    @patch("time.monotonic", side_effect=[0, 1, 2, 3, 11])
    def test_ready_cluster_does_not_count_without_completed_reconcile(self, _clock, _sleep):
        scope, prior = self.fixture()
        self.metric = 'controller_runtime_reconcile_total{controller="cluster",result="requeue"} 1\n'
        with self.assertRaisesRegex(Refusal, "complete a Cluster reconciliation"):
            scope.wait_healthy(True, "older", prior, fresh=True)


class Transport(unittest.TestCase):
    @patch("subprocess.run")
    def test_ignore_not_found_is_not_a_failed_get(self, run):
        kube = Kubectl(SimpleNamespace(kubectl="stub", kubeconfig="fixture"))
        run.return_value = SimpleNamespace(returncode=0, stdout="", stderr="")
        self.assertIsNone(kube.get(ROLE, optional=True))
        run.return_value = SimpleNamespace(returncode=1, stdout="", stderr="denied")
        with self.assertRaises(Refusal):
            kube.get(ROLE, optional=True)
        run.return_value = SimpleNamespace(returncode=0, stdout="null", stderr="")
        with self.assertRaises(Refusal):
            kube.get(ROLE, optional=True)


if __name__ == "__main__":
    unittest.main()
