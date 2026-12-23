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
import threading
import unittest
from concurrent.futures import ThreadPoolExecutor
from types import SimpleNamespace
from unittest.mock import Mock, call, patch

from admission import Admission, AS_OPERATOR, META_MESSAGE, POLICY_NAME, USER, WEBHOOK_MESSAGE, WEBHOOK_TYPES, canonical_webhook, policy_documents
from render import DATABASE_NS, OPERATOR, OPERATOR_NS, SCOPE_NAME, WATCH, manager, one, render, upstream
from rollout import BINDING, COMPLETE, CONFIG, DEPLOY, ORIGIN, ROLE, Kubectl, Refusal, Scope, main, require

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


def with_policy_api_defaults(obj):
    if obj["kind"] == "ValidatingAdmissionPolicy":
        match = obj["spec"]["matchConstraints"]
        match.setdefault("namespaceSelector", {})
        match.setdefault("objectSelector", {})
    return obj


def simple_obj(kind, name, namespace=None, **rest):
    meta = {"name": name}
    if namespace is not None:
        meta["namespace"] = namespace
    return obj_with_id({"kind": kind, "metadata": meta, **rest})


def expanded(rules):
    return {(g, r, v, tuple(rule.get("resourceNames", []))) for rule in rules
            for g in rule["apiGroups"] for r in rule["resources"] for v in rule["verbs"]}


class Interrupted(Exception):
    pass


class Fake:
    def __init__(self, state="baseline"):
        self.args = SimpleNamespace(cluster_uid=UID, timeout=1)
        scope = Scope(self, SOURCE)
        self.calls = []
        self.writes = []
        self.generation = 1
        self.interrupt_at = None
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
            for kind, doc in scope.guard.pinned_webhooks.items():
                self.objects[None, f"{kind.lower()}/{doc['metadata']['name']}"] = obj_with_id(doc)
            self.objects[None, "clusters.postgresql.cnpg.io"]["items"].append(simple_obj("Cluster", "console", DATABASE_NS[1]))
        if state == "scoped":
            self.objects[OPERATOR_NS, DEPLOY]["metadata"]["annotations"] = {COMPLETE: scope.digest}
            for want in scope.guard.policy:
                want = with_policy_api_defaults(obj_with_id(want))
                want["metadata"]["annotations"] = {ORIGIN: "existing"}
                self.objects[None, f"{want['kind'].lower()}/{POLICY_NAME}"] = want
            for want in scope.prereqs:
                want = obj_with_id(want)
                meta = want["metadata"]
                meta["annotations"] = {ORIGIN: "existing"}
                self.objects[meta["namespace"], f"{want['kind'].lower()}/{meta['name']}"] = want

    def record(self, *event):
        self.writes.append(event)
        if self.interrupt_at == len(self.writes):
            raise Interrupted(event)

    def get(self, resource, namespace=None, optional=False, all_namespaces=False):
        self.calls.append((resource, namespace, all_namespaces))
        def ready_cluster(obj):
            return dict(obj, status={"operatorCertificateFingerprint": f"cert-{self.generation}",
                                    "phase": "Cluster in healthy state", "conditions": [{"type": "Ready", "status": "True"}]})
        if resource == "lease/db9c8771.cnpg.io":
            return simple_obj("Lease", "db9c8771.cnpg.io", namespace,
                              spec={"holderIdentity": f"{OPERATOR}-abc-{self.generation}_lock"})
        if resource.startswith("pod/"):
            return simple_obj("Pod", resource.split("/")[1], namespace,
                              spec=self.objects[OPERATOR_NS, DEPLOY]["spec"]["template"]["spec"],
                              status={"conditions": [{"type": "Ready", "status": "True"}]})
        if resource == "clusters.postgresql.cnpg.io":
            obj = self.objects[namespace, resource]
            if isinstance(obj.get("items"), list):
                return {"items": [ready_cluster(o) for o in obj["items"]]}
        if resource.startswith("clusters.postgresql.cnpg.io/"):
            name = resource.split("/")[1]
            return ready_cluster(next(o for o in self.objects[None, "clusters.postgresql.cnpg.io"]["items"]
                                      if o["metadata"]["namespace"] == namespace and o["metadata"]["name"] == name))
        if optional:
            return copy.deepcopy(self.objects.get((namespace, resource)))
        return copy.deepcopy(self.objects[namespace, resource])

    def create(self, docs):
        for obj in docs:
            obj = with_policy_api_defaults(obj_with_id(obj))
            meta = obj["metadata"]
            if obj["kind"] == "CustomResourceDefinition":
                self.objects[None, "crd"]["items"].append(obj)
            else:
                key = (meta.get("namespace"), f"{obj['kind'].lower()}/{meta['name']}")
                if key in self.objects:
                    raise AssertionError(f"refusing duplicate fixture create: {key}")
                self.objects[key] = obj
            if obj["kind"] == "Deployment":
                self.generation += 1
            self.record("create", obj["kind"], meta["name"])

    def patch(self, resource, obj, ops, namespace=None):
        doc = self.objects[namespace, resource]
        assert doc["metadata"]["resourceVersion"] == obj["metadata"]["resourceVersion"]
        for op in ops:
            path = op["path"].split("/")[1:]
            node = doc
            for segment in path[:-1]:
                node = node[int(segment)] if isinstance(node, list) else node[segment]
            if op["op"] == "test":
                assert node[path[-1]] == op["value"]
            else:
                node[path[-1]] = copy.deepcopy(op["value"])
        if resource == DEPLOY and ops[-1]["path"].startswith("/spec/template/"):
            self.generation += 1
        self.record("patch", resource, copy.deepcopy(ops[-1]["value"]))

    def run(self, *argv, **kwargs):
        if argv[0] == "delete":
            _, ns, kind, name = argv[2].rsplit("/", 3)
            singular = kind.removesuffix('s')
            if kind.startswith("validatingadmissionpolic"):
                ns = None
                if kind == "validatingadmissionpolicies":
                    singular = "validatingadmissionpolicy"
            old = self.objects.pop((ns, f"{singular}/{name}"))
            assert json.loads(kwargs["stdin"])["preconditions"] == {
                k: old["metadata"][k] for k in ("uid", "resourceVersion")}
            self.record("delete", kind, name)
        elif argv[0] == "logs":
            env = manager(self.objects[OPERATOR_NS, DEPLOY])["env"]
            if any(e["name"] == WATCH for e in env):
                return json.dumps({"msg": "Listening for changes", "watchNamespaces": list(DATABASE_NS)})
            return json.dumps({"msg": "Listening for changes on all namespaces"})
        elif argv[:2] == ("get", "--raw"):
            return 'controller_runtime_reconcile_total{controller="cluster",result="success"} 1\n'
        elif argv[0] == "create":
            assert "--dry-run=server" in argv
        else:
            assert argv[0] in ("wait", "rollout"), argv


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
        self.assertEqual(expanded(own["rules"]), {
            (g, r, verb, ()) for g, r, verbs in (
                ("", "configmaps", "get list watch"), ("", "secrets", "create get list patch update watch"),
                ("", "services", "get list update watch"), ("", "events", "create patch"),
                ("apps", "deployments", "list"), ("coordination.k8s.io", "leases", "create get update"),
                ("discovery.k8s.io", "endpointslices", "get list watch"),
            ) for verb in verbs.split()})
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
        return kube, self.instrument(kube)

    def instrument(self, kube):
        scope = Scope(kube, SOURCE)
        scope.wait_healthy = Mock(wraps=scope.wait_healthy)
        scope.guard.single_apiserver = Mock()
        scope.guard.pod_security = Mock()
        scope.guard.service_accounts = Mock()
        scope.guard.prove = Mock()
        return scope

    def test_clean_scoped_from_first_start(self):
        kube, scope = self.fixture("clean")
        scope.apply()
        self.assertEqual(scope.preflight()[0], "scoped")
        self.assertEqual(kube.writes[-2], ("create", "Deployment", OPERATOR))
        self.assertTrue(all(op[0] == "create" for op in kube.writes[:-1]))
        self.assertEqual(kube.writes[-1], ("patch", DEPLOY, {COMPLETE: scope.digest}))
        self.assertEqual(kube.objects[None, ROLE]["rules"], scope.narrow["rules"])
        self.assertEqual(scope.wait_healthy.call_count, 1)
        self.assert_apply_checks(scope)
        kube.writes.clear()
        with self.assertRaisesRegex(Refusal, "no verified broad"):
            scope.rollback()
        self.assertFalse(kube.writes)

    def assert_apply_checks(self, scope):
        scope.guard.single_apiserver.assert_called_once_with()
        scope.guard.pod_security.assert_called_once_with()
        self.assertEqual(scope.guard.service_accounts.call_args_list, [call(), call(operator=True)])
        scope.guard.prove.assert_called_once_with(scope.k.args.timeout)

    def test_upgrade_and_rollback_order(self):
        kube, scope = self.fixture()
        seen = []
        original = scope.wait_healthy._mock_wraps
        def verify(scoped, *args, **kwargs):
            seen.append((scoped, len(kube.writes)))
            return original(scoped, *args, **kwargs)
        scope.wait_healthy.side_effect = verify
        scope.apply()
        self.assertEqual(seen, [(False, 0), (True, 9), (True, 11)])
        self.assert_apply_checks(scope)
        self.assertEqual([x[1] for x in kube.writes[6:]], ["ValidatingAdmissionPolicy", "ValidatingAdmissionPolicyBinding", DEPLOY, ROLE, DEPLOY, DEPLOY])
        kube.writes.clear()
        seen.clear()
        scope.rollback()
        self.assertEqual(seen, [(False, 3)])
        self.assertEqual([x[1] for x in kube.writes[:3]], [DEPLOY, ROLE, DEPLOY])
        self.assertEqual(next(x for x in kube.writes[2][2] if x["name"] == "OPERATOR_NAMESPACE")
                         ["valueFrom"]["fieldRef"]["apiVersion"], "v1")
        self.assertEqual([x[0] for x in kube.writes[3:]], ["delete"] * 8)
        self.assertEqual([x[1] for x in kube.writes[-2:]], ["validatingadmissionpolicybindings", "validatingadmissionpolicies"])
        self.assertEqual(scope.preflight()[0], "baseline")

    def test_repeat_no_persisted_writes(self):
        kube, scope = self.fixture("scoped")
        scope.apply()
        self.assertFalse(kube.writes)
        self.assertEqual(scope.wait_healthy.call_count, 1)
        self.assert_apply_checks(scope)

    def test_operator_review_must_pass_before_marker_or_repeat_success(self):
        for state in ("baseline", "scoped"):
            with self.subTest(state=state):
                kube, scope = self.fixture(state)
                def audit(operator=False):
                    if operator:
                        raise Refusal("unexpected effective grant")
                scope.guard.service_accounts.side_effect = audit
                with self.assertRaisesRegex(Refusal, "unexpected effective grant"):
                    scope.apply()
                self.assertEqual(scope.preflight()[0], "unproved" if state == "baseline" else "scoped")
                if state == "scoped":
                    self.assertFalse(kube.writes)

    def test_rollback_only_warns_on_admission_probe_failures(self):
        for check in ("single_apiserver", "pod_security", "service_accounts", "prove"):
            with self.subTest(check=check):
                kube, scope = self.fixture("scoped")
                broken = getattr(scope.guard, check)
                broken.side_effect = Refusal("fixture cannot prove " + check)
                with patch("sys.stderr") as stderr:
                    scope.rollback()
                self.assertTrue(any("WARNING:" in str(c) and "fixture cannot prove " + check in str(c) for c in stderr.write.call_args_list))
                broken.assert_called_once()
                self.assertEqual(scope.preflight()[0], "baseline")

    def test_detects_broad_role_restore_with_marker_in_both_directions(self):
        for direction, end in (("apply", "scoped"), ("rollback", "baseline")):
            with self.subTest(direction=direction):
                kube, scope = self.fixture("scoped")
                kube.objects[None, ROLE] = obj_with_id(scope.broad)
                self.assertEqual(scope.preflight()[0], "restored")
                with patch("sys.stderr") as stderr:
                    getattr(scope, direction)()
                self.assertTrue(any("broad CNPG access had come back" in str(c) for c in stderr.write.call_args_list))
                self.assertEqual(kube.writes[0], ("patch", DEPLOY, {}))
                self.assertEqual(scope.preflight()[0], end)

    def test_old_installer_recovery_requires_prerequisites_and_watched_readback(self):
        kube, scope = self.fixture("scoped")
        kube.objects[None, ROLE] = obj_with_id(scope.broad)
        binding_key = (None, f"validatingadmissionpolicybinding/{POLICY_NAME}")
        binding = kube.objects.pop(binding_key)
        with self.assertRaisesRegex(Refusal, "unrecognized CNPG state"):
            scope.apply()
        self.assertFalse(kube.writes)
        kube.objects[binding_key] = binding
        deploy = kube.get(DEPLOY, OPERATOR_NS)
        with patch.object(scope, "preflight", return_value=("baseline", deploy, [], {})):
            with self.assertRaisesRegex(Refusal, "clearing stale scope marker"):
                scope.clear_restored_marker(deploy)

    def test_refuses_if_state_changes_before_reduction(self):
        kube, scope = self.fixture()
        real_preflight = scope.preflight
        def changed():
            state, *rest = real_preflight()
            return ("unwatched" if state == "watched" else state), *rest
        scope.preflight = changed
        with self.assertRaisesRegex(Refusal, "before RBAC reduction"):
            scope.apply()
        self.assertEqual(kube.objects[None, ROLE]["rules"], scope.broad["rules"])

    def test_resume_after_each_existing_install_or_rollback_write(self):
        sample, driver = self.fixture()
        driver.apply()
        install_writes = len(sample.writes)
        sample.writes.clear()
        driver.rollback()
        rollback_writes = len(sample.writes)
        for direction, writes in (("apply", install_writes), ("rollback", rollback_writes)):
            for step in range(1, writes + 1):
                with self.subTest(direction=direction, step=step):
                    kube, scope = self.fixture()
                    if direction == "rollback":
                        scope.apply()
                        kube.writes.clear()
                    kube.interrupt_at = step
                    with self.assertRaises(Interrupted):
                        getattr(scope, direction)()
                    kube.interrupt_at = None
                    undo = self.instrument(copy.deepcopy(kube))
                    undo.rollback()
                    self.assertEqual(undo.preflight()[0], "baseline")
                    resume = self.instrument(kube)
                    resume.apply()
                    self.assertEqual(resume.preflight()[0], "scoped")
                    resume.rollback()
                    self.assertEqual(resume.preflight()[0], "baseline")

    def test_unproved_narrow_scope_cannot_stamp_without_new_health(self):
        kube, scope = self.fixture("scoped")
        del kube.objects[OPERATOR_NS, DEPLOY]["metadata"]["annotations"][COMPLETE]
        kubectl = kube.run
        def run(*argv, **kwargs):
            if argv[:2] == ("get", "--raw"):
                return 'controller_runtime_reconcile_total{controller="cluster",result="requeue"} 1\n'
            return kubectl(*argv, **kwargs)
        kube.run = run
        with patch("time.monotonic", side_effect=[0, 0, 0, 0, 2]), patch("time.sleep"):
            with self.assertRaisesRegex(Refusal, "complete a Cluster reconciliation"):
                scope.apply()
        self.assertEqual(scope.preflight()[0], "unproved")
        scope.guard.prove.assert_called_once_with(kube.args.timeout)
        self.assertNotIn(COMPLETE, kube.objects[OPERATOR_NS, DEPLOY]["metadata"]["annotations"])

    def test_reread_after_deployment_status_update_and_refuse_spec_drift(self):
        kube, scope = self.fixture()
        snapshot = kube.get(DEPLOY, OPERATOR_NS)
        current = kube.objects[OPERATOR_NS, DEPLOY]
        current["status"] = {"readyReplicas": 1}
        current["metadata"]["resourceVersion"] = "43"
        scope.change_env(snapshot, scope.baseline_env, scope.desired_env)
        known = kube.get(DEPLOY, OPERATOR_NS)
        current["spec"]["replicas"] = 2
        with self.assertRaisesRegex(Refusal, "drifted"):
            scope.change_env(known, scope.desired_env, scope.baseline_env)

    def test_reread_drift_before_role_reduction_and_rollback(self):
        kube, scope = self.fixture()
        kube.objects[None, ROLE]["rules"].pop()
        with self.assertRaisesRegex(Refusal, "changed before patch"):
            scope.replace_rules(scope.broad, scope.narrow)
        self.assertFalse(kube.writes)
        kube, scope = self.fixture("scoped")
        scope.guard.prove.side_effect = lambda *_a: kube.objects[None, "clusters.postgresql.cnpg.io"]["items"].append(
            simple_obj("Cluster", "new", "outside"))
        with self.assertRaisesRegex(Refusal, "outside"):
            scope.rollback()
        self.assertFalse(kube.writes)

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
            ("foreign image", "baseline", lambda k: manager(k.objects[OPERATOR_NS, DEPLOY]).update(image="wrong")),
            ("foreign args", "baseline", lambda k: manager(k.objects[OPERATOR_NS, DEPLOY]).update(args=[])),
            ("foreign command", "baseline", lambda k: manager(k.objects[OPERATOR_NS, DEPLOY]).update(command=[])),
            ("foreign envFrom", "baseline", lambda k: manager(k.objects[OPERATOR_NS, DEPLOY]).update(envFrom=[{"configMapRef": {"name": "other"}}])),
            ("foreign SA", "baseline", lambda k: k.objects[OPERATOR_NS, DEPLOY]["spec"]["template"]["spec"].update(serviceAccountName="other")),
            ("foreign binding", "baseline", lambda k: k.objects[None, BINDING].update(subjects=[])),
            ("extra rule", "scoped", lambda k: k.objects[None, ROLE]["rules"].append({"apiGroups": [""], "resources": ["secrets"], "verbs": ["get"]})),
            ("baseline role not broad", "baseline", lambda k: k.objects[None, ROLE]["rules"].pop()),
            ("malformed broad rules", "baseline", lambda k: k.objects[None, ROLE].update(rules=None)),
            ("unexpected marker without watched scope", "baseline", lambda k: k.objects[OPERATOR_NS, DEPLOY]["metadata"].update(annotations={COMPLETE: Scope(k, SOURCE).digest})),
            ("drifted scope Role", "scoped", lambda k: k.objects[DATABASE_NS[0], f"role/{SCOPE_NAME}"]["rules"].pop()),
            ("stale role", "scoped", lambda k: k.objects[DATABASE_NS[0], f"role/{SCOPE_NAME}"]["metadata"].update(annotations={ORIGIN: "foreign"})),
            ("foreign scope", "scoped", foreign_scope),
            ("controller-owned role", "scoped", lambda k: k.objects[DATABASE_NS[0], f"role/{SCOPE_NAME}"]["metadata"].update(ownerReferences=[{"name": "another"}])),
            ("drifted RoleBinding", "scoped", lambda k: k.objects[DATABASE_NS[0], f"rolebinding/{SCOPE_NAME}"].update(subjects=[])),
            ("tampered webhook before install", "baseline", lambda k: k.objects[None, "mutatingwebhookconfiguration/cnpg-mutating-webhook-configuration"]["webhooks"][0].update(rules=[])),
            ("tampered webhook after install", "scoped", lambda k: k.objects[None, "validatingwebhookconfiguration/cnpg-validating-webhook-configuration"]["webhooks"][0]["clientConfig"]["service"].update(name="tampered")),
            ("object-filtered policy", "scoped", lambda k: k.objects[None, f"validatingadmissionpolicy/{POLICY_NAME}"]["spec"]["matchConstraints"].update(objectSelector={"matchLabels": {"team": "foreign"}})),
            ("namespace-filtered policy", "scoped", lambda k: k.objects[None, f"validatingadmissionpolicy/{POLICY_NAME}"]["spec"]["matchConstraints"].update(namespaceSelector={"matchLabels": {"team": "foreign"}})),
            ("audit-only policy", "scoped", lambda k: k.objects[None, f"validatingadmissionpolicybinding/{POLICY_NAME}"]["spec"].update(validationActions=["Audit"])),
            ("foreign completion digest", "scoped", lambda k: k.objects[OPERATOR_NS, DEPLOY]["metadata"]["annotations"].update({COMPLETE: "other"})),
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

    def test_rollback_refuses_webhook_drift_after_proof_before_first_write(self):
        kube, scope = self.fixture("scoped")
        doc = kube.objects[None, "mutatingwebhookconfiguration/cnpg-mutating-webhook-configuration"]
        scope.guard.prove.side_effect = lambda *_: doc["webhooks"][0].update(timeoutSeconds=30)
        with self.assertRaisesRegex(Refusal, "live configuration differs from the pin"):
            scope.rollback()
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


class AdmissionChecks(unittest.TestCase):
    def fixture(self):
        kube = Fake("scoped")
        guard = Admission(kube, SOURCE, require)
        policy = kube.objects[None, f"validatingadmissionpolicy/{POLICY_NAME}"]
        policy["metadata"]["generation"] = 1
        policy["status"] = {"observedGeneration": 1, "typeChecking": {}}
        return kube, guard, policy

    def test_pin_accepts_api_defaults_and_only_ca_changes(self):
        kube, guard, _ = self.fixture()
        for key, doc in list(kube.objects.items()):
            if doc.get("kind") in WEBHOOK_TYPES:
                current = canonical_webhook(doc)
                current["metadata"].update(doc["metadata"])
                current["webhooks"][0]["clientConfig"]["caBundle"] = "dGVzdA=="
                kube.objects[key] = current
        self.assertEqual(len(guard.read_webhooks(installed=True)), 2)
        current["webhooks"][0]["timeoutSeconds"] = 30
        with self.assertRaisesRegex(Refusal, "differs from the pin"):
            guard.read_webhooks(installed=True)

    def test_one_apiserver_endpoint_only(self):
        kube, guard, _ = self.fixture()
        endpoint = simple_obj("Endpoints", "kubernetes", "default", subsets=[{"addresses": [{"ip": "192.0.2.1"}]}])
        kube.objects["default", "endpoints/kubernetes"] = endpoint
        guard.single_apiserver()
        endpoint["subsets"][0]["notReadyAddresses"] = [{"ip": "192.0.2.2"}]
        with self.assertRaisesRegex(Refusal, "exactly one"):
            guard.single_apiserver()

    def test_psa_denials_not_other_failures(self):
        kube, guard, _ = self.fixture()
        probes = []
        def execute(*args, stdin, **_kwargs):
            self.assertIn("--dry-run=server", args)
            pod = json.loads(stdin)
            sec = pod["spec"]["containers"][0]["securityContext"]
            mode = "privileged" if sec.get("privileged") else "hostPath"
            probes.append((pod["metadata"]["namespace"], mode))
            return SimpleNamespace(returncode=1, stderr=f"violates PodSecurity: {mode}")
        kube.execute = execute
        guard.pod_security()
        self.assertEqual(set(probes), {(ns, mode) for ns in (*DATABASE_NS, OPERATOR_NS) for mode in ("hostPath", "privileged")})
        for rc, error in ((0, ""), (1, "RBAC denied privileged"), (1, "violates PodSecurity: unrelated limit")):
            kube.execute = Mock(return_value=SimpleNamespace(returncode=rc, stderr=error))
            with self.assertRaisesRegex(Refusal, "not denied by Pod Security"):
                guard.pod_security()

    def test_sar_named_checks_and_indeterminate_errors(self):
        kube, guard, _ = self.fixture()
        saw, batches, bad = [], [], None
        kube.objects[None, "rolebindings.rbac.authorization.k8s.io"] = {"items": [{"metadata": {"namespace": "keycloak"},
            "subjects": [{"kind": "ServiceAccount", "name": "absent"}]}]}
        kube.objects[None, "clusterrolebindings.rbac.authorization.k8s.io"] = {"items": [{"subjects": [
            {"kind": "User", "name": "system:serviceaccount:openkubes-console:absent-as-user"}]}]}
        def run(*args, stdin=None, **kwargs):
            if args[0] == "api-resources":
                return "\n".join(r + ".admissionregistration.k8s.io" for r in (
                    "mutatingwebhookconfigurations", "validatingwebhookconfigurations",
                    "validatingadmissionpolicies", "validatingadmissionpolicybindings"))
            if args[0] == "get":
                if args[1] in ("roles.rbac.authorization.k8s.io", "rolebindings.rbac.authorization.k8s.io"):
                    return args[1] + "/cert-manager-webhook:dynamic-serving"
                return {"secrets": "secret/test-ca", "serviceaccounts": "serviceaccount/app"}.get(args[1], "resource/reviewed")
            req = json.loads(stdin)
            self.assertEqual(req["kind"], "List")
            batch = req["items"]
            batches.append((batch[0]["spec"].get("user"), batch[0]["spec"]["groups"][-1]))
            for review in batch:
                spec = review["spec"]
                attrs = spec["resourceAttributes"]
                saw.append((spec.get("user"), spec["groups"], attrs))
                review["status"] = bad if isinstance(bad, dict) and attrs.get("name") == "test-ca" else {"allowed": False}
            if bad == "missing":
                batch.pop()
            if bad == "wrong subject":
                batch[0]["spec"]["user"] = "unexpected"
            return "\n".join(map(json.dumps, batch))
        kube.run = run
        guard.service_accounts()
        self.assertEqual(len(batches), 7)
        self.assertIn(("system:serviceaccount:keycloak:absent", "system:serviceaccounts:keycloak"), batches)
        self.assertIn(("system:serviceaccount:openkubes-console:absent-as-user", "system:serviceaccounts:openkubes-console"), batches)
        self.assertIn((None, "system:serviceaccounts"), batches)
        for ns in DATABASE_NS:
            self.assertIn((None, f"system:serviceaccounts:{ns}"), batches)
            self.assertTrue(any(u == f"system:serviceaccount:{ns}:app" and f"system:serviceaccounts:{ns}" in g and
                                a.get("name") == "test-ca" and a["verb"] == "get" for u, g, a in saw))
        self.assertTrue(any(a.get("name") == "reviewed" and a["resource"] == "validatingadmissionpolicies" and a["verb"] == "patch" for _, _, a in saw))
        batches.clear()
        guard.service_accounts(operator=True)
        self.assertEqual(batches, [(USER, "system:serviceaccounts:cnpg-system")])
        expected = {(ns, resource, subresource, verb) for ns in ("cert-manager", "vault")
                    for resource, subresource, verbs in (
                        ("secrets", None, ("get", "list", "watch")),
                        ("pods", None, ("create",)), ("pods", "exec", ("create",)),
                        *((r, None, ("create", "update", "patch", "delete", "deletecollection")) for r in ("roles", "rolebindings")),
                    ) for verb in verbs}
        for subject in (USER, "system:serviceaccount:keycloak:app", "system:serviceaccount:openkubes-console:app"):
            observed = {(a["namespace"], a["resource"], a.get("subresource"), a["verb"])
                        for user, _, a in saw if user == subject and "namespace" in a}
            self.assertEqual(observed, expected, subject)
        self.assertTrue(any(u == USER and a["resource"] == "validatingwebhookconfigurations" and a["verb"] == "delete" for u, _, a in saw))
        for resource in ("roles", "rolebindings"):
            self.assertTrue(any(u == USER and a["resource"] == resource and a.get("name") == "cert-manager-webhook:dynamic-serving"
                                and a["namespace"] == "cert-manager" and a["verb"] == "patch" for u, _, a in saw))
        for bad in ({"allowed": True}, {"allowed": False, "evaluationError": "indeterminate"}, {}, "missing", "wrong subject"):
            with self.assertRaises(Refusal):
                guard.service_accounts(operator=True)

    def test_subject_review_batches_run_four_at_a_time(self):
        kube, guard, _ = self.fixture()
        kube.run = Mock(side_effect=lambda *args: "\n".join(r + ".admissionregistration.k8s.io" for r in (
            "mutatingwebhookconfigurations", "validatingwebhookconfigurations",
            "validatingadmissionpolicies", "validatingadmissionpolicybindings")) if args[0] == "api-resources" else "")
        guard._database_subjects = lambda: [(f"subject-{i}", "keycloak") for i in range(8)]
        tracker = threading.Condition()
        release = threading.Event()
        active = 0
        completed = []

        def review(user, _namespace, _checks):
            nonlocal active
            with tracker:
                active += 1
                tracker.notify_all()
            if not release.wait(5):
                raise RuntimeError("test did not release the reviews")
            with tracker:
                active -= 1
                completed.append(user)

        guard._access_reviews = review
        with ThreadPoolExecutor(max_workers=1) as harness:
            audit = harness.submit(guard.service_accounts)
            try:
                with tracker:
                    self.assertTrue(tracker.wait_for(lambda: active >= 4, timeout=2))
                    self.assertFalse(tracker.wait_for(lambda: active > 4, timeout=0.2))
            finally:
                release.set()
            audit.result(timeout=5)
        self.assertCountEqual(completed, (f"subject-{i}" for i in range(8)))

        def fail_one(user, _namespace, _checks):
            if user == "subject-3":
                raise Refusal("subject review failed")
        guard._access_reviews = fail_one
        with self.assertRaisesRegex(Refusal, "subject review failed"):
            guard.service_accounts()

    def test_access_inventory_rejects_malformed_path_segments(self):
        kube, guard, _ = self.fixture()
        for resource, name in (("roles.rbac.authorization.k8s.io", "contains/slash"),
                               ("roles.rbac.authorization.k8s.io", "contains%percent"),
                               ("roles.rbac.authorization.k8s.io", "contains space"),
                               ("secrets", "unexpected:colon")):
            kube.run = Mock(return_value=f"{resource}/{name}\n")
            with self.assertRaisesRegex(Refusal, "malformed"):
                guard._names(resource, "cert-manager")

    @patch("admission.subprocess.run", return_value=SimpleNamespace(returncode=0, stdout=b"BEGIN CERTIFICATE"))
    def test_type_check_and_dry_run_both_kinds_as_operator(self, _cert):
        kube, guard, policy = self.fixture()
        proof = []
        failure = None
        def execute(*args, stdin, **_kwargs):
            self.assertIn("--dry-run=server", args)
            self.assertTrue(all(arg in args for arg in AS_OPERATOR))
            operation = json.loads(stdin)[0]
            path = operation["path"]
            proof.append((args[1].split("/")[0], path))
            if path.endswith("/caBundle"):
                value = "old" if failure == "caBundle" else operation["value"]
                return SimpleNamespace(returncode=0, stdout=json.dumps({"webhooks": [{"clientConfig": {"caBundle": value}}]}))
            if failure == "negative" and path == "/webhooks/0/clientConfig":
                return SimpleNamespace(returncode=1, stderr="denied by unrelated RBAC")
            message = META_MESSAGE if path.startswith("/metadata/") else WEBHOOK_MESSAGE
            return SimpleNamespace(returncode=1, stderr=f"{POLICY_NAME}: {message}")
        kube.execute = execute
        guard.prove(10)
        self.assertEqual(len(proof), 20)
        self.assertEqual({kind for kind, _ in proof}, {kind.lower() for kind in WEBHOOK_TYPES})
        for kind, last in (("mutatingwebhookconfiguration", 3), ("validatingwebhookconfiguration", 4)):
            self.assertIn((kind, f"/webhooks/{last}/rules/0/operations"), proof)
            self.assertIn((kind, "/webhooks/0"), proof)
            self.assertIn((kind, "/webhooks"), proof)
        for failure in ("negative", "caBundle"):
            with patch("admission.time.monotonic", side_effect=[0, 0, 0, 11]), patch("admission.time.sleep"):
                with self.assertRaisesRegex(Refusal, "did not converge"):
                    guard.prove(10)
        policy["status"]["typeChecking"]["expressionWarnings"] = [{"warning": "inaccessible metadata"}]
        with self.assertRaisesRegex(Refusal, "type-check warnings"):
            guard.prove(10)
        policy["status"] = {"observedGeneration": 0, "typeChecking": {}}
        with patch("admission.time.monotonic", side_effect=[0, 1, 11]), patch("admission.time.sleep"):
            with self.assertRaisesRegex(Refusal, "not type checked"):
                guard.prove(10)


    def test_policy_exact_match_and_comparisons(self):
        policy, binding = policy_documents()
        spec = policy["spec"]
        self.assertEqual(spec["failurePolicy"], "Fail")
        self.assertEqual(spec["matchConditions"], [{"name": "operator", "expression": f"request.userInfo.username == '{USER}'"}])
        self.assertEqual(spec["matchConstraints"], {"matchPolicy": "Equivalent", "namespaceSelector": {}, "objectSelector": {},
            "resourceRules": [{"apiGroups": ["admissionregistration.k8s.io"], "apiVersions": ["v1"],
                "operations": ["UPDATE"], "resources": ["mutatingwebhookconfigurations", "validatingwebhookconfigurations"], "scope": "Cluster"}]})
        self.assertEqual(binding["spec"], {"policyName": POLICY_NAME, "validationActions": ["Deny"]})
        variables = {v["name"]: v["expression"] for v in spec["variables"]}
        self.assertEqual(variables["serverMetadata"], "['resourceVersion', 'generation', 'managedFields']")
        metadata, fields = (item["expression"] for item in spec["validations"])
        self.assertEqual(metadata.count("!(k in variables.serverMetadata)"), 2)
        self.assertEqual(fields.count("k != 'clientConfig'"), 2)
        self.assertEqual(fields.count("k != 'caBundle'"), 2)
        self.assertIn("object.webhooks.all(i, w,", fields)


class Health(unittest.TestCase):
    def fixture(self):
        kube = Mock()
        kube.args.timeout = 10
        leader = f"{OPERATOR}-abc-xyz"
        prior = simple_obj("Cluster", "console", "openkubes-console", status={"operatorCertificateFingerprint": "old"})
        pod = simple_obj("Pod", leader, OPERATOR_NS, status={"conditions": [{"type": "Ready", "status": "True"}]},
                         spec={"containers": [{"name": "manager", "env": [{"name": WATCH, "value": ",".join(DATABASE_NS)}]}]})
        ready = copy.deepcopy(prior)
        ready["status"] = {"operatorCertificateFingerprint": "new", "phase": "Cluster in healthy state",
                           "conditions": [{"type": "Ready", "status": "True"}]}
        self.pod, self.cluster = pod, ready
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

    def test_repeat_uses_ready_leader_pod_environment_not_startup_logs(self):
        scope, prior = self.fixture()
        scope.wait_healthy(True, None, prior, fresh=False)
        self.assertFalse(any(c.args[0] == "logs" for c in scope.k.run.call_args_list))
        self.pod["spec"]["containers"][0]["env"] = []
        with self.assertRaisesRegex(Refusal, "unexpected WATCH_NAMESPACE"):
            scope.wait_healthy(True, None, prior, fresh=False)

    def test_unready_pod_foreign_cluster_or_stale_leader_refuses(self):
        scope, prior = self.fixture()
        self.pod["status"]["conditions"] = [{"type": "Ready", "status": "False"}]
        with self.assertRaisesRegex(Refusal, "Ready operator Pod"):
            scope.wait_healthy(True, None, prior, fresh=True)
        scope, prior = self.fixture()
        self.cluster["metadata"]["uid"] = "foreign"
        with self.assertRaisesRegex(Refusal, "Cluster identity changed"):
            scope.wait_healthy(True, None, prior, fresh=True)
        scope, prior = self.fixture()
        lease = scope.leader.return_value
        with patch("time.monotonic", side_effect=[0, 1, 11]), patch("time.sleep"):
            with self.assertRaisesRegex(Refusal, "did not acquire"):
                scope.wait_healthy(True, lease, prior, fresh=True)

    def test_leader_change_after_probe_refuses_health(self):
        scope, prior = self.fixture()
        scope.leader.side_effect = [scope.leader.return_value, "different"]
        with self.assertRaisesRegex(Refusal, "leader changed during health"):
            scope.wait_healthy(True, None, prior, fresh=False)

    def test_stale_fingerprint_and_healthy_gate(self):
        for fingerprint, phase, ready in (("old", "Cluster in healthy state", True), ("new", "Unhealthy", True),
                                           ("new", "Cluster in healthy state", False)):
            with self.subTest(fingerprint=fingerprint, phase=phase, ready=ready):
                scope, prior = self.fixture()
                self.cluster["status"].update(operatorCertificateFingerprint=fingerprint, phase=phase,
                                              conditions=[{"type": "Ready", "status": str(ready)}])
                with patch("time.monotonic", side_effect=[0, 1, 2, 11]), patch("time.sleep"):
                    with self.assertRaisesRegex(Refusal, "healthy reconciliation"):
                        scope.wait_healthy(True, None, prior, fresh=True)

    @patch("time.sleep")
    @patch("time.monotonic", side_effect=[0, 1, 2, 3, 11])
    def test_ready_cluster_does_not_count_without_completed_reconcile(self, _clock, _sleep):
        scope, prior = self.fixture()
        self.metric = 'controller_runtime_reconcile_total{controller="cluster",result="requeue"} 1\n'
        with self.assertRaisesRegex(Refusal, "complete a Cluster reconciliation"):
            scope.wait_healthy(True, "older", prior, fresh=True)


class Transport(unittest.TestCase):
    def test_missing_apply_tools_fail_before_constructing_kubernetes_driver(self):
        argv = ["rollout.py", "apply", "--kubeconfig", str(MANIFEST), "--manifest", str(MANIFEST), "--cluster-uid", UID]
        for missing in ("kubectl", "openssl"):
            with self.subTest(missing=missing), patch("sys.argv", argv), patch("sys.stderr"), patch("rollout.Scope") as scope, \
                 patch("rollout.shutil.which", side_effect=lambda tool: None if tool == missing else "fixture"):
                self.assertEqual(main(), 1)
                scope.assert_not_called()

    @patch("subprocess.run")
    def test_patch_refuses_missing_resource_version_before_subprocess(self, run):
        kube = Kubectl(SimpleNamespace(kubectl="stub", kubeconfig="fixture"))
        current = simple_obj("ClusterRole", "cnpg-manager")
        del current["metadata"]["resourceVersion"]
        with self.assertRaisesRegex(Refusal, "no resourceVersion"):
            kube.patch(ROLE, current, [])
        run.assert_not_called()

    @patch("subprocess.run")
    def test_invalid_webhook_probe_accepts_cnpgs_native_denial(self, run):
        kube = Kubectl(SimpleNamespace(kubectl="stub", kubeconfig="fixture"))
        denial = ('The Cluster "x" is invalid: spec.imageName: Invalid value: '
                  '"ghcr.io/cloudnative-pg/postgresql:latest": Can\'t use \'latest\' as image tag as we can\'t detect upgrades')
        run.return_value = SimpleNamespace(returncode=1, stdout="", stderr=denial)
        self.assertEqual(kube.run("create", "--dry-run=server", expect_webhook_rejection=True), "")
        for rc, error in ((0, denial), (1, "generic admission error"),
                          (1, 'admission webhook "vcluster.cnpg.io" denied the request: unrelated')):
            run.return_value = SimpleNamespace(returncode=rc, stdout="", stderr=error)
            with self.assertRaisesRegex(Refusal, "not rejected"):
                kube.run("create", "--dry-run=server", expect_webhook_rejection=True)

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
        with self.assertRaises(Refusal):
            kube.get("crd")
        for meta in ({"name":"cnpg-manager"}, {"uid":"id", "name":"other"},
                     {"uid":"id", "name":"cnpg-manager", "deletionTimestamp":"2026-12-01"}):
            run.return_value = SimpleNamespace(returncode=0, stdout=json.dumps({"metadata": meta}), stderr="")
            with self.assertRaises(Refusal):
                kube.get(ROLE, optional=True)


if __name__ == "__main__":
    unittest.main()
