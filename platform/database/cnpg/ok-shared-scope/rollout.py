#!/usr/bin/env python3
"""Apply or undo only the namespace scope of the pinned CloudNativePG release."""
import argparse
import copy
import hashlib
import json
import pathlib
import re
import shutil
import subprocess
import sys
import time
import uuid

from admission import Admission, ORIGIN
from render import DATABASE_NS, OPERATOR, OPERATOR_NS, SCOPE_NAME, WATCH, manager, one, render, upstream

COMPLETE = "openkubes.io/cnpg-scope-digest"
CONFIG = "cnpg-controller-manager-config"
ROLE = "clusterrole/cnpg-manager"
BINDING = "clusterrolebinding/cnpg-manager-rolebinding"
DEPLOY = "deployment/" + OPERATOR
LEASE = "lease/db9c8771.cnpg.io"


class Refusal(RuntimeError):
    pass


CHECK_ERRORS = (KeyError, TypeError, ValueError, AttributeError, OSError, Refusal, subprocess.TimeoutExpired)


def require(ok, why):
    if not ok:
        raise Refusal(why)


def items(data, label):
    require(isinstance(data, dict) and isinstance(data.get("items"), list)
            and all(isinstance(o, dict) for o in data["items"]), f"{label}: expected a Kubernetes list")
    return data["items"]


def active(obj, label):
    require(isinstance(obj, dict), f"{label}: expected a Kubernetes object")
    meta = obj.get("metadata")
    require(isinstance(meta, dict) and isinstance(meta.get("uid"), str) and bool(meta["uid"])
            and meta.get("deletionTimestamp") is None, f"{label}: missing identity or pending deletion")
    return meta


def rule_set(rules):
    require(isinstance(rules, list), "malformed RBAC rules")
    return sorted(json.dumps({k: sorted(v) for k, v in rule.items()}, sort_keys=True) for rule in rules)


def matching_role(actual, expected):
    return (actual.get("aggregationRule") is None and rule_set(actual["rules"]) == rule_set(expected["rules"]))


def matching_binding(actual, expected):
    return actual.get("roleRef") == expected["roleRef"] and actual.get("subjects") == expected["subjects"]


def deployment_without_status(deployment):
    snapshot = copy.deepcopy(deployment)
    snapshot.pop("status", None)
    snapshot["metadata"].pop("resourceVersion", None)
    return snapshot


def normalized_env(env):
    normal = copy.deepcopy(env)
    for entry in normal:
        field_ref = (entry.get("valueFrom") or {}).get("fieldRef")
        if field_ref is not None:
            # The API defaults the version of a Downward API field reference.
            field_ref.setdefault("apiVersion", "v1")
    return normal


class Kubectl:
    def __init__(self, args):
        self.args = args

    def execute(self, *command, stdin=None, timeout=35):
        argv = [self.args.kubectl, "--kubeconfig", str(self.args.kubeconfig), f"--request-timeout={timeout - 3}s", *command]
        return subprocess.run(argv, input=stdin, capture_output=True, text=True, timeout=timeout)

    def run(self, *command, stdin=None, timeout=35, expect_webhook_rejection=False):
        result = self.execute(*command, stdin=stdin, timeout=timeout)
        if expect_webhook_rejection:
            require(result.returncode != 0 and 'admission webhook "vcluster.cnpg.io" denied the request' in result.stderr
                    and "Can't use 'latest' as image tag" in result.stderr,
                    "invalid Cluster was not rejected by the CNPG validation webhook")
        else:
            # Do not echo stdout/stderr from calls that can touch configuration Secrets.
            require(result.returncode == 0, f"kubectl {command[0]} {command[1]} failed (exit {result.returncode})")
        return result.stdout

    def get(self, resource, namespace=None, optional=False, all_namespaces=False):
        flags = ["-n", namespace] if namespace else (["-A"] if all_namespaces else [])
        if optional:
            flags.append("--ignore-not-found")
        raw = self.run("get", resource, *flags, "-o", "json")
        if optional and not raw.strip():
            return None
        obj = json.loads(raw)
        require(isinstance(obj, dict), f"{resource}: malformed JSON object")
        if "/" in resource:
            meta = active(obj, resource)
            require(meta.get("name") == resource.split("/", 1)[1]
                    and (namespace is None or meta.get("namespace") == namespace), f"{resource}: wrong object identity")
        return obj

    def create(self, docs):
        obj = {"apiVersion": "v1", "kind": "List", "items": docs}
        self.run("create", "-f", "-", stdin=json.dumps(obj), timeout=90)

    def patch(self, resource, obj, ops, namespace=None):
        meta = active(obj, resource)
        rv = meta.get("resourceVersion")
        require(isinstance(rv, str) and bool(rv), f"{resource}: no resourceVersion")
        checks = [
            {"op": "test", "path": "/metadata/uid", "value": meta["uid"]},
            {"op": "test", "path": "/metadata/resourceVersion", "value": rv},
        ]
        self.run("patch", resource, *(["-n", namespace] if namespace else []), "--type=json", "--patch-file=/dev/stdin",
                 stdin=json.dumps(checks + ops))


class Scope:
    def __init__(self, kube, source):
        self.k = kube
        self.source = source
        self.guard = Admission(kube, source, require)
        self.prereqs, self.operator = render(source)
        self.broad = one(source, "ClusterRole", "cnpg-manager")
        self.narrow = one(self.operator, "ClusterRole", "cnpg-manager")
        self.binding = one(source, "ClusterRoleBinding", "cnpg-manager-rolebinding")
        self.original_deploy = one(source, "Deployment", OPERATOR)
        self.desired_env = manager(one(self.operator, "Deployment", OPERATOR))["env"]
        self.baseline_env = manager(self.original_deploy)["env"]
        self.crds = {d["metadata"]["name"]: d["spec"]["scope"] for d in source if d["kind"] == "CustomResourceDefinition"}
        self.digest = hashlib.sha256(json.dumps([self.prereqs, self.narrow, self.desired_env, self.guard.policy],
                                               sort_keys=True).encode()).hexdigest()

    def identity(self):
        system = self.k.get("namespace/kube-system")
        require(system["metadata"]["uid"] == self.k.args.cluster_uid, "unexpected cluster UID")

    def namespaces(self):
        for ns in (*DATABASE_NS, OPERATOR_NS):
            obj = self.k.get(f"namespace/{ns}")
            require(obj.get("status", {}).get("phase") == "Active", f"{ns}: namespace is not active")

    def inventory(self):
        discovered = {}
        for crd in items(self.k.get("crd"), "CRD discovery"):
            spec = crd.get("spec", {})
            if spec.get("group") == "postgresql.cnpg.io":
                meta = active(crd, "CNPG CRD")
                require(meta["name"] not in discovered, "duplicate CNPG CRD in discovery")
                discovered[meta["name"]] = spec.get("scope")
        require(not discovered or discovered == self.crds, "partial, unexpected or changed CNPG CRD inventory")
        clusters = {}
        for resource, scope in discovered.items():
            if scope != "Namespaced":
                continue
            for obj in items(self.k.get(resource, all_namespaces=True), resource):
                meta = active(obj, resource)
                require(meta.get("namespace") in DATABASE_NS, f"{resource} exists outside the watched namespaces")
                if resource == "clusters.postgresql.cnpg.io":
                    require(meta.get("name") != SCOPE_NAME, "a Cluster conflicts with the reserved scope role name")
                    key = (meta["namespace"], meta["name"])
                    require(key not in clusters, "duplicate CNPG Cluster in inventory")
                    clusters[key] = obj
        return bool(discovered), clusters

    def config(self):
        for kind in ("configmap", "secret"):
            obj = self.k.get(f"{kind}/{CONFIG}", OPERATOR_NS, optional=True)
            if obj is not None:
                for field in ("data", "binaryData", "stringData"):
                    if field in obj:
                        value = obj[field]
                        require(isinstance(value, dict) and WATCH not in value,
                                f"conflicting or malformed {kind}/{CONFIG}")

    def scope_objects(self):
        current = []
        for expected in self.prereqs:
            ns = expected["metadata"]["namespace"]
            kind = expected["kind"].lower()
            obj = self.k.get(f"{kind}/{SCOPE_NAME}", ns, optional=True)
            if obj is not None:
                meta = obj["metadata"]
                origin = (meta.get("annotations") or {}).get(ORIGIN)
                match = matching_role if kind == "role" else matching_binding
                require(not meta.get("ownerReferences") and origin in ("existing", "bootstrap") and match(obj, expected),
                        f"foreign or drifted {ns}/{kind}/{SCOPE_NAME}")
                current.append((kind, obj, origin))
        require(len({o for _, _, o in current}) <= 1, "inconsistent scope RBAC origin")
        return current

    def deployment_state(self, obj):
        actual = manager(obj)
        original = manager(self.original_deploy)
        pod = obj["spec"]["template"]["spec"]
        expected_pod = self.original_deploy["spec"]["template"]["spec"]
        require(actual["image"] == original["image"] and actual["args"] == original["args"]
                and actual["command"] == original["command"] and not actual.get("envFrom") and pod["serviceAccountName"] == expected_pod["serviceAccountName"],
                "CNPG Deployment must be the pinned v1.30.0 manager with its original command and identity")
        scoped = any(entry.get("name") == WATCH for entry in actual["env"])
        require(normalized_env(actual["env"]) == normalized_env(self.desired_env if scoped else self.baseline_env),
                "unexpected CNPG manager environment or conflicting WATCH_NAMESPACE")
        return scoped

    def preflight(self):
        self.identity()
        self.namespaces()
        self.config()
        installed_crds, clusters = self.inventory()
        self.guard.read_webhooks(installed_crds)
        policy = self.guard.policy_state()
        scope = self.scope_objects()
        deploy = self.k.get(DEPLOY, OPERATOR_NS, optional=True)
        role = self.k.get(ROLE, optional=True)
        binding = self.k.get(BINDING, optional=True)
        origins = {origin for _, _, origin in scope} | {obj["metadata"]["annotations"][ORIGIN] for obj in policy}
        require(len(origins) <= 1, "inconsistent CNPG scope and admission policy origin")
        origin = next(iter(origins), None)
        if not installed_crds and deploy is None and role is None and binding is None and origin in (None, "bootstrap"):
            # Namespace existence is an explicit prerequisite; every other
            # pinned non-CRD object must be absent before the clean create path.
            for doc in self.source:
                kind, meta = doc["kind"], doc["metadata"]
                if kind not in {"Namespace", "CustomResourceDefinition"}:
                    require(self.k.get(f"{kind.lower()}/{meta['name']}", meta.get("namespace"), optional=True) is None,
                            f"partial installation: {kind}/{meta['name']} already exists")
            return "clean", deploy, scope, clusters
        require(installed_crds and deploy is not None and role is not None and binding is not None,
                f"partial CNPG installation: CRDs={installed_crds}, Deployment={deploy is not None}, "
                f"ClusterRole={role is not None}, binding={binding is not None}, scope={len(scope)}, policy={len(policy)}")
        require(matching_binding(binding, self.binding), "CNPG ClusterRoleBinding differs from the pin")
        watched = self.deployment_state(deploy)
        marker = (deploy["metadata"].get("annotations") or {}).get(COMPLETE)
        require(marker in (None, self.digest), "unexpected CNPG scope completion digest")
        broad, narrow = matching_role(role, self.broad), matching_role(role, self.narrow)
        prerequisites = len(scope) == len(self.prereqs) and len(policy) == 2
        if narrow and watched and prerequisites:
            return ("scoped" if marker else "unproved"), deploy, scope, clusters
        if broad and watched and prerequisites and marker and origin == "existing":
            return "restored", deploy, scope, clusters
        if broad and not marker:
            if not watched and origin is None:
                return "baseline", deploy, scope, clusters
            if origin == "existing" and (not watched or prerequisites):
                return ("watched" if watched else "unwatched"), deploy, scope, clusters
        raise Refusal(f"unrecognized CNPG state: broad={broad}, narrow={narrow}, watched={watched}, "
                      f"complete={bool(marker)}, scope={len(scope)}, policy={len(policy)}, origin={origin}")

    def create_roles(self, origin):
        current = self.scope_objects()
        require(all(o == origin for _, _, o in current), "CNPG scope RBAC has the wrong origin")
        present = {(kind, obj["metadata"]["namespace"]) for kind, obj, _ in current}
        for obj in copy.deepcopy(self.prereqs):
            if (obj["kind"].lower(), obj["metadata"]["namespace"]) not in present:
                obj["metadata"]["annotations"] = {ORIGIN: origin}
                self.k.create([obj])

    def read_current_deployment(self, expected):
        current = self.k.get(DEPLOY, OPERATOR_NS)
        require(deployment_without_status(current) == deployment_without_status(expected),
                "CNPG Deployment drifted since the last check")
        return current

    def completion(self, deploy, complete):
        deploy = self.read_current_deployment(deploy)
        annotations = dict(deploy["metadata"].get("annotations") or {})
        if complete:
            annotations[COMPLETE] = self.digest
        elif annotations.pop(COMPLETE, None) is None:
            return
        self.k.patch(DEPLOY, deploy, [{"op": "add", "path": "/metadata/annotations", "value": annotations}], OPERATOR_NS)

    def change_env(self, deploy, previous, desired):
        deploy = self.read_current_deployment(deploy)
        path = "/spec/template/spec/containers/0/env"
        actual = manager(deploy)["env"]
        require(normalized_env(actual) == normalized_env(previous), "operator environment drifted before patch")
        target = [entry for entry in actual if entry["name"] != WATCH] + [entry for entry in desired if entry["name"] == WATCH]
        self.k.patch(DEPLOY, deploy, [{"op": "test", "path": path, "value": actual},
                                     {"op": "replace", "path": path, "value": target}], OPERATOR_NS)

    def replace_rules(self, previous, desired):
        actual = self.k.get(ROLE)
        require(matching_role(actual, previous), "ClusterRole changed before patch")
        self.k.patch(ROLE, actual, [{"op": "replace", "path": "/rules", "value": desired["rules"]}])

    def restart(self, expected, watched):
        deploy = self.read_current_deployment(expected)
        require(self.deployment_state(deploy) == watched, "refusing to restart a drifted Deployment")
        meta = deploy["spec"]["template"]["metadata"]
        path = "/spec/template/metadata/annotations"
        annotations = dict(meta.get("annotations") or {}, **{"openkubes.io/cnpg-scope-rollout": str(uuid.uuid4())})
        self.k.patch(DEPLOY, deploy, [{"op": "add", "path": path, "value": annotations}], OPERATOR_NS)

    def admission(self):
        probe = {"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster",
                 "metadata": {"name": "cnpg-scope-admission-" + uuid.uuid4().hex[:12], "namespace": DATABASE_NS[0]},
                 "spec": {"instances": 1, "storage": {"size": "1Gi"}, "imageName": "ghcr.io/cloudnative-pg/postgresql:16.10"}}
        self.k.run("create", "--dry-run=server", "-f", "-", "-o", "name", stdin=json.dumps(probe))
        probe["spec"]["imageName"] = "ghcr.io/cloudnative-pg/postgresql:latest"
        self.k.run("create", "--dry-run=server", "-f", "-", "-o", "name", stdin=json.dumps(probe), expect_webhook_rejection=True)

    def leader(self):
        lease = self.k.get(LEASE, OPERATOR_NS, optional=True)
        return (lease or {}).get("spec", {}).get("holderIdentity")

    def wait_healthy(self, scoped, previous_leader, prior_clusters, fresh):
        self.k.run("rollout", "status", DEPLOY, "-n", OPERATOR_NS, f"--timeout={self.k.args.timeout}s",
                   timeout=self.k.args.timeout + 10)
        deadline = time.monotonic() + self.k.args.timeout
        while time.monotonic() < deadline:
            leader = self.leader()
            if leader and (not fresh or leader != previous_leader):
                break
            time.sleep(2)
        else:
            raise Refusal("operator did not acquire a new leader lease" if fresh else "operator has no leader lease")
        pod_name = leader.split("_", 1)[0]
        pod = self.k.get(f"pod/{pod_name}", OPERATOR_NS)
        require(pod_name.startswith(OPERATOR + "-") and any(c.get("type") == "Ready" and c.get("status") == "True"
                for c in pod.get("status", {}).get("conditions", [])), "CNPG leader does not identify a Ready operator Pod")
        managers = [c for c in pod["spec"]["containers"] if c["name"] == "manager"]
        expected_watch = [e for e in (self.desired_env if scoped else self.baseline_env) if e["name"] == WATCH]
        require(len(managers) == 1 and [e for e in managers[0].get("env", []) if e["name"] == WATCH] == expected_watch,
                "CNPG leader Pod has an unexpected WATCH_NAMESPACE environment")
        if fresh:
            logs = self.k.run("logs", f"pod/{pod_name}", "-n", OPERATOR_NS, "-c", "manager")
            records = []
            for line in logs.splitlines():
                try:
                    obj = json.loads(line)
                except ValueError:
                    continue
                if isinstance(obj, dict):
                    records.append(obj)
            expect = (lambda r: r.get("msg") == "Listening for changes" and r.get("watchNamespaces") == list(DATABASE_NS)) if scoped else (
                lambda r: r.get("msg") == "Listening for changes on all namespaces")
            require(any(expect(r) for r in records), "CNPG leader did not report the expected watch scope")
        for (ns, name), original in prior_clusters.items():
            old_status = original.get("status", {})
            while time.monotonic() < deadline:
                obj = self.k.get(f"clusters.postgresql.cnpg.io/{name}", ns)
                require(obj["metadata"]["uid"] == original["metadata"]["uid"], "CNPG Cluster identity changed during reconciliation")
                status = obj.get("status", {})
                fingerprint = status.get("operatorCertificateFingerprint")
                ready = any(c.get("type") == "Ready" and c.get("status") == "True" for c in status.get("conditions", []))
                # The fingerprint is per manager process (cluster_operator_cert.go).
                # A changed value distinguishes a new reconciliation from a stale Ready.
                if (ready and status.get("phase") == "Cluster in healthy state" and fingerprint
                        and (not fresh or fingerprint != old_status.get("operatorCertificateFingerprint"))):
                    break
                time.sleep(2)
            else:
                raise Refusal(f"{ns}/{name}: expected a healthy reconciliation by the current operator")
        if prior_clusters and fresh:
            path = f"/api/v1/namespaces/{OPERATOR_NS}/pods/{pod_name}:8080/proxy/metrics"
            while time.monotonic() < deadline:
                metrics = self.k.run("get", "--raw", path)
                # The new leader starts with fresh counters; do not count the
                # requeue used to propagate the instance-manager fingerprint.
                success = re.search(r'^controller_runtime_reconcile_total\{controller="cluster",result="success"\} ([^\s]+)$', metrics, re.M)
                if success and re.fullmatch(r"[0-9]+(?:\.[0-9]+)?(?:e\+[0-9]+)?", success[1]) and float(success[1]) > 0:
                    break
                time.sleep(2)
            else:
                raise Refusal("new CNPG leader did not complete a Cluster reconciliation")
        self.admission()
        require(self.leader() == leader, "CNPG leader changed during health verification")

    def admission_preflight(self):
        self.guard.single_apiserver()
        self.guard.pod_security()
        self.guard.service_accounts()

    def clear_restored_marker(self, deploy):
        print("WARNING: broad CNPG access had come back; clearing the stale scope marker", file=sys.stderr)
        self.completion(deploy, complete=False)
        result = self.preflight()
        require(result[0] == "watched", "CNPG inputs changed clearing stale scope marker")
        return result

    def apply(self):
        state, deploy, _, clusters = self.preflight()
        self.admission_preflight()
        if state == "restored":
            state, deploy, _, clusters = self.clear_restored_marker(deploy)
        if state == "scoped":
            self.guard.prove(self.k.args.timeout)
            self.guard.service_accounts(operator=True)
            self.wait_healthy(True, None, clusters, fresh=False)
            print("CNPG scope already present; no persisted changes")
            return
        if state == "clean":
            self.create_roles("bootstrap")
            self.guard.create_policy("bootstrap")
            self.k.create([d for d in self.operator if d["kind"] not in {"Namespace", "Deployment"}])
            self.k.run("wait", "--for=condition=Established", *(f"crd/{name}" for name in sorted(self.crds)),
                       f"--timeout={self.k.args.timeout}s", timeout=self.k.args.timeout + 10)
            self.guard.prove(self.k.args.timeout)
            self.k.create([one(self.operator, "Deployment", OPERATOR)])
            self.wait_healthy(True, None, clusters, fresh=True)
        elif state == "unproved":
            self.guard.prove(self.k.args.timeout)
            old_leader = self.leader()
            self.restart(deploy, watched=True)
            self.wait_healthy(True, old_leader, clusters, fresh=True)
        else:
            watched = state == "watched"
            if state == "baseline":
                self.wait_healthy(False, None, clusters, fresh=False)
            self.create_roles("existing")
            self.guard.create_policy("existing")
            self.guard.prove(self.k.args.timeout)
            old_leader = self.leader()
            if watched:
                self.restart(deploy, watched=True)
            else:
                self.change_env(deploy, self.baseline_env, self.desired_env)
            self.wait_healthy(True, old_leader, clusters, fresh=True)
            state, deploy, _, clusters = self.preflight()
            require(state == "watched", "CNPG inputs changed before RBAC reduction")
            old_leader = self.leader()
            self.replace_rules(self.broad, self.narrow)
            self.restart(deploy, watched=True)
            self.wait_healthy(True, old_leader, clusters, fresh=True)
        state, deploy, _, _ = self.preflight()
        require(state == "unproved", "CNPG inputs changed before recording completion")
        self.guard.service_accounts(operator=True)
        self.completion(deploy, complete=True)
        state, *_ = self.preflight()
        require(state == "scoped", "final CNPG scope differs from expected state")
        print("CNPG scope verified")

    def rollback_check(self, check, *args):
        try:
            check(*args)
        except CHECK_ERRORS as exc:
            print(f"WARNING: rollback {check.__name__ if hasattr(check, '__name__') else check}: {exc}", file=sys.stderr)

    def rollback(self):
        state, deploy, scope, clusters = self.preflight()
        for check in (self.guard.single_apiserver, self.guard.pod_security, self.guard.service_accounts):
            self.rollback_check(check)
        if state == "baseline":
            self.wait_healthy(False, None, clusters, fresh=False)
            print("CNPG already matches the broad baseline; no persisted changes")
            return
        policy = self.guard.policy_state()
        origins = {origin for _, _, origin in scope} | {obj["metadata"]["annotations"][ORIGIN] for obj in policy}
        require(state != "clean" and origins == {"existing"}, "no verified broad baseline to restore (clean bootstrap or drift)")
        if len(policy) == 2:
            self.rollback_check(self.guard.prove, self.k.args.timeout)
        _, clusters = self.inventory()
        self.guard.read_webhooks(installed=True)
        if state == "restored":
            state, deploy, scope, clusters = self.clear_restored_marker(deploy)
        old_leader = self.leader()
        if state == "scoped":
            self.completion(deploy, complete=False)
            state, deploy, scope, _ = self.preflight()
            require(state == "unproved", "CNPG state changed after removing the completion marker")
        if state == "unproved":
            self.replace_rules(self.narrow, self.broad)
        if state in ("watched", "unproved"):
            self.change_env(deploy, self.desired_env, self.baseline_env)
        else:
            self.restart(deploy, watched=False)
        self.wait_healthy(False, old_leader, clusters, fresh=True)
        self.identity()
        require(self.scope_objects() == scope, "scope RBAC changed before cleanup")
        for kind, obj, _ in reversed(scope):
            meta = obj["metadata"]
            ns = meta["namespace"]
            # UID and resourceVersion preconditions protect against replacing
            # or taking ownership of a same-name object between check and delete.
            url = f"/apis/rbac.authorization.k8s.io/v1/namespaces/{ns}/{kind}s/{SCOPE_NAME}"
            self.k.run("delete", "--raw", url, "-f", "-", stdin=json.dumps({
                "apiVersion": "v1", "kind": "DeleteOptions", "preconditions": {
                    "uid": meta["uid"], "resourceVersion": meta["resourceVersion"],
                },
            }))
        self.guard.read_webhooks(installed=True)
        self.guard.remove_policy()
        state, *_ = self.preflight()
        require(state == "baseline", "CNPG rollback does not match the baseline")
        print("CNPG scope rollback verified")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("apply", "rollback"))
    parser.add_argument("--manifest", required=True, type=pathlib.Path)
    parser.add_argument("--kubeconfig", required=True, type=pathlib.Path)
    parser.add_argument("--cluster-uid", required=True, type=uuid.UUID)
    parser.add_argument("--timeout", type=int, default=420)
    parser.add_argument("--kubectl", default="kubectl")
    args = parser.parse_args()
    args.cluster_uid = str(args.cluster_uid)
    try:
        require(args.kubeconfig.is_file(), "explicit kubeconfig file required")
        require(args.timeout > 0, "timeout must be positive seconds")
        tools = (args.kubectl, "openssl") if args.action == "apply" else (args.kubectl,)
        for tool in tools:
            require(shutil.which(tool) is not None, f"required tool not found: {tool}")
        source = upstream(args.manifest.read_bytes())
        scope = Scope(Kubectl(args), source)
        getattr(scope, args.action)()
    except CHECK_ERRORS as exc:
        # TimeoutExpired contains argv but never stdin. Do not expose output.
        print(f"CNPG scope stopped: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
