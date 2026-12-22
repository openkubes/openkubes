"""Tests for post-render. Run from the repository root:
python3 -m unittest discover -s platform/networking/cert-manager/ok-shared-cainjector
"""
import subprocess
import unittest
from pathlib import Path

import yaml

HERE = Path(__file__).resolve().parent
SECRET_RULE = """  - apiGroups: [""]
    resources: ["secrets"]
    verbs: ["get", "list", "watch"]
"""
# The relevant documents of chart cert-manager v1.17.2, in its own formatting.
MANIFEST = """---
# Source: cert-manager/templates/cainjector-serviceaccount.yaml
apiVersion: v1
kind: ServiceAccount
metadata:
  name: cert-manager-cainjector
  namespace: cert-manager
---
# Source: cert-manager/templates/cainjector-config.yaml
---
# Source: cert-manager/templates/cainjector-rbac.yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: cert-manager-cainjector
rules:
  - apiGroups: ["cert-manager.io"]
    resources: ["certificates"]
    verbs: ["get", "list", "watch"]
""" + SECRET_RULE + """  - apiGroups: [""]
    resources: ["events"]
    verbs: ["get", "create", "update", "patch"]
---
# Source: cert-manager/templates/rbac.yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: cert-manager-controller-issuers
rules:
  - apiGroups: [""]
    resources: ["secrets"]
    verbs: ["get", "list", "watch", "create", "update", "delete"]
---
# Source: cert-manager/templates/cainjector-rbac.yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: cert-manager-cainjector
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: cert-manager-cainjector
subjects:
  - name: cert-manager-cainjector
    namespace: cert-manager
    kind: ServiceAccount
---
# Source: cert-manager/templates/rbac.yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: cert-manager-controller-issuers
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: ClusterRole, name: cert-manager-controller-issuers}
subjects:
  - {name: cert-manager, namespace: cert-manager, kind: ServiceAccount}
---
# Source: cert-manager/templates/cainjector-rbac.yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: cert-manager-cainjector:leaderelection
  namespace: kube-system
rules:
  - apiGroups: ["coordination.k8s.io"]
    resources: ["leases"]
    verbs: ["get", "update", "patch"]
---
# Source: cert-manager/templates/cainjector-rbac.yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: cert-manager-cainjector:leaderelection
  namespace: kube-system
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: Role, name: "cert-manager-cainjector:leaderelection"}
subjects:
  - {kind: ServiceAccount, name: cert-manager-cainjector, namespace: cert-manager}
"""
SERVICE_ACCOUNT = "{kind: ServiceAccount, name: cert-manager-cainjector, namespace: cert-manager}"
FIRST_RULE = '  - apiGroups: ["cert-manager.io"]\n'
SCOPED = "cert-manager-cainjector-source-secrets"

ADDED = f"""---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: {SCOPED}
  namespace: cert-manager
  labels: {{app.kubernetes.io/instance: cert-manager, app.kubernetes.io/component: cainjector, app.kubernetes.io/managed-by: Helm}}
rules:
  - {{apiGroups: [""], resources: [secrets], verbs: [get, list, watch]}}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: {SCOPED}
  namespace: cert-manager
  labels: {{app.kubernetes.io/instance: cert-manager, app.kubernetes.io/component: cainjector, app.kubernetes.io/managed-by: Helm}}
roleRef: {{apiGroup: rbac.authorization.k8s.io, kind: Role, name: {SCOPED}}}
subjects:
  - {{kind: ServiceAccount, name: cert-manager-cainjector, namespace: cert-manager}}
"""
DEPLOYMENT = """---
apiVersion: apps/v1
kind: Deployment
metadata: {name: cert-manager-cainjector, namespace: cert-manager}
"""


def rbac(kind, name, body, namespace=None):
    where = f", namespace: {namespace}" if namespace else ""
    return f"---\napiVersion: rbac.authorization.k8s.io/v1\nkind: {kind}\nmetadata: {{name: {name}{where}}}\n{body}\n"


def binding(kind, subject, role_kind="ClusterRole", role="cert-manager-controller-issuers", namespace=None):
    return rbac(kind, "extra", f"roleRef: {{apiGroup: rbac.authorization.k8s.io, kind: {role_kind}, name: {role}}}\nsubjects: [{subject}]", namespace)


def post_render(manifest):
    return subprocess.run([HERE / "post-render"], input=manifest.encode(), capture_output=True, timeout=30, check=False)


class PostRender(unittest.TestCase):
    def refused(self, manifest, reason):
        result = post_render(manifest)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(result.stdout, b"")
        self.assertIn(reason, result.stderr.decode())

    def replaced(self, old, new):
        self.assertEqual(MANIFEST.count(old), 1, old)
        return MANIFEST.replace(old, new)

    def test_removes_one_rule_and_adds_two_objects(self):
        result = post_render(MANIFEST)
        self.assertEqual((result.returncode, result.stderr), (0, b""))
        output = result.stdout.decode()
        kept = self.replaced(SECRET_RULE + '  - apiGroups: [""]\n    resources: ["events"]', '  - apiGroups: [""]\n    resources: ["events"]')
        self.assertEqual(output, ADDED + kept)

    def test_gives_the_new_access_before_anything_else(self):
        """Helm applies the output in order: a Pod started before the RoleBinding exists is forbidden to list Secrets."""
        for name, manifest in {"separator first": MANIFEST, "no separator first": MANIFEST[len("---\n"):], "blank line first": "\n" + MANIFEST}.items():
            with self.subTest(name):
                result = post_render(manifest + DEPLOYMENT)
                self.assertEqual(result.returncode, 0, result.stderr)
                objects = [(item["kind"], item["metadata"]["name"]) for item in yaml.safe_load_all(result.stdout) if item]
                before = [(item["kind"], item["metadata"]["name"]) for item in yaml.safe_load_all(manifest + DEPLOYMENT) if item]
                self.assertEqual(objects, [("Role", SCOPED), ("RoleBinding", SCOPED), *before])
                self.assertLess(objects.index(("RoleBinding", SCOPED)), objects.index(("ClusterRole", "cert-manager-cainjector")))
                self.assertLess(objects.index(("RoleBinding", SCOPED)), objects.index(("Deployment", "cert-manager-cainjector")))

    def test_accepts_the_rule_at_the_end_and_a_manifest_without_a_final_newline(self):
        events = '  - apiGroups: [""]\n    resources: ["events"]\n    verbs: ["get", "create", "update", "patch"]\n'
        kept = self.replaced(SECRET_RULE + events, events)
        for manifest, expected in ((self.replaced(SECRET_RULE + events, events + SECRET_RULE), kept), (MANIFEST.rstrip("\n"), kept.rstrip("\n"))):
            result = post_render(manifest)
            self.assertEqual((result.returncode, result.stdout.decode()), (0, ADDED + expected), result.stderr)

    def test_refuses_an_unexpected_secret_rule(self):
        other = "does not have exactly the expected Secret rule"
        for name, rule in {
            "absent": "",
            "twice": SECRET_RULE * 2,
            "other verbs": SECRET_RULE.replace(', "watch"', ""),
            "a resource name": SECRET_RULE + '    resourceNames: ["one"]\n',
            "more resources": SECRET_RULE.replace('"secrets"', '"secrets", "events"'),
            "every resource": SECRET_RULE + '  - {apiGroups: [""], resources: ["*"], verbs: [get]}\n',
            "every group": SECRET_RULE + '  - {apiGroups: ["*"], resources: [secrets], verbs: [get]}\n',
            "one named Secret": SECRET_RULE + '  - {apiGroups: [""], resources: [secrets], verbs: [get], resourceNames: [one]}\n',
        }.items():
            with self.subTest(name):
                self.refused(self.replaced(FIRST_RULE, rule + FIRST_RULE).replace(SECRET_RULE + '  - apiGroups: [""]\n    resources: ["events"]', '  - apiGroups: [""]\n    resources: ["events"]'), other)

    def test_refuses_a_missing_repeated_or_aggregated_role(self):
        self.refused(self.replaced("  name: cert-manager-cainjector\nrules:", "  name: other\nrules:"), "ClusterRole/cert-manager-cainjector is missing")
        self.refused(MANIFEST + rbac("ClusterRole", "cert-manager-cainjector", "rules: []"), "exists twice")
        self.refused(self.replaced("  name: cert-manager-cainjector\nrules:", "  name: cert-manager-cainjector\naggregationRule: {}\nrules:"), "is aggregated")

    def test_refuses_another_role_that_gives_the_cainjector_secrets(self):
        for name, subject in {
            "service account": SERVICE_ACCOUNT,
            "user name": '{kind: User, name: "system:serviceaccount:cert-manager:cert-manager-cainjector"}',
            "all users": '{kind: Group, name: "system:authenticated"}',
            "all service accounts": '{kind: Group, name: "system:serviceaccounts"}',
            "service accounts of the namespace": '{kind: Group, name: "system:serviceaccounts:cert-manager"}',
        }.items():
            for kind, namespace in (("ClusterRoleBinding", None), ("RoleBinding", "vault")):
                with self.subTest(name, kind=kind):
                    self.refused(MANIFEST + binding(kind, subject, namespace=namespace), "also gives the cainjector Secrets")
        named = rbac("Role", "named", 'rules: [{apiGroups: [""], resources: [secrets], verbs: [get], resourceNames: [one]}]', "vault")
        self.refused(MANIFEST + named + binding("RoleBinding", SERVICE_ACCOUNT, "Role", "named", "vault"), "also gives the cainjector Secrets")
        # A RoleBinding subject without a namespace is a ServiceAccount of the binding's own namespace.
        short = "{kind: ServiceAccount, name: cert-manager-cainjector}"
        self.refused(MANIFEST + binding("RoleBinding", short, namespace="cert-manager"), "also gives the cainjector Secrets")
        self.refused(MANIFEST + binding("RoleBinding", short), "also gives the cainjector Secrets")
        self.assertEqual(post_render(MANIFEST + binding("RoleBinding", short, namespace="vault")).returncode, 0)
        aggregated = rbac("ClusterRole", "sum", "aggregationRule: {}\nrules: []")
        self.refused(MANIFEST + aggregated + binding("ClusterRoleBinding", SERVICE_ACCOUNT, role="sum"), "also gives the cainjector Secrets")
        self.refused(MANIFEST + binding("ClusterRoleBinding", SERVICE_ACCOUNT, role="cluster-admin"), "bound to the cainjector but not in the manifest")

    def test_accepts_secret_access_of_other_subjects(self):
        other = '{kind: ServiceAccount, name: cert-manager-cainjector, namespace: other}'
        self.assertEqual(post_render(MANIFEST + binding("ClusterRoleBinding", other)).returncode, 0)

    def test_refuses_objects_that_are_already_there(self):
        self.refused(MANIFEST + rbac("Role", SCOPED, "rules: []", "cert-manager"), f"Role/{SCOPED} is already")
        self.refused(MANIFEST + rbac("RoleBinding", SCOPED, "subjects: []", "cert-manager"), f"RoleBinding/{SCOPED} is already")
        self.refused(post_render(MANIFEST).stdout.decode(), "is already in the manifest")

    def test_refuses_a_malformed_or_empty_manifest_without_quoting_it(self):
        self.refused("", "is empty")
        self.refused("---\n# only a comment\n", "is empty")
        result = post_render(MANIFEST + "---\nmarker: [\n")
        self.assertEqual((result.returncode, result.stdout, result.stderr), (1, b"", b"post-render: the manifest is malformed\n"))
        self.refused(MANIFEST + "---\njust text\n", "not a Kubernetes object")
        self.refused(MANIFEST + "---\napiVersion: v1\nkind: List\nmetadata: {}\nitems: []\n", "unexpected List")
        self.refused(self.replaced("rules:\n" + FIRST_RULE, "rules:\n  - text\n" + FIRST_RULE), "malformed")

    def test_refuses_repeated_keys(self):
        extra = binding("ClusterRoleBinding", SERVICE_ACCOUNT)
        for name, manifest in {
            "subjects": MANIFEST + extra + "subjects: []\n",
            "quoted": MANIFEST + extra + '"subjects": []\n',
            "nested": self.replaced("  name: cert-manager-controller-issuers\nrules:", "  name: x\n  name: cert-manager-controller-issuers\nrules:"),
            "another document": MANIFEST + "---\napiVersion: v1\nkind: ConfigMap\nmetadata: {name: a}\ndata: {a: b, a: c}\n",
        }.items():
            with self.subTest(name):
                self.refused(manifest, "a mapping key is repeated")

    def test_refuses_a_rule_that_it_cannot_cut_out(self):
        body = self.replaced(SECRET_RULE, "").replace(FIRST_RULE + '    resources: ["certificates"]\n    verbs: ["get", "list", "watch"]\n  - apiGroups: [""]\n    resources: ["events"]\n    verbs: ["get", "create", "update", "patch"]\n',
            '  [{apiGroups: [""], resources: [secrets], verbs: [get, list, watch]}, {apiGroups: [""], resources: [events], verbs: [get]}]\n')
        self.refused(body, "cannot be cut out")


if __name__ == "__main__":
    unittest.main()
