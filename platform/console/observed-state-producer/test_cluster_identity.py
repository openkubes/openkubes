from dataclasses import replace
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest import TestCase
from unittest.mock import Mock
import json

from app import KubernetesApiClient, ObservedStateProducer, ProducerConfig
from test_app import NOW, hosting_observation
from test_ownership import tenant_map


class EnrolledClusterIdentityTests(TestCase):
    uid = "55b782e6-c043-44a7-a957-4ba9403cbc90"

    def test_chart_environment_enables_identity_and_the_product_neutral_profile(self):
        config = ProducerConfig.from_environment({
            "OK_OBSERVER_SOURCE_MODE": "hosting-cluster",
            "OK_OBSERVER_CLUSTER_IDENTITY_ENABLED": "true",
            "OK_OBSERVER_HOSTING_PROFILE": "Kubernetes observation",
        })
        self.assertTrue(config.cluster_identity_enabled)
        self.assertEqual(config.hosting_profile, "Kubernetes observation")
        self.assertFalse(ProducerConfig.from_environment({}).cluster_identity_enabled)
        self.assertEqual(ProducerConfig.from_environment({}).hosting_profile, "Console hosting cluster")

    def test_uid_is_read_from_exact_namespace(self):
        client = Mock(spec=KubernetesApiClient)
        client._get_json.return_value = {"metadata": {"name": "kube-system", "uid": self.uid, "annotations": {"private": "ignored"}}}
        self.assertEqual(KubernetesApiClient.read_cluster_uid(client), self.uid)
        client._get_json.assert_called_once_with("/api/v1/namespaces/kube-system")
        for metadata in ({"name": "different", "uid": self.uid}, {"name": "kube-system", "uid": "arbitrary"}):
            client._get_json.return_value = {"metadata": metadata}
            with self.assertRaises(ValueError):
                KubernetesApiClient.read_cluster_uid(client)

    def test_identity_is_opt_in_and_open_contract_matches(self):
        client = Mock(spec=KubernetesApiClient)
        client.read_hosting_cluster.return_value = hosting_observation()
        client.read_cluster_uid.return_value = self.uid
        with TemporaryDirectory() as directory:
            config = ProducerConfig(source_mode="hosting-cluster", cluster_identity_enabled=True,
                                    ownership_file=tenant_map(directory, {"management/ok-mgmt": "team", "hosting/ok-shared": "team"}))
            old = ObservedStateProducer(client, replace(config, cluster_identity_enabled=False), now=lambda: NOW).snapshot_v2()
            producer = ObservedStateProducer(client, config, now=lambda: NOW)
            self.assertEqual(producer.snapshot_v2(), old)
            client.read_cluster_uid.assert_not_called()
            body = producer.snapshot_v2(include_cluster_identity=True)
            identity = body["data"].pop("clusterIdentity")
            schema_path = Path(__file__).resolve().parents[3] / "contracts/cluster-connection/v0alpha1/observation-identity.schema.json"
            schema = json.loads(schema_path.read_text(encoding="utf-8"))
            self.assertEqual(set(identity), set(schema["required"]))
            self.assertEqual(identity["schema"], schema["properties"]["schema"]["const"])
            self.assertRegex(identity["kubeSystemUid"], schema["properties"]["kubeSystemUid"]["pattern"])
            self.assertEqual(body, old)
            client.read_cluster_uid.side_effect = TimeoutError
            with self.assertRaises(TimeoutError):
                producer.snapshot_v2(include_cluster_identity=True)
