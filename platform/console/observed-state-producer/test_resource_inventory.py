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
    return {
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


class ResourceInventoryTests(unittest.TestCase):
    def test_all_kinds_with_closed_fields_only(self):
        inventory = resource_inventory.observe(FakeClient(full_cluster()), "cluster-x", TS)
        self.assertEqual(list(inventory["kinds"]), list(resource_inventory.KINDS))
        self.assertEqual(inventory["status"], "observed")
        body = json.dumps(inventory)
        for leaked in (SECRET, "PASSWORD", "annotations", "managedFields", "env", "args", "command", "volumeMounts", "\"volumes", "volumeName", "secretName",
                       "Probe", "message", "podIP", "hostIP", "10.244.0.9", "172.18.0.2", "serviceAccount", "machineID"):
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
