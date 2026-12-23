from datetime import datetime, timedelta, timezone
import ssl
from unittest import IsolatedAsyncioTestCase
from unittest.mock import patch

import httpx

from producer_signals import PATH, PROFILE, ProducerSignals, ProducerSource, RegisteredResource


TARGET = ("lab-a", "synthetic", "same-name")


class ProducerSignalsTest(IsolatedAsyncioTestCase):
    def setUp(self):
        self.now = datetime.now(timezone.utc)
        self.source = ProducerSource("https://producer.example.test", ssl.create_default_context(), "cluster-uid-a")
        self.deployment = {
            "namespace": TARGET[1], "name": TARGET[2], "uid": "object-a",
            "desiredReplicas": 1, "readyReplicas": 0,
            "pods": [{"containers": [{"state": "waiting", "reason": "ImagePullBackOff", "restartCount": 0}],
                      "events": []}],
        }
        self.inventory = {
            "clusterId": "cluster-lab-a", "schema": "openkubes.workload-inventory/v1",
            "status": "observed", "observedAt": self.now.isoformat(), "deployments": [self.deployment],
        }
        self.identity = {"kubeSystemUid": self.source.cluster_uid}

    async def capture(self, kind="Deployment"):
        service = ProducerSignals({TARGET[0]: self.source}, {TARGET: RegisteredResource(kind, "object-a")})
        def respond(request):
            self.assertEqual((request.method, request.url.path), ("GET", PATH))
            self.assertEqual(request.headers["X-OpenKubes-Cluster-Identity"], "v1")
            return httpx.Response(200, headers={"Content-Type": PROFILE},
                                  json={"data": {"clusterIdentity": self.identity, "workloadInventory": self.inventory}})
        real_client = httpx.AsyncClient
        with patch("producer_signals.httpx.AsyncClient",
                   side_effect=lambda **opts: real_client(transport=httpx.MockTransport(respond), **opts)):
            result = await service(TARGET, "PT1H", timedelta(hours=1))
        return {observation.signal: observation.facts for observation in result.observations}

    async def test_pins_both_cluster_identifiers_and_workload_uid(self):
        self.assertEqual((await self.capture())["coverage"], {"window_covered": True})
        for item, field, wrong in (
            (self.identity, "kubeSystemUid", "cluster-uid-b"),
            (self.inventory, "clusterId", "cluster-lab-b"),
            (self.deployment, "uid", "object-b"),
        ):
            old, item[field] = item[field], wrong
            try:
                with self.subTest(field=field), self.assertRaises(ValueError):
                    await self.capture()
            finally:
                item[field] = old

    async def test_stale_snapshot_and_unobserved_service_are_coverage_only(self):
        self.inventory["observedAt"] = (self.now - timedelta(seconds=16)).isoformat()
        self.assertEqual(await self.capture(), {"coverage": {"window_covered": False}})
        self.inventory["observedAt"] = self.now.isoformat()
        self.inventory["services"] = [{
            "namespace": TARGET[1], "name": TARGET[2], "uid": "object-a", "status": "unobserved",
            "observedAt": self.now.isoformat(), "readyEndpoints": 0,
        }]
        self.assertEqual(await self.capture("Service"), {"coverage": {"window_covered": False}})
        self.inventory["services"][0]["status"] = "observed"
        self.assertEqual((await self.capture("Service"))["service-endpoints"], {"endpoints": 0})

    async def test_registry_refusal_event_must_be_inside_window(self):
        event = {"registryConnectionRefused": True, "observedAt": (self.now - timedelta(hours=2)).isoformat()}
        self.deployment["pods"][0]["events"] = [event]
        self.assertNotIn("event-observation", await self.capture())
        event["observedAt"] = (self.now - timedelta(seconds=2)).isoformat()
        self.assertEqual((await self.capture())["event-observation"], {"registry_connection_refused": True})
