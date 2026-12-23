import asyncio
import json
import os
import sys
import tempfile
import unittest
from dataclasses import replace
from pathlib import Path
from unittest.mock import AsyncMock, patch

import httpx
import yaml
from fastapi import FastAPI, HTTPException, Request
from fastapi.testclient import TestClient
from jsonschema import Draft202012Validator, FormatChecker

from app import InvestigateWorkloadInput, app, parse_agent_timeout
from consumer_fixture import SUBJECT, fixture_auth, fixture_token
from holmes_trial import ABSTENTION, FINDINGS, HolmesChat, HolmesWorkloadTrial, install_workload_trial, verifier, worker_json
from wp02_fixture import CASES, CLUSTER, NAMESPACE, observations, recorded_collector

class ExecutionTimeoutConfigTests(unittest.TestCase):
    def test_deadline_config_accepts_3600_and_rejects_invalid_values(self):
        for value, seconds in (("1", 1), ("300", 300), ("3600", 3600)):
            self.assertEqual(parse_agent_timeout(value), seconds)
        for value in ("0", "3601", "inf", "NaN", "300.0", " 300", "+300"):
            with self.subTest(value=value), self.assertRaises(ValueError):
                parse_agent_timeout(value)

    def test_trial_rejects_unbounded_execution(self):
        for value in (0, 3601, float("inf"), float("nan")):
            with self.subTest(value=value), self.assertRaises(ValueError):
                HolmesWorkloadTrial(target_grants=[], release_grants=[], collect=None,
                                    propose=None, verify=None, timeout=value)


URL = "/v1/investigate_workload"
SPEC = Path(__file__).resolve().parents[4] / "contract/openapi.yaml"


def fixture_body(workload="wp01-healthy", window="PT1H", **overrides):
    return {"cluster": CLUSTER, "namespace": NAMESPACE, "workload": workload, "time_range": window, **overrides}


def grant(workload="wp01-healthy", window="PT1H"):
    return SUBJECT, (CLUSTER, NAMESPACE, workload), window


def scope_request(receive):
    return Request({"type": "http", "state": {"invocation_id": "inv-test", "consumer_id": SUBJECT}}, receive)


class ContractTrialTests(unittest.TestCase):
    def setUp(self):
        state = patch.object(app.state, "consumer_auth", fixture_auth(CLUSTER, NAMESPACE))
        state.start()
        self.addCleanup(state.stop)
        self.client = TestClient(app)
        self.addCleanup(self.client.close)
        self.headers = {"Authorization": "Bearer " + fixture_token()}

    def test_trial_requires_opt_in_and_cannot_be_replaced(self):
        trial = HolmesWorkloadTrial(target_grants=[], release_grants=[], collect=AsyncMock(),
                                    propose=AsyncMock(), verify=AsyncMock())
        with patch.object(app.state, "workload_trial", trial, create=True), patch(
            "app._get_workload_pods", new_callable=AsyncMock, return_value=[]
        ) as profile_a:
            response = self.client.post(URL, json=fixture_body(), headers=self.headers)
            self.assertLess(response.status_code, 500)
            profile_a.assert_awaited_once()
            trial.collect.assert_not_awaited()
        evaluation = FastAPI()
        with self.assertRaises(ValueError):
            install_workload_trial(evaluation, trial, evaluation_only=False)
        self.assertFalse(hasattr(evaluation.state, "wp02_evaluation_trial"))
        install_workload_trial(evaluation, trial, evaluation_only=True)
        with self.assertRaises(RuntimeError):
            install_workload_trial(evaluation, trial, evaluation_only=True)

    def test_denials_precede_collection_and_inference(self):
        collect, propose, verify = AsyncMock(), AsyncMock(), AsyncMock()
        trial = HolmesWorkloadTrial(target_grants=[grant()], release_grants=[], collect=collect, propose=propose, verify=verify)
        with patch.object(app.state, "wp02_evaluation_trial", None, create=True):
            install_workload_trial(app, trial, evaluation_only=True)
            self.assertEqual(self.client.post(URL, json=fixture_body()).status_code, 401)
            self.assertEqual(self.client.post(URL, json=fixture_body(namespace="denied"), headers=self.headers).status_code, 403)
            self.assertEqual(self.client.post(URL, json=fixture_body("unrelated"), headers=self.headers).status_code, 403)
            self.assertEqual(self.client.post(URL, json=fixture_body(), headers=self.headers).status_code, 403)
        for call in (collect, propose, verify):
            call.assert_not_awaited()

    def test_collector_cannot_release_another_workload_or_unapproved_fields(self):
        target = grant()[1]
        other = observations((*target[:2], "unrelated"), [("coverage", {"window_covered": True})])
        unexpected = observations(target, [("coverage", {"window_covered": True, "unrelated": True})])
        for capture in (other, unexpected):
            propose, verify = AsyncMock(), AsyncMock()
            trial = HolmesWorkloadTrial(target_grants=[grant()], release_grants=[grant()],
                                        collect=AsyncMock(return_value=capture), propose=propose, verify=verify)
            with patch.object(app.state, "wp02_evaluation_trial", None, create=True):
                install_workload_trial(app, trial, evaluation_only=True)
                result = self.client.post(URL, json=fixture_body(), headers=self.headers)
            self.assertEqual(result.status_code, 503)
            propose.assert_not_awaited()
            verify.assert_not_awaited()

    @unittest.skipUnless(os.getenv("WP02_CORE"), "WP02 requires the qualified private Core")
    def test_digest_mismatch_blocks_data_release(self):
        capture = observations(grant()[1], [("coverage", {"window_covered": True})])
        damaged = replace(capture, observations=(replace(capture.observations[0], digest="sha256:" + "0" * 64),))
        propose = AsyncMock()
        trial = HolmesWorkloadTrial(target_grants=[grant()], release_grants=[grant()],
                                    collect=AsyncMock(return_value=damaged), propose=propose,
                                    verify=verifier(os.getenv("WP02_NODE", "node"), os.environ["WP02_CORE"]))
        with patch.object(app.state, "wp02_evaluation_trial", None, create=True):
            install_workload_trial(app, trial, evaluation_only=True)
            result = self.client.post(URL, json=fixture_body(), headers=self.headers)
        self.assertEqual(result.status_code, 503)
        propose.assert_not_awaited()

    @unittest.skipUnless(os.getenv("WP02_CAPTURE") and os.getenv("WP02_CORE"), "WP02 requires the trusted capture and qualified private Core")
    def test_all_recorded_scenarios_through_real_facade_and_core(self):
        collect = recorded_collector(Path(os.environ["WP02_CAPTURE"]))
        verify = verifier(os.getenv("WP02_NODE", "node"), os.environ["WP02_CORE"])
        grants = [grant(workload, window) for workload, window, _ in CASES]
        responses = yaml.safe_load(SPEC.read_text())
        schema = responses["paths"][URL]["post"]["responses"]["200"]["content"]["application/json"]["schema"]
        valid = Draft202012Validator({**responses, **schema}, format_checker=FormatChecker())
        for workload, window, decision in CASES:
            with self.subTest(workload=workload, window=window):
                propose = AsyncMock(return_value=decision)
                trial = HolmesWorkloadTrial(target_grants=grants, release_grants=grants, collect=collect,
                                            propose=propose, verify=verify)
                with patch.object(app.state, "wp02_evaluation_trial", None, create=True):
                    install_workload_trial(app, trial, evaluation_only=True)
                    result = self.client.post(URL, json=fixture_body(workload, window), headers=self.headers)
                self.assertEqual(result.status_code, 200, result.text)
                body = result.json()
                valid.validate(body)
                self.assertEqual(body["invocation_id"], result.headers["X-Invocation-Id"])
                self.assertEqual(body["summary"], FINDINGS.get(decision, ABSTENTION))
                self.assertEqual(body["workload"], workload)
                self.assertEqual(bool(body["probable_causes"]), decision not in ("healthy", "abstain"))
                for cause in body["probable_causes"]:
                    self.assertTrue(cause["evidence_refs"])
                    self.assertEqual(cause["counter_evidence_status"], "none_found")
                released = json.dumps(propose.await_args.args[0])
                for forbidden in ("wp01-", "containerd:", "127.0.0.1", "credential", "subject", "namespace", "<", "uri"):
                    self.assertNotIn(forbidden, released)

    @unittest.skipUnless(os.getenv("WP02_CORE"), "WP02 requires the qualified private Core")
    def test_counter_evidence_and_unverified_hypotheses(self):
        # A controlled conflicting readiness observation is distinct from the Pod evidence.
        async def collect(target, *_):
            return observations(target, [
                ("coverage", {"window_covered": True}),
                ("deployment-status", {"desired_replicas": 1, "ready_replicas": 1}),
                ("pod-status", {"waiting_reason": "CrashLoopBackOff", "exit_code": 42, "restart_count": 2}),
            ])
        verify = verifier(os.getenv("WP02_NODE", "node"), os.environ["WP02_CORE"])
        for decision in ("crash_loop", "image_pull"):
            trial = HolmesWorkloadTrial(target_grants=[grant()], release_grants=[grant()], collect=collect,
                                        propose=AsyncMock(return_value=decision), verify=verify)
            with patch.object(app.state, "wp02_evaluation_trial", None, create=True):
                install_workload_trial(app, trial, evaluation_only=True)
                result = self.client.post(URL, json=fixture_body(), headers=self.headers)
            self.assertEqual(result.status_code, 200, result.text)
            if decision == "crash_loop":
                cause, = result.json()["probable_causes"]
                self.assertEqual(cause["counter_evidence_status"], "found")
                self.assertEqual(cause["contradicting_evidence_refs"], ["wp02-deployment-status"])
                self.assertNotIn("wp02-deployment-status", cause["evidence_refs"])
            else:
                self.assertEqual(result.json()["summary"], ABSTENTION)
                self.assertEqual(result.json()["probable_causes"], [])


class CancellationTests(unittest.IsolatedAsyncioTestCase):
    def trial(self, propose, timeout=1, **options):
        async def collect(target, *_):
            return observations(target, [("coverage", {"window_covered": False})])
        return HolmesWorkloadTrial(target_grants=[grant()], release_grants=[grant()], collect=collect,
                                   propose=propose, verify=AsyncMock(return_value=None), timeout=timeout, **options)

    async def test_disconnect_reaps_owned_worker_and_releases_capacity(self):
        import os

        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "pid"
            code = "import os,sys,time; from pathlib import Path; Path(sys.argv[1]).write_text(str(os.getpid())); time.sleep(20)"
            proposed = lambda data: worker_json((sys.executable, "-c", code, str(path)), data)
            trial = self.trial(proposed, timeout=3)
            abort = asyncio.Event()

            async def receive():
                await abort.wait()
                return {"type": "http.disconnect"}

            task = asyncio.create_task(trial.investigate(scope_request(receive), InvestigateWorkloadInput(**fixture_body()), None))
            for _ in range(100):
                if path.exists() and path.read_text():
                    break
                await asyncio.sleep(.01)
            pid = int(path.read_text())
            abort.set()
            with self.assertRaises(HTTPException) as denial:
                await asyncio.wait_for(task, 2)
            self.assertEqual(denial.exception.status_code, 503)
            with self.assertRaises(ProcessLookupError):
                os.kill(pid, 0)
            self.assertFalse(trial.active)

    async def test_timeout_discards_a_late_result(self):
        cancelled = asyncio.Event()

        async def late(_):
            try:
                await asyncio.sleep(10)
            except asyncio.CancelledError:
                cancelled.set()
                return "healthy"

        trial = self.trial(late, timeout=.03)
        never_disconnected = asyncio.Event()
        with self.assertRaises(HTTPException):
            await trial.investigate(scope_request(never_disconnected.wait), InvestigateWorkloadInput(**fixture_body()), None)
        self.assertTrue(cancelled.is_set())
        self.assertFalse(trial.active)
        trial.verify.assert_awaited_once()

    async def test_hanging_holmes_stop_quarantines_even_if_the_hook_later_returns(self):
        requested = asyncio.Event()
        abort = asyncio.Event()
        release_stop = asyncio.Event()
        stop_cancelled = asyncio.Event()
        stop_finished = asyncio.Event()
        network = AsyncMock()

        async def handler(request):
            await network(request)
            requested.set()
            await asyncio.Event().wait()

        async def receive():
            await abort.wait()
            return {"type": "http.disconnect"}

        async def stop():
            try:
                await release_stop.wait()
            except asyncio.CancelledError:
                stop_cancelled.set()
                await release_stop.wait()
            stop_finished.set()
            return True

        chat = HolmesChat(origin="http://127.0.0.1:10240", model="recorded",
                          bearer="test-only", stop_runtime=stop, stop_timeout=.05)
        trial = self.trial(chat, timeout=3, cleanup_timeout=1)
        client = httpx.AsyncClient(transport=httpx.MockTransport(handler))
        body = InvestigateWorkloadInput(**fixture_body())
        with patch("holmes_trial.httpx.AsyncClient", return_value=client) as client_factory:
            investigation = asyncio.create_task(trial.investigate(scope_request(receive), body, None))
            try:
                await asyncio.wait_for(requested.wait(), 1)
                abort.set()
                done, _ = await asyncio.wait((investigation,), timeout=.8)
                self.assertIn(investigation, done, "facade waited for a non-terminating stop hook")
                with self.assertRaises(HTTPException) as interrupted:
                    investigation.result()
                self.assertEqual(interrupted.exception.status_code, 503)
                self.assertTrue(stop_cancelled.is_set())
                self.assertFalse(stop_finished.is_set())
                self.assertFalse(trial.active)
                self.assertEqual(chat.state, "quarantined")
                with self.assertRaises(HTTPException) as rejected:
                    await trial.investigate(scope_request(receive), body, None)
                self.assertEqual(rejected.exception.status_code, 503)
                client_factory.assert_called_once()
                network.assert_awaited_once()
            finally:
                abort.set()
                release_stop.set()
                await asyncio.wait((investigation,), timeout=2)
            await asyncio.wait_for(stop_finished.wait(), 1)
            self.assertEqual(chat.state, "quarantined")

    async def test_provider_cleanup_that_ignores_cancellation_closes_admission(self):
        release = asyncio.Event()
        returned = asyncio.Event()

        async def stalled(_):
            try:
                await asyncio.Event().wait()
            except asyncio.CancelledError:
                await release.wait()
            returned.set()
            return "healthy"

        propose = AsyncMock(side_effect=stalled)
        trial = self.trial(propose, timeout=.05, cleanup_timeout=.05)
        receive = asyncio.Event().wait
        body = InvestigateWorkloadInput(**fixture_body())
        investigation = asyncio.create_task(trial.investigate(scope_request(receive), body, None))
        try:
            done, _ = await asyncio.wait((investigation,), timeout=1)
            self.assertIn(investigation, done)
            with self.assertRaises(HTTPException):
                investigation.result()
            self.assertFalse(returned.is_set())
            self.assertTrue(trial.quarantined)
            with self.assertRaises(HTTPException):
                await trial.investigate(scope_request(receive), body, None)
            propose.assert_awaited_once()
        finally:
            release.set()
            await asyncio.wait((investigation,), timeout=2)
        await asyncio.wait_for(returned.wait(), 1)
        trial.verify.assert_awaited_once()
