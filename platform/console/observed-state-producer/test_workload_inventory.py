import json
import tempfile
import unittest
from unittest.mock import Mock

from app import KubernetesApiClient, ObservedStateProducer, ProducerConfig, deployment_readiness, parse_observation_timestamp, ready_condition
from test_app import NOW, hosting_observation
from test_ownership import tenant_map
from workload_inventory import event_reader, namespace_inventory, read_namespace, scoped_events

NAMESPACE = "demo-apps"


def resource(name, uid, namespace=NAMESPACE, owner=None, status=None):
    return {
        "metadata": {
            "name": name, "uid": uid, "namespace": namespace, "resourceVersion": "91",
            "ownerReferences": [owner] if owner else [],
            "annotations": {"access": "fixture-only-secret-marker"},
        },
        "spec": {"replicas": 1, "env": [{"value": "fixture-only-secret-marker"}]},
        "status": status or {},
    }


def controller(kind, name, uid):
    return {"controller": True, "apiVersion": "apps/v1", "kind": kind, "name": name, "uid": uid}


def event(name, uid, namespace=NAMESPACE):
    return {
        "metadata": {"name": "app.123", "uid": name, "namespace": NAMESPACE},
        "involvedObject": {"kind": "Pod", "namespace": namespace, "name": "app-pod", "uid": uid},
        "type": "Warning", "reason": "BackOff", "message": "fixture-only-secret-marker",
        "lastTimestamp": "2026-01-03T02:01:00+01:00", "count": 2,
    }


class InventoryTests(unittest.TestCase):
    def test_uid_join_states_and_event_scope(self):
        app = resource("app", "deployment-uid")
        rs = resource("app-rs", "rs-uid", owner=controller("Deployment", "app", "deployment-uid"))
        app_pod = resource("app-pod", "pod-uid", owner=controller("ReplicaSet", "app-rs", "rs-uid"), status={
            "phase": "Running",
            "conditions": [{"type": "Ready", "status": "False"}],
            "containerStatuses": [
                {"name": "api", "ready": False, "restartCount": 3,
                 "state": {"waiting": {"reason": "CrashLoopBackOff", "message": "fixture-only-secret-marker"}}},
                {"name": "worker", "state": {"running": {}, "waiting": {}}, "restartCount": -1},
            ],
        })
        replaced = resource("unrelated", "new-uid", owner=controller("ReplicaSet", "app-rs", "obsolete-rs-uid"))
        wrong_name = resource("wrong-name", "wrong-uid", owner=controller("ReplicaSet", "impostor", "rs-uid"))
        foreign = resource("foreign", "foreign-uid", namespace="different", owner=controller("ReplicaSet", "app-rs", "rs-uid"))
        events = [event("own", "pod-uid"), event("old", "old-uid"), event("foreign", "pod-uid", "different")]
        collection = ([rs], [app_pod, replaced, wrong_name, foreign], [app])
        result = namespace_inventory(collection, NAMESPACE, deployment_readiness, ready_condition, lambda *target:
                                     scoped_events(events, *target, parse_observation_timestamp))
        pods = result[0]["pods"]
        self.assertEqual(result[0]["replicaSets"], [
            {"name": "app-rs", "uid": "rs-uid", "resourceVersion": "91", "readiness": "Unknown"},
        ])
        self.assertEqual([pod["name"] for pod in pods], ["app-pod"])
        self.assertEqual(pods[0]["replicaSetUid"], "rs-uid")
        self.assertEqual(pods[0]["readiness"], "Pending")
        self.assertEqual(pods[0]["containers"], [
            {"name": "api", "state": "waiting", "ready": False, "restartCount": 3, "reason": "CrashLoopBackOff"},
            {"name": "worker", "state": "unknown", "ready": None, "restartCount": None, "reason": None},
        ])
        self.assertEqual(pods[0]["events"], [{
            "uid": "own", "type": "Warning", "reason": "BackOff", "count": 2, "observedAt": "2026-01-03T01:01:00Z",
        }])
        self.assertNotIn("fixture-only-secret-marker", json.dumps(result))

    def test_refuses_incomplete_collections(self):
        client = Mock()
        client.read_workload_deployment.return_value = resource("app", "deployment-uid")
        client.get_inventory_collection.return_value = {"items": [], "metadata": {"continue": "page2"}}
        with self.assertRaisesRegex(ValueError, "incomplete"):
            read_namespace(client, NAMESPACE, ["app"])
        client.get_inventory_collection.assert_called_once_with("/apis/apps/v1/namespaces/demo-apps/replicasets", 24)

    def test_retains_dns_subdomain_resource_names(self):
        workload = resource("sample.app", "deployment-uid")
        rs = resource("sample.app-rs", "rs", owner=controller("Deployment", "sample.app", "deployment-uid"))
        pod = resource("sample.app-rs-pod", "pod", owner=controller("ReplicaSet", "sample.app-rs", "rs"))
        projected = namespace_inventory(([rs], [pod], [workload]), NAMESPACE, deployment_readiness,
                                        ready_condition, lambda *_: [])
        self.assertEqual(projected[0]["pods"][0]["name"], "sample.app-rs-pod")

    def test_scoped_events_are_bounded_and_report_unavailable_without_hiding_workloads(self):
        client = Mock()
        client.get_inventory_events.side_effect = [
            {"items": [], "metadata": {"continue": "page2"}},
            {"items": [event("good", "pod-uid"), event("wrong", "different-uid")], "metadata": {}},
        ]
        clock = Mock(side_effect=[0, 0.1, 0.2, 1.0])
        read = event_reader(client, parse_observation_timestamp, clock=clock)
        self.assertIsNone(read(NAMESPACE, "Deployment", {"name": "app", "uid": "deployment-uid"}))
        observed = read(NAMESPACE, "Pod", {"name": "app-pod", "uid": "pod-uid"})
        self.assertEqual([item["uid"] for item in observed], ["good"])
        self.assertIsNone(read(NAMESPACE, "Pod", {"name": "app-pod", "uid": "pod-uid"}))
        self.assertEqual([call.args[:3] for call in client.get_inventory_events.call_args_list],
                         [(NAMESPACE, "deployment-uid", 20), (NAMESPACE, "pod-uid", 20)])

    def test_event_query_selects_an_exact_uid_on_the_namespaced_api(self):
        client = Mock(spec=KubernetesApiClient)
        KubernetesApiClient.get_inventory_events(client, NAMESPACE, "pod-uid", 20, 0.5)
        client._get_json.assert_called_once_with(
            "/api/v1/namespaces/demo-apps/events?limit=20&fieldSelector=involvedObject.uid%3Dpod-uid", timeout=0.5,
        )

    def test_inventory_is_opt_in_and_collection_failure_preserves_base_observation(self):
        client = Mock()
        client.read_hosting_cluster.return_value = hosting_observation()
        client.read_workload_deployment.return_value = resource("app", "deployment-uid")
        client.get_inventory_collection.return_value = {"items": [], "metadata": {}}
        with tempfile.TemporaryDirectory() as directory:
            config = ProducerConfig(source_mode="hosting-cluster", inventory_namespaces={NAMESPACE: ("app",)},
                                    ownership_file=tenant_map(directory, {
                                        "management/ok-mgmt": "platform", "hosting/ok-shared": "team-a",
                                    }))
            producer = ObservedStateProducer(client, config, now=lambda: NOW)
            legacy = producer.snapshot_v2()["data"]
            self.assertNotIn("workloadInventory", legacy)
            client.get_inventory_collection.assert_not_called()
            body = producer.snapshot_v2(include_inventory=True)["data"]
            self.assertEqual(body["workloadInventory"]["deployments"][0]["uid"], "deployment-uid")
            client.get_inventory_collection.side_effect = TimeoutError()
            body = producer.snapshot_v2(include_inventory=True)["data"]
            self.assertEqual(body.pop("workloadInventory"), {
                "schema": "openkubes.workload-inventory/v1", "clusterId": "cluster-ok-shared", "status": "unavailable",
            })
            self.assertEqual(body, legacy)

    def test_scope_is_explicit_and_hosting_only(self):
        env = {"OK_OBSERVER_WORKLOAD_INVENTORY": '{"demo-apps":["app"]}'}
        with self.assertRaises(ValueError):
            ProducerConfig.from_environment(env)
        env["OK_OBSERVER_SOURCE_MODE"] = "hosting-cluster"
        self.assertEqual(ProducerConfig.from_environment(env).inventory_namespaces, {"demo-apps": ("app",)})
        env["OK_OBSERVER_WORKLOAD_INVENTORY"] = '{"../kube-system":["x"]}'
        with self.assertRaises(ValueError):
            ProducerConfig.from_environment(env)
