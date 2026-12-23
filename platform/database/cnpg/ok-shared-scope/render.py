#!/usr/bin/env python3
"""Render the two CNPG scope phases from the exact upstream v1.30.0 input."""
import argparse
import copy
import hashlib
import pathlib
import sys

import yaml

PIN = "f8bede43fe4ee0d478c2355b204a36876b2ae4faac60f2a9452280b293da3b88"
OPERATOR_NS = "cnpg-system"
DATABASE_NS = ("keycloak", "openkubes-console")
SCOPE_NAME = "cnpg-manager-scope"
OPERATOR = "cnpg-controller-manager"
WATCH = "WATCH_NAMESPACE"
RBAC = "rbac.authorization.k8s.io"
WEBHOOKS = ("mutatingwebhookconfigurations", "validatingwebhookconfigurations")


def rule(group, resource, *verbs, names=None):
    obj = {"apiGroups": [group], "resources": [resource], "verbs": list(verbs)}
    if names is not None:
        obj["resourceNames"] = list(names)
    return obj


def one(documents, kind, name):
    matches = [doc for doc in documents if doc["kind"] == kind and doc["metadata"]["name"] == name]
    if len(matches) != 1:
        raise ValueError(f"expected exactly one {kind}/{name}")
    return matches[0]


def upstream(raw):
    if hashlib.sha256(raw).hexdigest() != PIN:
        raise ValueError("CNPG manifest does not match the v1.30.0 SHA-256 pin")
    docs = [doc for doc in yaml.safe_load_all(raw) if doc is not None]
    return docs


def manager(deployment):
    containers = deployment["spec"]["template"]["spec"]["containers"]
    if len(containers) != 1 or containers[0]["name"] != "manager":
        raise ValueError("unexpected CNPG manager containers")
    return containers[0]


def watch_entry(container):
    entries = [env for env in container.get("env", []) if env.get("name") == WATCH]
    if not entries:
        return False
    if entries != [{"name": WATCH, "value": ",".join(DATABASE_NS)}]:
        raise ValueError("conflicting WATCH_NAMESPACE environment")
    return True


def privileges(source):
    role = one(source, "ClusterRole", "cnpg-manager")
    local = []
    cluster = []
    for original in role["rules"]:
        group, = original["apiGroups"]
        cluster_resources = {
            "": {"nodes"}, "admissionregistration.k8s.io": set(WEBHOOKS),
            "postgresql.cnpg.io": {"clusterimagecatalogs"},
        }.get(group, set())
        scoped = [resource for resource in original["resources"] if resource not in cluster_resources]
        if scoped:
            local.append(dict(original, resources=scoped))
        for resource in original["resources"]:
            if resource in cluster_resources:
                names = None
                if resource in WEBHOOKS:
                    kind = {WEBHOOKS[0]: "MutatingWebhookConfiguration", WEBHOOKS[1]: "ValidatingWebhookConfiguration"}[resource]
                    name = "cnpg-" + resource.split("webhook")[0] + "-webhook-configuration"
                    names = [one(source, kind, name)["metadata"]["name"]]
                cluster.append(rule(group, resource, *original["verbs"], names=names))
    if len(cluster) != 4:
        raise ValueError("unexpected CNPG cluster-scope rules")
    return local, cluster


def own_namespace_rules():
    # v1.30.0 source references relative to https://github.com/cloudnative-pg/cloudnative-pg/tree/v1.30.0
    return [
        # controller.go reads configuration directly; cluster_create.go reads
        # cnpg-default-monitoring through the external informer cache.
        rule("", "configmaps", "get", "list", "watch"),
        rule("", "secrets", "create", "get", "list", "patch", "update", "watch"),  # pkg/certs/k8s.go; internal/controller/plugin_controller.go
        rule("", "services", "get", "list", "update", "watch"),  # internal/controller/plugin_controller.go: plugin service watch and finalizers
        rule("", "events", "create", "patch"),  # internal/controller/plugin_controller.go: event recorder
        rule("apps", "deployments", "list"),  # pkg/certs/operator_deployment.go: findOperatorDeploymentByFilter
        rule("coordination.k8s.io", "leases", "create", "get", "update"),  # internal/cmd/manager/controller/controller.go: leader-election lock
        rule("discovery.k8s.io", "endpointslices", "get", "list", "watch"),  # internal/cmd/manager/controller/controller.go: plugin rollout informer
    ]


def render(source):
    local_rules, cluster_rules = privileges(source)
    prereqs = []
    for ns in (*DATABASE_NS, OPERATOR_NS):
        metadata = {"name": SCOPE_NAME, "namespace": ns}
        prereqs.extend([
            {"apiVersion": RBAC + "/v1", "kind": "Role", "metadata": metadata.copy(),
             "rules": own_namespace_rules() if ns == OPERATOR_NS else copy.deepcopy(local_rules)},
            {"apiVersion": RBAC + "/v1", "kind": "RoleBinding", "metadata": metadata.copy(),
             "roleRef": {"apiGroup": RBAC, "kind": "Role", "name": SCOPE_NAME},
             "subjects": [{"kind": "ServiceAccount", "name": "cnpg-manager", "namespace": OPERATOR_NS}]},
        ])
    operator = copy.deepcopy(source)
    one(operator, "ClusterRole", "cnpg-manager")["rules"] = cluster_rules
    container = manager(one(operator, "Deployment", OPERATOR))
    if watch_entry(container):
        raise ValueError("upstream already includes WATCH_NAMESPACE")
    container.setdefault("env", []).append({"name": WATCH, "value": ",".join(DATABASE_NS)})
    return prereqs, operator


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("phase", choices=["prerequisites", "operator"])
    parser.add_argument("manifest", type=pathlib.Path)
    args = parser.parse_args()
    try:
        phases = render(upstream(args.manifest.read_bytes()))
        output = yaml.safe_dump_all(phases[args.phase == "operator"], sort_keys=False, explicit_start=True)
    except (KeyError, OSError, TypeError, ValueError, yaml.YAMLError) as exc:
        print(f"CNPG scope: {exc}", file=sys.stderr)
        return 1
    sys.stdout.write(output)
    return 0


if __name__ == "__main__":
    sys.exit(main())
