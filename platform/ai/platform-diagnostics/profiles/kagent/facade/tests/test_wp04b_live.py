from datetime import datetime, timedelta, timezone
import json
import os
from pathlib import Path
import ssl
import tempfile
import unittest
from unittest.mock import patch
from uuid import uuid4

import httpx
from fastapi import HTTPException
from fastapi.testclient import TestClient
from jwt.algorithms import RSAAlgorithm

from consumer_auth import ConsumerAuth
from consumer_fixture import ISSUER, fixture_token, signing_key
from holmes_trial import release_packet, verifier
import wp04b_live as live
from wp04b_live import (
    CALLER, CLUSTER, Collector, ENDPOINT, MODEL, ModelRelease, NAMESPACE,
    controller, facts_digest,
)

CA = Path(ssl.get_default_verify_paths().cafile)


def registry():
    resources = {
        "healthy": ("deployment", "replicaset", "pod"),
        "crash": ("deployment", "replicaset", "pod"),
        "image": ("deployment", "replicaset", "pod", "event"),
        "no-endpoints": ("service", "slice"),
    }
    return {
        "wp01-" + case: {
            kind: {"name": "wp01-" + case + ("" if kind in {"deployment", "service"} else "-" + kind),
                   "uid": str(uuid4())}
            for kind in kinds
        } for case, kinds in resources.items()
    }


class FactoryTest(unittest.TestCase):
    def test_application_starts_with_mounted_profile_and_defaults_to_no_model_access(self):
        key = RSAAlgorithm.to_jwk(signing_key().public_key(), as_dict=True)
        key.update(kid="offline", alg="RS256", use="sig")
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "collector-registry.json").write_text(json.dumps(registry()))
            (root / "bearer").write_text("synthetic-offline-bearer")
            (root / "ca.crt").write_bytes(CA.read_bytes())
            profile = {"issuer": ISSUER, "audience": live.AUDIENCE, "cluster": CLUSTER,
                       "max_token_lifetime_seconds": 60, "jwks": {"keys": [key]},
                       "grants": {CALLER: [{"operation": "investigate_workload", "namespace": NAMESPACE}]}}
            auth_path = root / "consumer.json"
            env = {"OKAI_WP04B_MODE": "shared-dev-synthetic", "OKAI_WP04B_CONSOLE_ISSUER": ISSUER,
                   "KUBERNETES_SERVICE_HOST": "192.0.2.1"}
            with patch.dict("os.environ", env), patch.multiple(live, ROOT=root, IDENTITY=root, HOLMES_CA=root / "ca.crt",
                    HOLMES_BEARER=root / "bearer", EPOCH_FILE=root / "epoch", RELEASE=root / "missing-grant"), \
                    patch.object(live.app.state, "consumer_auth", None, create=True), \
                    patch.object(live.app.state, "wp02_evaluation_trial", None, create=True):
                for override in ({"issuer": "https://wrong.example"}, {"audience": "wrong"}, {"cluster": "wrong"},
                                 {"max_token_lifetime_seconds": 61}, {"grants": {CALLER: [{"operation": "get_platform_health"}]}}):
                    auth_path.write_text(json.dumps({**profile, **override}))
                    live.app.state.consumer_auth = ConsumerAuth.from_file(str(auth_path))
                    with self.assertRaisesRegex(RuntimeError, "technical caller profile"):
                        live.create_app()
                auth_path.write_text(json.dumps(profile))
                live.app.state.consumer_auth = ConsumerAuth.from_file(str(auth_path))
                auth = live.app.state.consumer_auth
                with patch.object(auth, "investigation_targets", {CALLER: {(CLUSTER, NAMESPACE, "wp01-healthy")}}):
                    with self.assertRaisesRegex(RuntimeError, "technical caller profile"):
                        live.create_app()
                with patch.dict("os.environ", {"OKAI_WP04B_MODE": "off"}):
                    with self.assertRaisesRegex(RuntimeError, "explicit Dev"):
                        live.create_app()
                application = live.create_app()
                with TestClient(application) as client:
                    endpoint = "/v1/investigate_workload"
                    body = {"cluster": CLUSTER, "namespace": NAMESPACE, "workload": "wp01-healthy", "time_range": "PT1H"}
                    now = int(datetime.now(timezone.utc).timestamp())
                    token = fixture_token(subject=CALLER, aud=live.AUDIENCE, iat=now, exp=now + 45)
                    self.assertEqual(client.post(endpoint, json=body).status_code, 401)
                    response = client.post(endpoint, json=body, headers={"Authorization": "Bearer " + token})
                    self.assertEqual(response.status_code, 403)
                    self.assertEqual(response.json()["code"], "model_release_closed")
                    self.assertEqual(response.json()["invocation_id"], response.headers["X-Invocation-Id"])
                self.assertRegex((root / "epoch").read_text().strip(), r"^[a-f0-9]{48}$")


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
    async def test_real_kubernetes_shapes_pass_collection_and_verified_projection(self):
        cases = {
            "wp01-healthy": ("Running", 0, "healthy"),
            "wp01-crash": ("CrashLoopBackOff", 4, "crash_loop"),
            "wp01-image": ("ImagePullBackOff", 0, "image_pull"),
            "wp01-no-endpoints": (None, 0, "selector_mismatch"),
        }
        entries = registry()
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "ca.crt").write_bytes(CA.read_bytes())
            (root / "token").write_text("synthetic-offline-token")
            collector = Collector(entries, identity=root, origin="https://192.0.2.1:443")
            for workload, (reason, restarts, outcome) in cases.items():
                with self.subTest(workload=workload):
                    entry = entries[workload]
                    objects = {}

                    def add(plural, kind, ref, owner=None, **data):
                        meta = {**entry[ref], "namespace": NAMESPACE, "labels": {"openkubes.io/evaluation": "wp04b"}}
                        if owner:
                            meta["ownerReferences"] = [{**entry[owner[0]], "kind": owner[1], "controller": True}]
                        objects[(plural, meta["name"])] = {"kind": kind, "metadata": meta, **data}
                        return meta

                    if reason is None:
                        add("services", "Service", "service", spec={"selector": {"app": "wp01-healthy-typo"}})
                        meta = add("endpointslices", "EndpointSlice", "slice", ("service", "Service"), endpoints=None)
                        meta["labels"]["kubernetes.io/service-name"] = workload
                    else:
                        ready = int(reason == "Running")
                        add("deployments", "Deployment", "deployment", spec={
                            "replicas": 1, "selector": {"matchLabels": {"app": workload, "openkubes.io/evaluation": "wp04b"}},
                        }, status={"readyReplicas": ready})
                        add("replicasets", "ReplicaSet", "replicaset", ("deployment", "Deployment"))
                        add("pods", "Pod", "pod", ("replicaset", "ReplicaSet"), status={"containerStatuses": [{
                            "name": workload, "restartCount": restarts,
                            "state": {"running": {}} if ready else {"waiting": {"reason": reason}},
                            "lastState": {"terminated": {"exitCode": 42}} if restarts else {},
                        }]})
                        if "event" in entry:
                            add("events", "Event", "event",
                                involvedObject={**entry["pod"], "kind": "Pod", "namespace": NAMESPACE},
                                type="Warning", reason="Failed", message="127.0.0.1:1/fixture: connect: connection refused")
                    requested = []

                    def respond(request):
                        self.assertEqual(request.method, "GET")
                        self.assertEqual(request.url.query, b"")
                        self.assertIn(f"/namespaces/{NAMESPACE}/", request.url.path)
                        key = tuple(request.url.path.split("/")[-2:])
                        requested.append(key)
                        return httpx.Response(200, json=objects[key])

                    real_client = httpx.AsyncClient
                    target = (CLUSTER, NAMESPACE, workload)
                    with patch("wp04b_live.httpx.AsyncClient",
                               side_effect=lambda **opts: real_client(transport=httpx.MockTransport(respond), **opts)):
                        captured = await collector(target, "PT1H", timedelta(hours=1))
                        self.assertCountEqual(requested, objects)
                        if reason is None:
                            self.assertEqual(captured.observations[-1].facts, {"endpoints": 0})
                            slice_obj = objects[("endpointslices", entry["slice"]["name"])]
                            slice_obj["endpoints"] = []
                            self.assertEqual((await collector(target, "PT1H", timedelta(hours=1))).observations[-1].facts,
                                             {"endpoints": 0})
                            slice_obj["endpoints"] = {}
                            with self.assertRaisesRegex(ValueError, "invalid endpoint"):
                                await collector(target, "PT1H", timedelta(hours=1))
                    packet = release_packet(target, captured)
                    self.assertNotIn(workload, json.dumps(packet))
                    if core := os.getenv("WP02_CORE"):
                        verify = verifier(os.getenv("WP02_NODE", "node"), core, source=live.LIVE_REF_SOURCE)
                        finding, _, _ = await verify(target, captured, outcome)
                        self.assertEqual(finding, outcome)

    async def test_history_has_only_coverage_and_never_opens_transport(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "ca.crt").write_bytes(CA.read_bytes())
            collector = Collector(registry(), identity=root, origin="https://192.0.2.1:443")
            with patch("wp04b_live.httpx.AsyncClient", side_effect=AssertionError("unexpected Kubernetes read")):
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


class ScopedWP04bGuards(unittest.IsolatedAsyncioTestCase):
    async def test_custom_collector_requires_and_reads_the_pinned_kube_system_uid_first(self):
        workload = "wp01-healthy"
        entries = {workload: registry()[workload]}
        options = {"scenarios": {workload: ("Deployment", "PT1H")}, "origin": "https://192.0.2.1:443"}
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "ca.crt").write_bytes(CA.read_bytes())
            (root / "token").write_text("synthetic-offline-token")
            with self.assertRaisesRegex(ValueError, "pinned cluster UID"):
                Collector(entries, identity=root, **options)
            collector = Collector(entries, identity=root, kube_system_uid=str(uuid4()), **options)
            requested = []
            def respond(request):
                requested.append(request.url.path)
                return httpx.Response(200, json={
                    "kind": "Namespace", "metadata": {"name": "kube-system", "uid": "another-uid"},
                })
            real_client = httpx.AsyncClient
            with patch("wp04b_live.httpx.AsyncClient",
                       side_effect=lambda **opts: real_client(transport=httpx.MockTransport(respond), **opts)):
                with self.assertRaisesRegex(ValueError, "accepted binding"):
                    await collector((CLUSTER, NAMESPACE, workload), "PT1H", timedelta(hours=1))
            self.assertEqual(requested, ["/api/v1/namespaces/kube-system"])

    async def test_release_requires_its_explicit_caller_even_when_both_can_investigate(self):
        now = datetime.now(timezone.utc)
        workload = "wp01-healthy"
        target = (CLUSTER, NAMESPACE, workload)
        technical = (CALLER, target, "PT1H")
        human = ("synthetic-human", target, "PT1H")
        with tempfile.TemporaryDirectory() as tmp:
            grant = Path(tmp) / "release.json"
            grant.write_text(json.dumps({
                "approved": True, "epoch": "epoch-1", "model": MODEL, "endpoint": ENDPOINT,
                "approval_reference": "synthetic approval", "not_before": (now - timedelta(seconds=1)).isoformat(),
                "expires_at": (now + timedelta(minutes=10)).isoformat(), "max_admissions": 1,
                "targets": [{"caller": human[0], "cluster": CLUSTER, "namespace": NAMESPACE,
                             "workload": workload, "time_range": "PT1H"}],
            }))
            release = ModelRelease(grant, "epoch-1", now=lambda: now, target_grants={technical, human})
            with self.assertRaises(HTTPException):
                release.check(technical, "technical")
            release.check(human, "human")
