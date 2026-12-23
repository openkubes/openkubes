from datetime import datetime, timedelta, timezone
import json
from pathlib import Path
import tempfile
import unittest

import httpx
from fastapi import HTTPException

from wp04b_live import (
    CALLER, CLUSTER, Collector, ENDPOINT, MODEL, ModelRelease, NAMESPACE,
    controller, facts_digest,
)


class ReleaseTest(unittest.TestCase):
    def test_release_is_distinct_from_target_and_has_one_process_and_budget(self):
        now = datetime.now(timezone.utc)
        case = ("wp01-healthy", "PT1H")
        target = (CALLER, (CLUSTER, NAMESPACE, case[0]), case[1])
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "release.json"
            release = ModelRelease(path, "epoch-1", now=lambda: now)
            with self.assertRaises(HTTPException):
                release.check(target, "inv-1")
            grant = {
                "approved": True, "epoch": "epoch-1", "model": MODEL, "endpoint": ENDPOINT,
                "approval_reference": "synthetic approval", "not_before": (now - timedelta(seconds=1)).isoformat(),
                "expires_at": (now + timedelta(minutes=10)).isoformat(), "max_admissions": 1,
                "targets": [{"workload": case[0], "time_range": case[1]}],
            }
            path.write_text(json.dumps(grant))
            with self.assertRaises(HTTPException):
                release.check((CALLER, (CLUSTER, NAMESPACE, "wp01-crash"), "PT1H"), "inv-1")
            release.check(target, "inv-1", spend=True)
            release.check(target, "inv-1")
            with self.assertRaises(HTTPException):
                release.check(target, "inv-2", spend=True)
            with self.assertRaises(HTTPException):
                ModelRelease(path, "epoch-after-restart").check(target, "inv-2")
            grant["approved"] = False
            path.write_text(json.dumps(grant))
            with self.assertRaises(HTTPException):
                release.check(target, "inv-1")


class BoundReadTest(unittest.IsolatedAsyncioTestCase):
    async def test_history_has_only_coverage_and_never_opens_transport(self):
        collector = object.__new__(Collector)
        target = (CLUSTER, NAMESPACE, "wp01-healthy")
        capture = await collector(target, "P730D", timedelta(days=730))
        self.assertEqual(len(capture.observations), 1)
        fact = capture.observations[0]
        self.assertEqual(fact.facts, {"window_covered": False})
        self.assertEqual(fact.digest, facts_digest(fact.facts))
        with self.assertRaises(ValueError):
            await collector((CLUSTER, "another-namespace", "wp01-healthy"), "PT1H", timedelta(hours=1))

    async def test_exact_named_get_and_resource_uid_rejection(self):
        collector = object.__new__(Collector)
        collector.origin = "https://192.0.2.1:443"
        record = {"name": "wp01-healthy", "uid": "synthetic-uid"}

        def respond(request):
            self.assertEqual(request.method, "GET")
            self.assertEqual(request.url.path, f"/apis/apps/v1/namespaces/{NAMESPACE}/deployments/wp01-healthy")
            self.assertEqual(request.url.query, b"")
            return httpx.Response(200, json={
                "kind": "Deployment", "metadata": {"name": "wp01-healthy", "uid": "wrong-uid", "namespace": NAMESPACE},
            })

        async with httpx.AsyncClient(transport=httpx.MockTransport(respond)) as session:
            with self.assertRaises(ValueError):
                await collector.read(session, "/apis/apps/v1", "deployments", record, "Deployment")
        with self.assertRaises(ValueError):
            controller({"metadata": {"ownerReferences": [
                {"kind": "Deployment", "name": record["name"], "uid": "wrong-uid", "controller": True}
            ]}}, "Deployment", record)


if __name__ == "__main__":
    unittest.main()
