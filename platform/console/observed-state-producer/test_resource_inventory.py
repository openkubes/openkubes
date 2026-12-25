import io
import json
import tempfile
import unittest
from unittest.mock import Mock
from urllib.error import HTTPError

import resource_inventory
from app import (RESOURCE_INVENTORY_BUDGET_BYTES, KubernetesApiClient, ObservedStateProducer, ProducerConfig,
                 serialized_size)
from test_app import NOW, hosting_observation
from test_ownership import tenant_map

SECRET = "fixture-only-secret-marker"
TS = "2026-12-25T10:00:00Z"


def meta(name, uid, namespace=None, **extra):
    data = {"name": name, "uid": uid, "creationTimestamp": TS, "resourceVersion": "7",
            "labels": {"app": name, "token": SECRET[:20]}, "annotations": {"secret": SECRET},
            "managedFields": [{"manager": SECRET}],
            "ownerReferences": [{"kind": "ReplicaSet", "name": "web-rs", "uid": "rs-uid", "controller": True}]}
    if namespace:
        data["namespace"] = namespace
    data.update(extra)
    return data


def http_error(code):
    return HTTPError("https://api.invalid/x", code, "denied", {}, io.BytesIO(b""))


class FakeClient:
    def __init__(self, items, errors=None, page_tokens=None):
        self.items, self.errors, self.calls = items, errors or {}, []

    def list_resource_page(self, path, limit, token, *, timeout, max_bytes):
        self.calls.append((path, limit, token))
        if path in self.errors:
            raise self.errors[path]
        items = self.items.get(path, [])
        start = int(token or 0)
        page = items[start:start + limit]
        following = start + limit
        return {"metadata": {"continue": str(following) if following < len(items) else ""}, "items": page}


def pod(name, namespace="demo", containers=1):
    return {
        "metadata": meta(name, f"{name}-uid", namespace),
        "spec": {"nodeName": "node-a", "serviceAccountName": "default",
                 "containers": [{"name": f"c{i}", "image": "registry.example/app:1",
                                 "env": [{"name": "PASSWORD", "value": SECRET}],
                                 "envFrom": [{"secretRef": {"name": "db"}}], "command": [SECRET], "args": [SECRET],
                                 "volumeMounts": [{"name": "creds", "mountPath": "/secret"}],
                                 "livenessProbe": {"exec": {"command": [SECRET]}}} for i in range(containers)],
                 "volumes": [{"name": "creds", "secret": {"secretName": SECRET}}]},
        "status": {"phase": "Running", "podIP": "10.244.0.9", "hostIP": "172.18.0.2", "qosClass": "BestEffort",
                   "message": SECRET, "conditions": [{"type": "Ready", "status": "True", "message": SECRET}],
                   "containerStatuses": [{"name": f"c{i}", "ready": True, "restartCount": 2, "image": "registry.example/app:1",
                                          "state": {"waiting": {"reason": "CrashLoopBackOff", "message": SECRET}}}
                                         for i in range(containers)]},
    }


def full_cluster():
    return {**new_kinds(),
        "/api/v1/nodes": [{"metadata": {**meta("node-a", "node-uid"), "labels": {"node-role.kubernetes.io/control-plane": ""}},
                           "spec": {"taints": [{"key": "a", "effect": "NoSchedule"}], "providerID": SECRET},
                           "status": {"conditions": [{"type": "Ready", "status": "True", "message": SECRET},
                                                     {"type": "DiskPressure", "status": "False"}],
                                      "nodeInfo": {"kubeletVersion": "v1.33.1", "osImage": "Debian GNU/Linux 12", "architecture": "arm64",
                                                   "machineID": SECRET},
                                      "addresses": [{"type": "InternalIP", "address": "172.18.0.2"}],
                                      "capacity": {"cpu": "4", "memory": "8Gi", "pods": "110"},
                                      "allocatable": {"cpu": "4", "memory": "7Gi", "pods": "110"},
                                      "images": [{"names": [SECRET]}]}}],
        "/api/v1/namespaces": [{"metadata": meta("demo", "ns-uid"), "status": {"phase": "Active"}}],
        "/api/v1/pods": [pod("web-1")],
        "/apis/apps/v1/deployments": [{"metadata": meta("web", "d-uid", "demo"),
                                       "spec": {"replicas": 2, "strategy": {"type": "RollingUpdate"}, "template": {"spec": {"containers": [{"env": [{"value": SECRET}]}]}}},
                                       "status": {"readyReplicas": 1, "availableReplicas": 1, "updatedReplicas": 2,
                                                  "conditions": [{"type": "Available", "status": "False", "reason": "MinimumReplicasUnavailable", "message": SECRET}]}}],
        "/apis/apps/v1/replicasets": [{"metadata": meta("web-rs", "rs-uid", "demo"), "spec": {"replicas": 2}, "status": {"readyReplicas": 1}}],
        "/apis/apps/v1/statefulsets": [{"metadata": meta("db", "s-uid", "demo"), "spec": {"replicas": 1, "serviceName": "db"}, "status": {"readyReplicas": 1}}],
        "/apis/apps/v1/daemonsets": [{"metadata": meta("agent", "ds-uid", "demo"), "status": {"desiredNumberScheduled": 1, "numberReady": 1}}],
        "/api/v1/services": [{"metadata": meta("web", "svc-uid", "demo"),
                              "spec": {"type": "LoadBalancer", "clusterIP": "10.96.0.10", "selector": {"app": "web"},
                                       "ports": [{"name": "http", "port": 80, "protocol": "TCP", "targetPort": 8080}],
                                       "externalIPs": ["192.0.2.1"]},
                              "status": {"loadBalancer": {"ingress": [{"hostname": "lb.example.org"}]}}}],
        "/apis/batch/v1/jobs": [{"metadata": meta("once", "j-uid", "demo"), "spec": {"completions": 1},
                                 "status": {"succeeded": 1, "startTime": TS, "completionTime": TS}}],
        "/apis/batch/v1/cronjobs": [{"metadata": meta("tick", "cj-uid", "demo"), "spec": {"schedule": "*/5 * * * *", "suspend": False},
                                     "status": {"lastScheduleTime": TS, "active": [{"name": "tick-1"}]}}],
        "/api/v1/persistentvolumeclaims": [{"metadata": meta("data", "pvc-uid", "demo"),
                                            "spec": {"storageClassName": "standard", "accessModes": ["ReadWriteOnce"], "volumeName": SECRET},
                                            "status": {"phase": "Bound", "capacity": {"storage": "1Gi"}}}],
        "/api/v1/events": [
            {"metadata": meta("e-old-warn", "e1", "demo"), "type": "Warning", "reason": "BackOff", "message": SECRET,
             "count": 3, "lastTimestamp": "2026-12-25T09:00:00Z", "involvedObject": {"kind": "Pod", "name": "web-1", "namespace": "demo", "uid": "x"}},
            {"metadata": meta("e-new-normal", "e2", "demo"), "type": "Normal", "reason": "Pulled", "message": SECRET,
             "count": 1, "lastTimestamp": "2026-12-25T11:00:00Z", "involvedObject": {"kind": "Pod", "name": "web-1", "namespace": "demo"}},
            {"metadata": meta("e-new-warn", "e3", "demo"), "type": "Warning", "reason": "Failed", "message": SECRET,
             "series": {"count": 5, "lastObservedTime": "2026-12-25T10:30:00Z"}, "involvedObject": {"kind": "Pod", "name": "web-1", "namespace": "demo"}},
        ],
    }


NEW_KINDS = ("ingresses", "networkpolicies", "horizontalpodautoscalers", "poddisruptionbudgets", "serviceaccounts",
             "persistentvolumes", "storageclasses")


def ingress(name="web", namespace="demo", **spec):
    return {"metadata": meta(name, f"{name}-ing-uid", namespace),
            "spec": {"ingressClassName": "nginx",
                     "defaultBackend": {"service": {"name": "fallback", "port": {"number": 80}}},
                     "tls": [{"hosts": ["app.example.org"], "secretName": SECRET}],
                     "rules": [{"host": "app.example.org", "http": {"paths": [
                                   {"path": "/", "pathType": "Prefix", "backend": {"service": {"name": "web", "port": {"number": 80}}}},
                                   {"path": "/api", "pathType": "Prefix", "backend": {"service": {"name": "api", "port": {"name": "http"}}}},
                                   {"path": "/bucket", "pathType": "Prefix", "backend": {"resource": {"apiGroup": "x.io", "kind": "Bucket", "name": SECRET}}}]}},
                               {"host": "*.apps.example.org", "http": {"paths": [{"backend": {"service": {"name": "web"}}}]}},
                               {"host": "app.example.org"}, {"host": "Bad_Host!"}, {"host": "*"}],
                     **spec},
            "status": {"loadBalancer": {"ingress": [{"ip": "192.0.2.7", "ports": [{"port": 443, "error": SECRET}]},
                                                    {"hostname": "lb.example.org"}, {"ip": "192.0.2.7"}]}}}


def storage_class(name, annotations=None, **fields):
    metadata = meta(name, f"{name}-sc-uid")
    metadata.pop("ownerReferences")
    metadata["annotations"] = {"secret": SECRET, **(annotations or {})}
    return {"metadata": metadata, "provisioner": "rancher.io/local-path", "reclaimPolicy": "Delete",
            "volumeBindingMode": "WaitForFirstConsumer", "allowVolumeExpansion": True,
            "parameters": {"csi.storage.k8s.io/provisioner-secret-name": SECRET, "nodePath": "/srv/secret"},
            "mountOptions": [f"password={SECRET}"], **fields}


def new_kinds():
    pv_meta = meta("pv-data", "pv-uid")
    pv_meta.pop("ownerReferences")
    return {
        "/apis/networking.k8s.io/v1/ingresses": [ingress()],
        "/apis/networking.k8s.io/v1/networkpolicies": [
            {"metadata": meta("deny-all", "np-uid", "demo"),
             "spec": {"podSelector": {}, "policyTypes": ["Ingress", "Egress", "Ingress", "Other"],
                      "ingress": [{"from": [{"ipBlock": {"cidr": "10.0.0.0/8", "except": ["10.9.9.9/32"]}}],
                                   "ports": [{"port": 5432}]}]}},
            {"metadata": meta("web-only", "np2-uid", "demo"),
             "spec": {"podSelector": {"matchLabels": {"app": "web"},
                                      "matchExpressions": [{"key": "tier", "operator": "In", "values": [SECRET]}]}}}],
        "/apis/autoscaling/v2/horizontalpodautoscalers": [
            {"metadata": meta("web", "hpa-uid", "demo"),
             "spec": {"scaleTargetRef": {"apiVersion": "apps/v1", "kind": "Deployment", "name": "web"},
                      "minReplicas": 2, "maxReplicas": 10,
                      "metrics": [{"type": "External", "external": {"metric": {"name": SECRET}}}]},
             "status": {"currentReplicas": 3, "desiredReplicas": 4, "currentMetrics": [{"type": SECRET}],
                        "conditions": [{"type": "AbleToScale", "status": "True", "reason": "ReadyForNewScale", "message": SECRET},
                                       {"type": "ScalingActive", "status": "Maybe"},
                                       {"type": "AbleToScale", "status": "False"},
                                       {"type": "Custom", "status": "True"}]}},
            {"metadata": meta("broken", "hpa2-uid", "demo"), "spec": {"scaleTargetRef": {"kind": "deployment", "name": "web"}}}],
        "/apis/policy/v1/poddisruptionbudgets": [
            {"metadata": meta("web", "pdb-uid", "demo"),
             "spec": {"minAvailable": 1, "selector": {"matchLabels": {"app": "web"}, "matchExpressions": [{"key": "a"}, {"key": "b"}]},
                      "unhealthyPodEvictionPolicy": "AlwaysAllow"},
             "status": {"currentHealthy": 2, "desiredHealthy": 1, "disruptionsAllowed": 1, "expectedPods": 2,
                        "disruptedPods": {"web-1": TS}, "conditions": [{"message": SECRET}]}},
            {"metadata": meta("api", "pdb2-uid", "demo"), "spec": {"maxUnavailable": "25%", "minAvailable": "-1"}}],
        "/api/v1/serviceaccounts": [
            {"metadata": meta("builder", "sa-uid", "demo"), "automountServiceAccountToken": False,
             "secrets": [{"name": SECRET}], "imagePullSecrets": [{"name": SECRET}]},
            {"metadata": meta("default", "sa2-uid", "demo")}],
        "/api/v1/persistentvolumes": [
            {"metadata": pv_meta,
             "spec": {"capacity": {"storage": "10Gi"}, "accessModes": ["ReadWriteOnce", "Bogus"],
                      "persistentVolumeReclaimPolicy": "Retain", "storageClassName": "standard", "volumeMode": "Filesystem",
                      "claimRef": {"kind": "PersistentVolumeClaim", "namespace": "demo", "name": "data", "uid": SECRET,
                                   "resourceVersion": "9"},
                      "csi": {"driver": "secrets.example", "volumeHandle": SECRET, "volumeAttributes": {"token": SECRET},
                              "nodePublishSecretRef": {"name": SECRET, "namespace": "kube-system"}},
                      "hostPath": {"path": "/var/lib/" + SECRET}, "nfs": {"server": "nfs.internal", "path": "/" + SECRET},
                      "mountOptions": [SECRET], "nodeAffinity": {"required": {"nodeSelectorTerms": [{"matchExpressions": [{"values": [SECRET]}]}]}}},
             "status": {"phase": "Bound", "message": SECRET}}],
        "/apis/storage.k8s.io/v1/storageclasses": [
            storage_class("standard", {"storageclass.kubernetes.io/is-default-class": "true"}),
            storage_class("beta-default", {"storageclass.beta.kubernetes.io/is-default-class": "true"},
                          reclaimPolicy="Recycle", volumeBindingMode="Immediate"),
            storage_class("other", {"example.io/is-default-class": "true", "storageclass.kubernetes.io/is-default-class": "yes"},
                          allowVolumeExpansion="yes"),
            storage_class("invalid", provisioner="bad provisioner!")],
    }


class ResourceInventoryTests(unittest.TestCase):
    def test_all_kinds_with_closed_fields_only(self):
        inventory = resource_inventory.observe(FakeClient(full_cluster()), "cluster-x", TS)
        self.assertEqual(list(inventory["kinds"]), list(resource_inventory.KINDS))
        self.assertEqual(inventory["status"], "observed")
        body = json.dumps(inventory)
        for leaked in (SECRET, "PASSWORD", "annotations", "managedFields", "env", "args", "command", "volumeMounts", "\"volumes", "volumeName", "secretName",
                       "Probe", "message", "podIP", "hostIP", "10.244.0.9", "172.18.0.2", "serviceAccount", "machineID",
                       "imagePullSecrets", "\"secrets", "parameters", "mountOptions", "csi", "nodePublishSecretRef", "hostPath",
                       "nfs", "volumeHandle", "volumeAttributes", "metrics", "Bucket", "10.0.0.0/8", "nodeAffinity", "/srv/secret"):
            self.assertNotIn(leaked, body)
        kinds = inventory["kinds"]
        self.assertTrue(all(kind["status"] == "observed" and not kind["truncated"] for kind in kinds.values()))
        pod_item = kinds["pods"]["items"][0]
        self.assertEqual(set(pod_item), {"name", "namespace", "uid", "createdAt", "labels", "ownerRefs", "phase", "ready",
                                         "nodeName", "qosClass", "restarts", "containers"})
        self.assertEqual(pod_item["containers"], [{"name": "c0", "image": "registry.example/app:1", "ready": True,
                                                   "restarts": 2, "state": "waiting", "reason": "CrashLoopBackOff"}])
        self.assertEqual(pod_item["ownerRefs"], [{"kind": "ReplicaSet", "name": "web-rs", "uid": "rs-uid"}])
        node = kinds["nodes"]["items"][0]
        self.assertNotIn("namespace", node)
        self.assertEqual((node["ready"], node["roles"], node["taintCount"], node["conditions"]),
                         ("True", ["control-plane"], 1, [{"type": "Ready", "status": "True"}, {"type": "DiskPressure", "status": "False"}]))
        self.assertEqual(kinds["services"]["items"][0]["external"], ["lb.example.org", "192.0.2.1"])
        self.assertEqual(kinds["deployments"]["items"][0]["conditions"],
                         [{"type": "Available", "status": "False", "reason": "MinimumReplicasUnavailable"}])
        self.assertEqual(kinds["cronjobs"]["items"][0]["active"], 1)
        self.assertEqual(kinds["persistentvolumeclaims"]["items"][0]["capacity"], "1Gi")

    def test_ingress_projection(self):
        kinds = resource_inventory.observe(FakeClient(full_cluster()), "cluster-x", TS)["kinds"]
        self.assertEqual(kinds["ingresses"], {"status": "observed", "truncated": False, "items": [{
            "name": "web", "namespace": "demo", "uid": "web-ing-uid", "createdAt": TS,
            "labels": {"app": "web"},
            "ownerRefs": [{"kind": "ReplicaSet", "name": "web-rs", "uid": "rs-uid"}],
            "className": "nginx", "hosts": ["app.example.org", "*.apps.example.org"], "services": ["fallback", "web", "api"],
            "tls": True, "external": ["192.0.2.7", "lb.example.org"]}]})
        bare = ingress(ingressClassName="Not A Class")
        bare["spec"].pop("tls")
        item = resource_inventory.ingress(bare, resource_inventory.Bounded())
        self.assertEqual((item["className"], item["tls"]), (None, False))
        self.assertFalse(resource_inventory.ingress(ingress(tls=[]), resource_inventory.Bounded())["tls"])

    def test_ingress_lists_are_bounded(self):
        resource = ingress(rules=[{"host": f"h{i}.example.org", "http": {"paths": [
            {"backend": {"service": {"name": f"svc-{i}-{j}"}}} for j in range(2)]}} for i in range(12)])
        resource["status"]["loadBalancer"]["ingress"] = [{"ip": f"192.0.2.{i}"} for i in range(6)]
        bound = resource_inventory.Bounded()
        item = resource_inventory.ingress(resource, bound)
        self.assertEqual((len(item["hosts"]), len(item["services"]), len(item["external"])), (8, 16, 4))
        self.assertEqual(item["services"][0], "fallback")
        self.assertTrue(bound.truncated)

    def test_network_policy_projection(self):
        items = resource_inventory.observe(FakeClient(full_cluster()), "cluster-x", TS)["kinds"]["networkpolicies"]["items"]
        common = {"labels", "ownerRefs", "createdAt", "uid", "namespace", "name"}
        self.assertEqual([{key: value for key, value in item.items() if key not in common} for item in items], [
            {"podSelector": {}, "selectorExpressions": 0, "policyTypes": ["Ingress", "Egress"], "ingressRules": 1, "egressRules": None},
            {"podSelector": {"app": "web"}, "selectorExpressions": 1, "policyTypes": [], "ingressRules": None, "egressRules": None}])

    def test_autoscaler_projection(self):
        kind = resource_inventory.observe(FakeClient(full_cluster()), "cluster-x", TS)["kinds"]["horizontalpodautoscalers"]
        self.assertEqual(len(kind["items"]), 1, "an autoscaler without a valid target kind is skipped")
        item = kind["items"][0]
        self.assertEqual(set(item), {"name", "namespace", "uid", "createdAt", "labels", "ownerRefs", "target", "minReplicas",
                                     "maxReplicas", "currentReplicas", "desiredReplicas", "conditions"})
        self.assertEqual((item["target"], item["minReplicas"], item["maxReplicas"], item["currentReplicas"], item["desiredReplicas"]),
                         ({"kind": "Deployment", "name": "web"}, 2, 10, 3, 4))
        self.assertEqual(item["conditions"], [{"type": "AbleToScale", "status": "True"}, {"type": "ScalingActive", "status": "Unknown"}])
        empty = {"metadata": meta("idle", "hpa3-uid", "demo"), "spec": {"scaleTargetRef": {"kind": "StatefulSet", "name": "db"}}}
        item = resource_inventory.autoscaler(empty, resource_inventory.Bounded())
        self.assertEqual([item[key] for key in ("minReplicas", "maxReplicas", "currentReplicas", "desiredReplicas", "conditions")],
                         [None, None, None, None, []])

    def test_disruption_budget_projection(self):
        items = {item["name"]: item for item in resource_inventory.observe(
            FakeClient(full_cluster()), "cluster-x", TS)["kinds"]["poddisruptionbudgets"]["items"]}
        self.assertEqual(set(items["web"]), {"name", "namespace", "uid", "createdAt", "labels", "ownerRefs", "selector",
                                             "selectorExpressions", "minAvailable", "maxUnavailable", "currentHealthy",
                                             "desiredHealthy", "disruptionsAllowed", "expectedPods"})
        self.assertEqual([items["web"][key] for key in ("selector", "selectorExpressions", "minAvailable", "maxUnavailable",
                                                        "currentHealthy", "desiredHealthy", "disruptionsAllowed", "expectedPods")],
                         [{"app": "web"}, 2, "1", None, 2, 1, 1, 2])
        self.assertEqual([items["api"][key] for key in ("selector", "selectorExpressions", "minAvailable", "maxUnavailable",
                                                        "currentHealthy", "expectedPods")],
                         [{}, 0, None, "25%", None, None])
        for value, expected in ((0, "0"), (True, None), (-1, None), (1234567890, None), ("100%", "100%"), ("1%%", None), (2.5, None)):
            self.assertEqual(resource_inventory.int_or_percent(value), expected, value)

    def test_service_account_projection(self):
        items = resource_inventory.observe(FakeClient(full_cluster()), "cluster-x", TS)["kinds"]["serviceaccounts"]["items"]
        self.assertEqual([(item["name"], item["automountToken"]) for item in items], [("builder", False), ("default", None)])
        self.assertEqual(set(items[0]), {"name", "namespace", "uid", "createdAt", "labels", "ownerRefs", "automountToken"})

    def test_persistent_volume_projection(self):
        items = resource_inventory.observe(FakeClient(full_cluster()), "cluster-x", TS)["kinds"]["persistentvolumes"]["items"]
        self.assertEqual(items, [{"name": "pv-data", "uid": "pv-uid", "createdAt": TS, "labels": {"app": "pv-data"},
                                  "ownerRefs": [], "phase": "Bound", "capacity": "10Gi", "accessModes": ["ReadWriteOnce"],
                                  "reclaimPolicy": "Retain", "storageClass": "standard", "volumeMode": "Filesystem",
                                  "claim": {"namespace": "demo", "name": "data"}}])
        bare = {"metadata": {"name": "pv-free", "uid": "pv2-uid"}, "spec": {"claimRef": {"name": "data"}, "volumeMode": "Raw"},
                "status": {"phase": "Lost"}}
        item = resource_inventory.volume(bare, resource_inventory.Bounded())
        self.assertEqual([item[key] for key in ("phase", "capacity", "accessModes", "reclaimPolicy", "storageClass", "volumeMode", "claim")],
                         [None, None, [], None, None, None, None])
        self.assertIsNone(resource_inventory.volume({"metadata": meta("pv-ns", "pv3-uid", "demo")}, resource_inventory.Bounded()),
                          "a cluster-scoped kind never carries a namespace")

    def test_storage_class_projection(self):
        items = resource_inventory.observe(FakeClient(full_cluster()), "cluster-x", TS)["kinds"]["storageclasses"]["items"]
        self.assertEqual([item["name"] for item in items], ["beta-default", "other", "standard"],
                         "a StorageClass with an invalid provisioner is skipped")
        by_name = {item["name"]: item for item in items}
        self.assertEqual(by_name["standard"], {"name": "standard", "uid": "standard-sc-uid", "createdAt": TS,
                                               "labels": {"app": "standard"}, "ownerRefs": [],
                                               "provisioner": "rancher.io/local-path", "reclaimPolicy": "Delete",
                                               "volumeBindingMode": "WaitForFirstConsumer", "allowVolumeExpansion": True,
                                               "isDefault": True})
        self.assertEqual([by_name["beta-default"][key] for key in ("isDefault", "reclaimPolicy", "volumeBindingMode")],
                         [True, "Recycle", "Immediate"])
        self.assertEqual((by_name["other"]["isDefault"], by_name["other"]["allowVolumeExpansion"]), (False, None))

    def test_new_kinds_are_bounded_and_truncated(self):
        cluster = {"/api/v1/serviceaccounts": [{"metadata": meta(f"sa-{i:04d}", f"sa-{i}", "demo")} for i in range(520)],
                   "/apis/storage.k8s.io/v1/storageclasses": [storage_class(f"sc-{i:04d}") for i in range(501)]}
        client = FakeClient(cluster)
        kinds = resource_inventory.collect(client)
        for key in ("serviceaccounts", "storageclasses"):
            self.assertEqual((len(kinds[key]["items"]), kinds[key]["truncated"]), (500, True), key)
        self.assertEqual([call for call in client.calls if call[0] == "/api/v1/serviceaccounts"],
                         [("/api/v1/serviceaccounts", 250, None), ("/api/v1/serviceaccounts", 250, "250")])
        labelled = new_kinds()["/apis/networking.k8s.io/v1/networkpolicies"][1]
        labelled["spec"]["podSelector"]["matchLabels"] = {f"k{i:02d}": "v" for i in range(20)}
        bound = resource_inventory.Bounded()
        self.assertEqual(len(resource_inventory.network_policy(labelled, bound)["podSelector"]), 16)
        self.assertTrue(bound.truncated)

    def test_forbidden_new_kind_leaves_the_others_observed(self):
        client = FakeClient(full_cluster(), errors={"/apis/autoscaling/v2/horizontalpodautoscalers": http_error(404),
                                                    "/apis/policy/v1/poddisruptionbudgets": http_error(404),
                                                    "/apis/storage.k8s.io/v1/storageclasses": http_error(403),
                                                    "/api/v1/serviceaccounts": http_error(401)})
        inventory = resource_inventory.observe(client, "cluster-x", TS)
        kinds = inventory["kinds"]
        self.assertEqual(kinds["horizontalpodautoscalers"], {"status": "unavailable", "truncated": False})
        self.assertEqual(kinds["poddisruptionbudgets"], {"status": "unavailable", "truncated": False})
        self.assertEqual(kinds["storageclasses"], {"status": "forbidden", "truncated": False})
        self.assertEqual(kinds["serviceaccounts"], {"status": "forbidden", "truncated": False})
        self.assertEqual(inventory["status"], "observed")
        untouched = set(resource_inventory.KINDS) - {"horizontalpodautoscalers", "poddisruptionbudgets", "storageclasses", "serviceaccounts"}
        self.assertTrue(all(kinds[key]["status"] == "observed" and not kinds[key]["truncated"] for key in untouched))

    def test_request_budget_covers_nineteen_kinds_paged_to_their_bounds(self):
        self.assertEqual(len(resource_inventory.KINDS), 19)
        self.assertEqual(list(resource_inventory.KINDS)[12:], list(NEW_KINDS))
        self.assertEqual({key: resource_inventory.KINDS[key][1:] for key in NEW_KINDS},
                         {key: (250, 500, key not in ("persistentvolumes", "storageclasses")) for key in NEW_KINDS})
        client = FakeClient(full_cluster())
        resource_inventory.collect(client)
        self.assertEqual(len(client.calls), 19, "one request per kind on a small cluster")
        crowded = {path: [{"metadata": meta(f"o-{i:04d}", f"u-{key}-{i}", "demo" if namespaced else None)} for i in range(2000)]
                   for key, (path, _, _, namespaced) in resource_inventory.KINDS.items()}
        client = FakeClient(crowded)
        kinds = resource_inventory.collect(client)
        self.assertEqual(len(client.calls), 43)
        self.assertLessEqual(len(client.calls), resource_inventory.MAX_REQUESTS)
        self.assertTrue(all(kind["status"] == "observed" and kind["truncated"] for kind in kinds.values()))

    def test_events_are_warnings_first_then_newest(self):
        events = resource_inventory.observe(FakeClient(full_cluster()), "cluster-x", TS)["kinds"]["events"]["items"]
        self.assertEqual([item["name"] for item in events], ["e-new-warn", "e-old-warn", "e-new-normal"])
        self.assertEqual(events[0]["count"], 5)
        self.assertEqual(events[0]["object"], {"kind": "Pod", "name": "web-1", "namespace": "demo"})

    def test_bounds_truncate_and_mark(self):
        cluster = {"/api/v1/pods": [pod(f"p-{i:04d}", containers=10) for i in range(520)]}
        cluster["/api/v1/pods"][0]["metadata"]["labels"] = {f"k{i:02d}": "v" for i in range(20)} | {"x" * 64: "long"}
        cluster["/api/v1/events"] = [{"metadata": meta(f"e{i}", f"eu{i}", "demo"), "type": "Normal", "reason": "Pulled",
                                      "lastTimestamp": f"2026-12-25T10:{i % 60:02d}:00Z", "involvedObject": {}}
                                     for i in range(300)]
        kinds = resource_inventory.observe(FakeClient(cluster), "cluster-x", TS)["kinds"]
        pods = kinds["pods"]
        self.assertEqual((len(pods["items"]), pods["truncated"]), (500, True))
        self.assertEqual(len(pods["items"][0]["containers"]), 8)
        self.assertEqual(len(pods["items"][0]["labels"]), 16)
        self.assertNotIn("x" * 64, pods["items"][0]["labels"])
        self.assertEqual((len(kinds["events"]["items"]), kinds["events"]["truncated"]), (200, True))
        self.assertEqual(kinds["namespaces"], {"status": "observed", "truncated": False, "items": []})

    def test_forbidden_and_unavailable_kinds_are_never_empty_lists(self):
        client = FakeClient(full_cluster(), errors={"/api/v1/nodes": http_error(403), "/apis/batch/v1/cronjobs": http_error(404),
                                                    "/api/v1/events": TimeoutError()})
        kinds = resource_inventory.observe(client, "cluster-x", TS)["kinds"]
        self.assertEqual(kinds["nodes"], {"status": "forbidden", "truncated": False})
        self.assertEqual(kinds["cronjobs"], {"status": "unavailable", "truncated": False})
        self.assertEqual(kinds["events"], {"status": "unavailable", "truncated": False})
        everything = FakeClient({}, errors={path: http_error(403) for path, *_ in resource_inventory.KINDS.values()})
        self.assertEqual(resource_inventory.observe(everything, "cluster-x", TS)["status"], "unavailable")

    def test_request_and_time_budgets(self):
        cluster = {"/api/v1/pods": [pod(f"p-{i:04d}") for i in range(500)]}
        client = FakeClient(cluster)
        kinds = resource_inventory.collect(client, max_requests=3)
        self.assertEqual(len(client.calls), 3)
        self.assertEqual((kinds["pods"]["status"], kinds["pods"]["truncated"], len(kinds["pods"]["items"])), ("observed", True, 100))
        self.assertEqual(kinds["deployments"], {"status": "unavailable", "truncated": False})
        ticks = iter([0, 0, 0, 100] + [100] * 50)
        kinds = resource_inventory.collect(FakeClient(cluster), clock=lambda: next(ticks))
        self.assertEqual(kinds["nodes"]["status"], "observed")
        self.assertEqual(kinds["pods"]["status"], "unavailable")

    def test_partial_pages_are_observed_and_truncated(self):
        cluster = {"/api/v1/pods": [pod(f"p-{i:04d}") for i in range(150)]}
        client = FakeClient(cluster)
        original = client.list_resource_page

        def flaky(path, limit, token, **options):
            if path == "/api/v1/pods" and token:
                raise RuntimeError("second page failed")
            return original(path, limit, token, **options)
        client.list_resource_page = flaky
        pods = resource_inventory.collect(client)["pods"]
        self.assertEqual((pods["status"], pods["truncated"], len(pods["items"])), ("observed", True, 100))

    def test_list_request_is_bounded_and_paged(self):
        client = Mock(spec=KubernetesApiClient)
        KubernetesApiClient.list_resource_page(client, "/api/v1/pods", 100, "abc", timeout=1.5, max_bytes=10)
        client._get_json.assert_called_once_with("/api/v1/pods?limit=100&continue=abc", timeout=1.5, max_bytes=10)

    def test_payload_fits_budget(self):
        snapshot = {"data": {"resourceInventory": resource_inventory.observe(
            FakeClient({"/api/v1/pods": [pod(f"p-{i:04d}", containers=8) for i in range(500)]}), "cluster-x", TS)}}
        self.assertGreater(serialized_size(snapshot), 200_000)
        resource_inventory.fit(snapshot, 200_000, serialized_size)
        self.assertLessEqual(serialized_size(snapshot), 200_000)
        self.assertTrue(snapshot["data"]["resourceInventory"]["kinds"]["pods"]["truncated"])
        self.assertGreater(len(snapshot["data"]["resourceInventory"]["kinds"]["pods"]["items"]), 100)

    def test_worst_case_inventory_fits_the_outbound_cap(self):
        big = {"/api/v1/pods": [pod(f"p-{i:04d}-{'x' * 40}", containers=8) for i in range(500)]}
        snapshot = {"data": {"resourceInventory": resource_inventory.observe(FakeClient(big), "cluster-x", TS)}}
        resource_inventory.fit(snapshot, RESOURCE_INVENTORY_BUDGET_BYTES, serialized_size)
        self.assertLessEqual(serialized_size(snapshot), RESOURCE_INVENTORY_BUDGET_BYTES)

    def test_producer_opt_in_cache_and_config(self):
        client = Mock()
        client.read_hosting_cluster.return_value = hosting_observation()
        fake = FakeClient(full_cluster())
        client.list_resource_page.side_effect = fake.list_resource_page
        with tempfile.TemporaryDirectory() as directory:
            config = ProducerConfig(source_mode="hosting-cluster", resource_inventory=True, ownership_file=tenant_map(
                directory, {"management/ok-mgmt": "platform", "hosting/ok-shared": "team-a"}))
            producer = ObservedStateProducer(client, config, now=lambda: NOW)
            self.assertNotIn("resourceInventory", producer.snapshot_v2()["data"])
            client.list_resource_page.assert_not_called()
            first = producer.snapshot_v2(include_resource_inventory=True)["data"]["resourceInventory"]
            calls = len(fake.calls)
            second = producer.snapshot_v2(include_resource_inventory=True)["data"]["resourceInventory"]
            self.assertEqual(first, second)
            self.assertEqual(len(fake.calls), calls, "a second request within the TTL reuses the collection")
            self.assertEqual(first["clusterId"], "cluster-ok-shared")
        self.assertTrue(ProducerConfig.from_environment({"OK_OBSERVER_SOURCE_MODE": "hosting-cluster",
                                                         "OK_OBSERVER_RESOURCE_INVENTORY": "true"}).resource_inventory)
        self.assertFalse(ProducerConfig.from_environment({}).resource_inventory)
        with self.assertRaises(ValueError):
            ProducerConfig.from_environment({"OK_OBSERVER_RESOURCE_INVENTORY": "true"})


if __name__ == "__main__":
    unittest.main()
