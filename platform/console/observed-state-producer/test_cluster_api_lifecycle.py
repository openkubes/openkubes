import copy
import unittest
from datetime import datetime, timezone
from unittest.mock import Mock, patch

from app import CLUSTER_API_VERSION, KubernetesApiClient, ObservedStateProducer, ProducerConfig, cluster_api_observation

UID = "12cfc127-de7a-4a40-a3a6-d4a96aaea7bd"
TARGET = ("managed", "edge", UID)
AT = "2026-01-01T00:00:00Z"


def cluster():
    return {
        "apiVersion": CLUSTER_API_VERSION, "kind": "Cluster",
        "metadata": {"namespace": "managed", "name": "edge", "uid": UID, "generation": 2, "resourceVersion": "23"},
        "status": {"conditions": [
            {"type": "Available", "status": "True", "observedGeneration": 2, "message": "must not be projected"},
        ]},
    }


class ClusterApiLifecycleTest(unittest.TestCase):
    def test_exact_get_and_bounded_projection(self):
        client = object.__new__(KubernetesApiClient)
        client._get_json = Mock(return_value=cluster())
        result = client.read_cluster_api("managed", "edge", 0.4)
        client._get_json.assert_called_once_with("/apis/cluster.x-k8s.io/v1beta2/namespaces/managed/clusters/edge", timeout=0.4)
        self.assertEqual(cluster_api_observation(result, *TARGET, AT), {
            "namespace": "managed", "name": "edge", "uid": UID,
            "generation": 2, "resourceVersion": "23", "observedAt": AT, "available": "True",
        })

    def test_wrong_identity_and_stale_or_ambiguous_generation(self):
        wrong = cluster()
        wrong["metadata"]["uid"] = "72669031-71b9-4303-aafd-552303720a21"
        with self.assertRaises(ValueError):
            cluster_api_observation(wrong, *TARGET, AT)
        for changes in ({"observedGeneration": 1}, {"status": "Unknown"}, {"observedGeneration": None}):
            candidate = cluster()
            candidate["status"]["conditions"][0].update(changes)
            self.assertEqual(cluster_api_observation(candidate, *TARGET, AT)["available"], "Unknown")
        candidate = cluster()
        candidate["status"]["conditions"].append(copy.deepcopy(candidate["status"]["conditions"][0]))
        self.assertEqual(cluster_api_observation(candidate, *TARGET, AT)["available"], "Unknown")
        candidate = cluster()
        candidate["metadata"]["deletionTimestamp"] = AT
        self.assertEqual(cluster_api_observation(candidate, *TARGET, AT)["available"], "Unknown")
        candidate = cluster()
        candidate["status"]["conditions"][0]["status"] = "False"
        self.assertEqual(cluster_api_observation(candidate, *TARGET, AT)["available"], "False")

    def test_opt_in_and_query_failure_leave_health_intact(self):
        cfg = ProducerConfig(source_mode="hosting-cluster", cluster_api_targets=(TARGET,))
        client = Mock()
        client.read_cluster_uid.return_value = UID
        client.read_cluster_api.side_effect = TimeoutError
        producer = ObservedStateProducer(client, cfg, now=lambda: datetime(2026, 1, 1, tzinfo=timezone.utc))
        with patch.object(producer, "snapshot", return_value={}), patch(
            "app.ownership_projection", side_effect=lambda *_: {"data": {"clusters": [{"readiness": "Ready"}]}},
        ):
            self.assertNotIn("clusterApiLifecycle", producer.snapshot_v2()["data"])
            client.read_cluster_api.assert_not_called()
            self.assertEqual(producer.snapshot_v2(include_cluster_identity=True)["data"], {
                "clusters": [{"readiness": "Ready"}], "clusterApiLifecycle": [],
                "clusterIdentity": {"schema": "openkubes.cluster-identity/v1", "kubeSystemUid": UID},
            })
