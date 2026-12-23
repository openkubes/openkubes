"""Admission guards for the CloudNativePG scope transition."""
import base64
from concurrent.futures import ThreadPoolExecutor
import copy
import json
import pathlib
import re
import subprocess
import time
import uuid

import yaml

from render import DATABASE_NS, OPERATOR_NS

POLICY_NAME = "cnpg-manager-webhook-ca-only"
ORIGIN = "openkubes.io/cnpg-scope-origin"
GROUP = "admissionregistration.k8s.io"
POLICY_TYPES = ("validatingadmissionpolicy", "validatingadmissionpolicybinding")
POLICY_RESOURCES = ("validatingadmissionpolicies", "validatingadmissionpolicybindings")
WEBHOOK_TYPES = ("MutatingWebhookConfiguration", "ValidatingWebhookConfiguration")
USER = f"system:serviceaccount:{OPERATOR_NS}:cnpg-manager"
AS_OPERATOR = (f"--as={USER}", "--as-group=system:authenticated", "--as-group=system:serviceaccounts",
               f"--as-group=system:serviceaccounts:{OPERATOR_NS}")
META_MESSAGE = "CNPG webhook target and metadata must not change"
WEBHOOK_MESSAGE = "CNPG may only update webhook caBundle fields"


def policy_documents():
    return list(yaml.safe_load_all(pathlib.Path(__file__).with_name("webhook-policy.yaml").read_text()))


def stable_metadata(meta):
    # These are set by the API server, not by the pinned manifest.
    return {k: v for k, v in meta.items() if k not in {
        "uid", "resourceVersion", "generation", "creationTimestamp", "managedFields", "selfLink",
    }}


def canonical_webhook(doc):
    """Normalize v1 API defaulting and caBundle, not configuration drift."""
    result = copy.deepcopy(doc)
    result["metadata"] = stable_metadata(result["metadata"])
    for webhook in result["webhooks"]:
        webhook["clientConfig"].pop("caBundle", None)
        if "service" in webhook["clientConfig"]:
            webhook["clientConfig"]["service"].setdefault("port", 443)
        webhook.setdefault("failurePolicy", "Fail")
        webhook.setdefault("matchPolicy", "Equivalent")
        webhook.setdefault("namespaceSelector", {})
        webhook.setdefault("objectSelector", {})
        webhook.setdefault("timeoutSeconds", 10)
        if result["kind"] == "MutatingWebhookConfiguration":
            webhook.setdefault("reinvocationPolicy", "Never")
        for rule in webhook["rules"]:
            rule.setdefault("scope", "*")
    return result


def pod_probe(namespace, mode):
    security = {"allowPrivilegeEscalation": False, "capabilities": {"drop": ["ALL"]}, "readOnlyRootFilesystem": True}
    spec = {"automountServiceAccountToken": False, "restartPolicy": "Never", "securityContext": {
        "runAsNonRoot": True, "runAsUser": 65534, "seccompProfile": {"type": "RuntimeDefault"}},
        "containers": [{"name": "scope-probe", "image": "registry.k8s.io/pause:3.10", "securityContext": security}]}
    if mode == "privileged":
        security.pop("allowPrivilegeEscalation")
        security["privileged"] = True
    else:
        spec["volumes"] = [{"name": "scope-probe", "hostPath": {"path": "/cnpg-scope-admission-fixture", "type": "Directory"}}]
        spec["containers"][0]["volumeMounts"] = [{"name": "scope-probe", "mountPath": "/fixture", "readOnly": True}]
    return {"apiVersion": "v1", "kind": "Pod", "metadata": {"namespace": namespace,
            "name": "cnpg-scope-psa-" + uuid.uuid4().hex[:12]}, "spec": spec}


def negative_patches(doc):
    hooks = doc["webhooks"]
    labels = dict(doc["metadata"].get("labels") or {})
    labels["openkubes.io/cnpg-ca-scope-probe"] = "deny"
    yield "metadata", META_MESSAGE, [{"op": "add", "path": "/metadata/labels", "value": labels}]
    for i in (0, len(hooks) - 1):
        prefix = f"/webhooks/{i}"
        operations = ["DELETE"] if hooks[i]["rules"][0]["operations"] != ["DELETE"] else ["UPDATE"]
        client = dict(hooks[i]["clientConfig"], url="https://cnpg-scope-probe.invalid/webhook")
        del client["service"]
        for path, value in (("rules/0/operations", operations), ("clientConfig/service/name", "cnpg-webhook-scope-probe"), ("clientConfig", client)):
            yield f"{i}:{path}", WEBHOOK_MESSAGE, [{"op": "replace", "path": f"{prefix}/{path}", "value": value}]
    yield "removed webhook", WEBHOOK_MESSAGE, [{"op": "remove", "path": "/webhooks/0"}]
    yield "reordered webhooks", WEBHOOK_MESSAGE, [{"op": "replace", "path": "/webhooks", "value": hooks[::-1]}]


class Admission:
    def __init__(self, kube, source, require):
        self.k = kube
        self.require = require
        self.policy = policy_documents()
        self.pinned_webhooks = {d["kind"]: d for d in source if d["kind"] in WEBHOOK_TYPES}

    def single_apiserver(self):
        endpoints = self.k.get("endpoints/kubernetes", "default")
        addresses = [
            entry["ip"] for subset in endpoints.get("subsets", [])
            for key in ("addresses", "notReadyAddresses") for entry in subset.get(key, [])
        ]
        self.require(len(addresses) == 1 and isinstance(addresses[0], str) and bool(addresses[0]),
                     "CNPG policy rollout requires exactly one Kubernetes API server endpoint")

    def _names(self, resource, namespace=None):
        flags = ("-n", namespace) if namespace else ()
        output = self.k.run("get", resource, *flags, "-o", "name")
        names = []
        # RBAC names are path-segment names, not DNS names (e.g. system:discovery).
        pattern = r"[^/%\s]+" if resource.endswith(".rbac.authorization.k8s.io") else r"[a-z0-9][a-z0-9.-]*"
        for line in output.splitlines():
            kind, sep, name = line.partition("/")
            self.require(bool(kind and sep and re.fullmatch(pattern, name)), f"malformed {resource} inventory")
            names.append(name)
        return names

    def _database_subjects(self):
        prefix = "system:serviceaccount:"
        users = {(ns, name) for ns in DATABASE_NS for name in self._names("serviceaccounts", ns)}
        for resource in ("rolebindings.rbac.authorization.k8s.io", "clusterrolebindings.rbac.authorization.k8s.io"):
            for binding in self.k.get(resource, all_namespaces=resource.startswith("rolebindings"))["items"]:
                for subject in binding.get("subjects", []):
                    kind, name = subject["kind"], subject["name"]
                    if kind == "ServiceAccount":
                        ns = subject.get("namespace") or binding["metadata"].get("namespace")
                    elif kind == "User" and name.startswith(prefix):
                        ns, sep, name = name[len(prefix):].partition(":")
                        self.require(bool(sep and name), "malformed ServiceAccount user binding")
                    else:
                        continue
                    if ns in DATABASE_NS:
                        users.add((ns, name))
        yield from ((prefix + ns + ":" + name, ns) for ns, name in sorted(users))
        yield from ((None, ns) for ns in (None, *DATABASE_NS))

    def _access_reviews(self, user, namespace, checks):
        groups = ["system:authenticated", "system:serviceaccounts"]
        if namespace:
            groups.append(f"system:serviceaccounts:{namespace}")
        identity = dict(groups=groups, **({"user": user} if user else {}))
        docs = [{"apiVersion": "authorization.k8s.io/v1", "kind": "SubjectAccessReview",
                 "spec": dict(identity, resourceAttributes=attrs)} for attrs in checks]
        output = self.k.run("create", "-f", "-", "-o", "json", timeout=120,
                            stdin=json.dumps({"apiVersion": "v1", "kind": "List", "items": docs})).strip()
        answers, decoder = [], json.JSONDecoder()
        while output:
            response, end = decoder.raw_decode(output)
            answers.append(response)
            output = output[end:].lstrip()
        if len(answers) == 1 and answers[0].get("kind") == "List":
            answers = answers[0]["items"]
        self.require(len(answers) == len(docs), "incomplete SubjectAccessReview batch")
        for expected, actual in zip(docs, answers):
            status = actual.get("status") or {}
            self.require(actual.get("kind") == "SubjectAccessReview" and actual.get("spec") == expected["spec"] and
                         status.get("allowed") is False and not status.get("evaluationError"),
                         f"cannot prove {user or groups[-1]} is denied {expected['spec']['resourceAttributes']}")

    def service_accounts(self, operator=False):
        resources = self.k.run("api-resources", f"--api-group={GROUP}", "--verbs=list", "-o", "name").splitlines()
        configs = {"mutatingwebhookconfigurations", "validatingwebhookconfigurations"}
        guarded = configs | set(POLICY_RESOURCES)
        discovered = {line.removesuffix("." + GROUP) for line in resources if line.endswith("." + GROUP)}
        self.require(guarded <= discovered, "incomplete admission configuration discovery for the access audit")
        guarded |= discovered & {"mutatingadmissionpolicies", "mutatingadmissionpolicybindings"}
        checks = []

        def add(resource, group, namespace, verbs, named_verbs=(), subresource=None, skip=()):
            base = dict(resource=resource, **({"group": group} if group else {}), **({"namespace": namespace} if namespace else {}))
            if subresource:
                base["subresource"] = subresource
            checks.extend(dict(base, verb=verb) for verb in verbs)
            if named_verbs:
                for name in self._names(f"{resource}.{group}" if group else resource, namespace):
                    checks.extend(dict(base, verb=verb, name=name) for verb in named_verbs if (name, verb) not in skip)

        write, named = ("create", "update", "patch", "delete", "deletecollection"), ("update", "patch", "delete")
        for ns in ("cert-manager", "vault"):
            add("secrets", "", ns, ("get", "list", "watch"), ("get", "list", "watch"))
            add("pods", "", ns, ("create",))
            add("pods", "", ns, ("create",), ("create",), "exec")
            for resource in ("roles", "rolebindings"):
                add(resource, "rbac.authorization.k8s.io", ns, write, named)
        allowed_ca_writes = {(doc["metadata"]["name"], verb) for doc in self.pinned_webhooks.values() for verb in ("update", "patch")}
        for resource in sorted(guarded):
            add(resource, GROUP, None, write, named, skip=allowed_ca_writes if operator and resource in configs else ())
        if operator:
            self._access_reviews(USER, OPERATOR_NS, checks)
        else:
            subjects = list(self._database_subjects())
            with ThreadPoolExecutor(max_workers=4) as pool:
                # Consume the results so any failed subject fails the audit.
                for _ in pool.map(lambda subject: self._access_reviews(*subject, checks), subjects):
                    pass

    def pod_security(self):
        for namespace in (*DATABASE_NS, OPERATOR_NS):
            for mode in ("privileged", "hostPath"):
                result = self.k.execute("create", "--dry-run=server", "-f", "-", stdin=json.dumps(pod_probe(namespace, mode)))
                self.require(result.returncode != 0 and "violates PodSecurity" in result.stderr and mode in result.stderr,
                             f"{namespace}: {mode} dry run was not denied by Pod Security")

    def read_webhooks(self, installed):
        webhooks = []
        for kind, expected in self.pinned_webhooks.items():
            live = self.k.get(f"{kind.lower()}/{expected['metadata']['name']}", optional=not installed)
            if not installed:
                self.require(live is None, f"{kind}: unexpected webhook configuration on clean bootstrap")
                continue
            self.require(canonical_webhook(live) == canonical_webhook(expected), f"{kind}: live configuration differs from the pin")
            webhooks.append(live)
        return webhooks

    def policy_state(self):
        found = []
        for kind, expected in zip(POLICY_TYPES, self.policy):
            ref = f"{kind}/{POLICY_NAME}"
            actual = self.k.get(ref, optional=True)
            if actual is not None:
                subset = {k: v for k, v in actual.items() if k != "status"}
                subset["metadata"] = copy.deepcopy(stable_metadata(actual["metadata"]))
                origin = (subset["metadata"].pop("annotations", None) or {}).get(ORIGIN)
                self.require(origin in ("existing", "bootstrap") and subset == expected and
                             actual["metadata"]["annotations"] == {ORIGIN: origin}, f"{ref}: foreign policy or policy drift")
                found.append(actual)
        self.require(not found or found[0]["kind"] == self.policy[0]["kind"], "CNPG admission policy binding exists without its policy")
        self.require(len({o["metadata"]["annotations"][ORIGIN] for o in found}) <= 1, "CNPG admission policy origin drifted")
        return found

    def create_policy(self, origin):
        existing = self.policy_state()
        self.require(all(obj["metadata"]["annotations"][ORIGIN] == origin for obj in existing), "CNPG policy origin differs from scope")
        for obj in copy.deepcopy(self.policy[len(existing):]):
            obj["metadata"]["annotations"] = {ORIGIN: origin}
            self.k.create([obj])

    def _check_update(self, doc, patch):
        resource = doc["kind"].lower() + "/" + doc["metadata"]["name"]
        return self.k.execute("patch", resource, *AS_OPERATOR, "--dry-run=server", "--type=json",
                              "--patch-file=/dev/stdin", "-o", "json", stdin=json.dumps(patch), timeout=10)

    def prove(self, timeout):
        # Use an unrelated, ephemeral certificate so a patch against the current
        # bundle cannot be a no-op. No private key is persisted or printed.
        cert = subprocess.run(["openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:prime256v1",
                               "-nodes", "-keyout", "/dev/null", "-subj", "/CN=CNPG scope dry run", "-days", "1"],
                              capture_output=True, timeout=10)
        self.require(cert.returncode == 0 and b"BEGIN CERTIFICATE" in cert.stdout, "cannot generate the dry-run CA")
        ca_bundle = base64.b64encode(cert.stdout).decode("ascii")
        deadline = time.monotonic() + min(timeout, 60)
        while time.monotonic() < deadline:
            policy = self.policy_state()
            self.require(len(policy) == 2, "CNPG admission guard is incomplete")
            status = policy[0].get("status") or {}
            checking = status.get("typeChecking")
            generation = policy[0]["metadata"].get("generation")
            if type(generation) is int and generation > 0 and status.get("observedGeneration") == generation and isinstance(checking, dict):
                self.require(checking.get("expressionWarnings", []) == [], "CNPG admission policy has CEL type-check warnings")
                break
            time.sleep(2)
        else:
            self.require(False, "CNPG admission policy generation was not type checked")
        webhooks = self.read_webhooks(installed=True)
        unmet = ["no time left after type checking"]
        while time.monotonic() < deadline:
            unmet = []
            for doc in webhooks:
                self.require(doc["webhooks"][0]["clientConfig"].get("caBundle") != ca_bundle, "dry-run caBundle change would be a no-op")
                for label, message, patch in negative_patches(doc):
                    result = self._check_update(doc, patch)
                    if not (result.returncode != 0 and POLICY_NAME in result.stderr and message in result.stderr):
                        unmet.append(f"{doc['kind']} {label} denial")
                positive = self._check_update(doc, [{"op": "add", "path": "/webhooks/0/clientConfig/caBundle", "value": ca_bundle}])
                if positive.returncode != 0 or json.loads(positive.stdout)["webhooks"][0]["clientConfig"].get("caBundle") != ca_bundle:
                    unmet.append(f"{doc['kind']} caBundle allowance")
            if not unmet:
                return
            time.sleep(2)
        self.require(False, "CNPG webhook dry-run proof did not converge: " + ", ".join(unmet))

    def remove_policy(self):
        found = self.policy_state()
        for resource, obj in reversed(list(zip(POLICY_RESOURCES, found))):
            meta = obj["metadata"]
            self.k.run("delete", "--raw", f"/apis/{GROUP}/v1/{resource}/{POLICY_NAME}", "-f", "-", stdin=json.dumps({
                "apiVersion": "v1", "kind": "DeleteOptions",
                "preconditions": {"uid": meta["uid"], "resourceVersion": meta["resourceVersion"]},
            }))
