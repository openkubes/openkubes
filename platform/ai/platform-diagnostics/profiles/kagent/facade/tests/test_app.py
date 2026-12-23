import json
import os
import time
import unittest
from datetime import datetime, timezone
from pathlib import Path
from unittest.mock import AsyncMock, patch

import yaml
from fastapi.testclient import TestClient
from jsonschema import Draft202012Validator, FormatChecker

from consumer_fixture import ISSUER, SUBJECT, fixture_auth, fixture_token
from app import (
    AgentError,
    Confidence,
    CounterEvidence,
    EvidenceRef,
    EvidenceStatus,
    RankedHypothesis,
    _event_matches_workload,
    _extract_json,
    _grounded_hypotheses,
    _investigation_validation_errors,
    app,
)


ACTUAL_URI = (
    "k8s://ok-ai/namespaces/ok14-evidence/pods/"
    "uc1-crashloop-6d9c8b7f5c-x2abc/logs?container=app"
)
ACTUAL_ID = "ev-canonical-pod-log"
FACADE_DIR = Path(__file__).resolve().parents[1]
SPEC_PATH = FACADE_DIR.parents[2] / "contract" / "openapi.yaml"
SPEC = yaml.safe_load(SPEC_PATH.read_text())


def hypothesis(confidence: Confidence, ref: str = ACTUAL_ID) -> RankedHypothesis:
    return RankedHypothesis(
        hypothesis="Startup failed because the required DB_DSN key is missing.",
        confidence=confidence,
        evidence_refs=[ref],
        counter_evidence_status=CounterEvidence.none_found,
    )


class InvestigationValidationTests(unittest.TestCase):
    def setUp(self) -> None:
        self.canonical = [
            EvidenceRef(
                id=ACTUAL_ID,
                type="pod_logs",
                source="k8s_get_pod_logs",
                status=EvidenceStatus.available,
                uri=ACTUAL_URI,
            )
        ]

    def test_accepts_ranked_causes_with_canonical_references(self) -> None:
        errors = _investigation_validation_errors(
            ["Container exits during startup."],
            self.canonical,
            [
                hypothesis(Confidence.high),
                hypothesis(Confidence.medium),
            ],
            self.canonical,
        )
        self.assertEqual([], errors)

    def test_rejects_fabricated_evidence_and_unranked_causes(self) -> None:
        fabricated_uri = (
            "k8s://ok-ai/namespaces/ok14-evidence/pods/"
            "uc1-crashloop-abcde/logs?container=app"
        )
        errors = _investigation_validation_errors(
            ["Container exits during startup."],
            self.canonical,
            [
                hypothesis(Confidence.medium),
                hypothesis(Confidence.high),
            ],
            [
                EvidenceRef(
                    type="pod_logs",
                    source="agent",
                    status=EvidenceStatus.available,
                    uri=fabricated_uri,
                )
            ],
        )
        self.assertIn(
            "agent returned evidence outside the collected catalog",
            errors,
        )
        self.assertIn(
            "probable causes are not ranked by descending confidence",
            errors,
        )

    def test_rejects_hypothesis_reference_outside_catalog(self) -> None:
        errors = _investigation_validation_errors(
            ["Container exits during startup."],
            self.canonical,
            [
                hypothesis(
                    Confidence.high,
                    "ev-fabricated",
                )
            ],
        )
        self.assertTrue(any(
            error.startswith("hypothesis 1 references unknown evidence:")
            for error in errors
        ))

    def test_drops_ungrounded_secondary_cause_and_keeps_valid_top_cause(self) -> None:
        grounded = _grounded_hypotheses(
            self.canonical,
            [
                hypothesis(Confidence.high, ACTUAL_URI),
                RankedHypothesis(
                    hypothesis="Unsupported secondary guess.",
                    confidence=Confidence.low,
                    evidence_refs=[],
                    counter_evidence_status=CounterEvidence.none_found,
                ),
            ],
        )
        self.assertEqual(1, len(grounded))
        self.assertIn("DB_DSN", grounded[0].hypothesis)
        self.assertEqual([ACTUAL_ID], grounded[0].evidence_refs)

    def test_accepts_reference_to_unavailable_evidence_by_stable_id(self) -> None:
        unavailable = EvidenceRef(
            id="ev-host-journal-unavailable",
            type="host_journal",
            source="kagent",
            status=EvidenceStatus.unavailable,
            reason="collector is not available on Talos",
        )
        grounded = _grounded_hypotheses(
            self.canonical + [unavailable],
            [
                RankedHypothesis(
                    hypothesis="Host-level evidence could not be checked.",
                    confidence=Confidence.low,
                    evidence_refs=[unavailable.id],
                    counter_evidence_status=CounterEvidence.none_found,
                )
            ],
        )
        self.assertEqual([unavailable.id], grounded[0].evidence_refs)


class AgentJsonTests(unittest.TestCase):
    def test_extracts_nested_json_from_markdown_fence(self) -> None:
        text = (
            "```json\n"
            '{"summary":"grounded","evidence":[{"type":"logs","uri":"k8s://pod"}]}'
            "\n```"
        )
        self.assertEqual(
            "k8s://pod",
            _extract_json(text)["evidence"][0]["uri"],
        )


class WorkloadIdentityTests(unittest.TestCase):
    def test_matches_only_actual_workload_event_identity(self) -> None:
        pod_names = {"uc1-crashloop-6d9c8b7f5c-x2abc"}
        self.assertTrue(_event_matches_workload(
            {"involvedObject": {"name": "uc1-crashloop-6d9c8b7f5c-x2abc"}},
            "uc1-crashloop",
            pod_names,
        ))
        self.assertFalse(_event_matches_workload(
            {"involvedObject": {"name": "unrelated-workload-abcde"}},
            "uc1-crashloop",
            pod_names,
        ))


def assert_contract_response(
    testcase: unittest.TestCase,
    path: str,
    payload: dict,
) -> None:
    response_schema = SPEC["paths"][path]["post"]["responses"]["200"][
        "content"
    ]["application/json"]["schema"]
    schema = {
        "$schema": "https://json-schema.org/draft/2020-12/schema",
        "components": SPEC["components"],
        **response_schema,
    }
    errors = list(
        Draft202012Validator(
            schema, format_checker=FormatChecker()
        ).iter_errors(payload)
    )
    testcase.assertEqual([], [error.message for error in errors])


class HttpContractTests(unittest.TestCase):
    def setUp(self) -> None:
        auth = patch.object(
            app.state, "consumer_auth",
            fixture_auth("ok-ai", "payments", {
                "other-offline-caller": [
                    {"operation": "investigate_workload", "namespace": "operations"}
                ],
            }),
        )
        auth.start()
        self.addCleanup(auth.stop)
        self.client = TestClient(app)
        self.addCleanup(self.client.close)
        self.headers = {
            "Authorization": f"Bearer {fixture_token()}",
            "X-Request-Id": "profile-a-test-request",
        }

    def assert_correlated(self, response) -> dict:
        payload = response.json()
        self.assertTrue(response.headers["X-Invocation-Id"])
        self.assertEqual(
            response.headers["X-Invocation-Id"], payload["invocation_id"]
        )
        return payload

    def test_all_operations_reject_missing_identity_before_tool_use(self) -> None:
        workload = {"cluster": "ok-ai", "namespace": "payments", "workload": "checkout-api"}
        operations = {
            "get_platform_health": {"clusters": ["ok-ai"]},
            "investigate_workload": workload,
            "collect_diagnostic_evidence": workload,
        }
        with (
            patch("app.invoke_agent", AsyncMock()) as agent,
            patch("app._call_read_tool", AsyncMock()) as tool,
        ):
            for operation, payload in operations.items():
                with self.subTest(operation=operation):
                    response = self.client.post(f"/v1/{operation}", json=payload)
                    self.assertEqual(401, response.status_code)
                    self.assertEqual("Bearer", response.headers["WWW-Authenticate"])
                    self.assertEqual("unauthorized", self.assert_correlated(response)["code"])
            agent.assert_not_called()
            tool.assert_not_called()

    def test_invalid_claims_are_rejected_before_tool_use(self) -> None:
        now = int(time.time())
        cases = {
            "issuer": {"iss": "https://other.example.test/diagnostics"},
            "audience": {"aud": "other-resource"},
            "expired": {"iat": now - 60, "exp": now - 1},
            "lifetime": {"iat": now, "exp": now + 3600},
        }
        with patch("app.invoke_agent", AsyncMock()) as agent:
            for name, claims in cases.items():
                with self.subTest(claim=name):
                    response = self.client.post(
                        "/v1/get_platform_health", json={"clusters": ["ok-ai"]},
                        headers={"Authorization": f"Bearer {fixture_token(**claims)}"},
                    )
                    self.assertEqual(401, response.status_code)
                    self.assertEqual('Bearer error="invalid_token"', response.headers["WWW-Authenticate"])
                    self.assertEqual("unauthorized", self.assert_correlated(response)["code"])
            agent.assert_not_called()

    def test_out_of_scope_requests_are_denied_before_tool_use(self) -> None:
        workload = {"cluster": "ok-ai", "namespace": "payments", "workload": "checkout-api"}
        cases = (
            ("investigate_workload", workload, "unregistered-offline-caller"),
            ("get_platform_health", {"clusters": ["ok-ai", "other"]}, SUBJECT),
            ("investigate_workload", {**workload, "cluster": "other"}, SUBJECT),
            ("investigate_workload", {**workload, "namespace": "operations"}, SUBJECT),
            ("collect_diagnostic_evidence", {**workload, "namespace": "operations"}, "other-offline-caller"),
        )
        with (
            patch("app.invoke_agent", AsyncMock()) as agent,
            patch("app._call_read_tool", AsyncMock()) as tool,
        ):
            for operation, payload, subject in cases:
                with self.subTest(operation=operation, payload=payload, subject=subject):
                    response = self.client.post(
                        f"/v1/{operation}", json=payload,
                        headers={"Authorization": f"Bearer {fixture_token(subject)}"},
                    )
                    self.assertEqual(403, response.status_code)
                    self.assertEqual('Bearer error="insufficient_scope"', response.headers["WWW-Authenticate"])
                    self.assertEqual("forbidden", self.assert_correlated(response)["code"])
            agent.assert_not_called()
            tool.assert_not_called()

    def test_live_profile_is_required_before_any_tool_use(self) -> None:
        with (
            patch.object(app.state, "consumer_auth", None),
            patch("app.invoke_agent", AsyncMock()) as agent,
            patch("app._call_read_tool", AsyncMock()) as tool,
        ):
            response = self.client.post("/v1/get_platform_health", headers=self.headers, json={})
            self.assertEqual(503, self.client.get("/readyz").status_code)
            self.assertEqual(200, self.client.get("/healthz").status_code)
            self.assertEqual(503, response.status_code)
            self.assertEqual("provider_unavailable", self.assert_correlated(response)["code"])
            agent.assert_not_called()
            tool.assert_not_called()

    def test_caller_isolation_and_audit_attribution(self) -> None:
        cases = (
            (SUBJECT, "payments", 200, "allowed"),
            ("other-offline-caller", "operations", 200, "allowed"),
            ("other-offline-caller", "payments", 403, "forbidden"),
        )
        with (
            patch("app._get_workload_pods", AsyncMock(return_value=[])) as tool,
            self.assertLogs("platform-diagnostics.invocation", level="INFO") as audit,
        ):
            for index, (subject, namespace, status, decision) in enumerate(cases):
                with self.subTest(subject=subject, namespace=namespace):
                    token = fixture_token(subject)
                    request_id = f"caller-audit-{index}"
                    response = self.client.post(
                        "/v1/investigate_workload",
                        json={"cluster": "ok-ai", "namespace": namespace, "workload": "checkout-api"},
                        headers={"Authorization": f"Bearer {token}", "X-Request-Id": request_id},
                    )
                    self.assertEqual(status, response.status_code, response.text)
                    self.assert_correlated(response)
                    message = audit.records[-1].getMessage()
                    event = json.loads(message.removeprefix("diagnostics invocation "))
                    self.assertEqual(subject, event["consumer_id"])
                    self.assertEqual(ISSUER, event["issuer"])
                    self.assertEqual(request_id, event["request_id"])
                    self.assertEqual(response.headers["X-Invocation-Id"], event["invocation_id"])
                    self.assertEqual("investigate_workload", event["operation"])
                    self.assertEqual(decision, event["decision"])
                    self.assertNotIn(token, message)
            self.assertEqual(
                ["payments", "operations"],
                [call.args[0].namespace for call in tool.await_args_list],
            )

    def test_health_maps_ambiguous_provider_state_to_unknown(self) -> None:
        agent_reply = json.dumps(
            {
                "clusters": [
                    {
                        "cluster": "ok-ai",
                        "status": "ambiguous",
                        "summary": "provider signal was inconclusive",
                        "signals": [],
                    }
                ]
            }
        )
        with patch("app.invoke_agent", AsyncMock(return_value=agent_reply)):
            response = self.client.post(
                "/v1/get_platform_health",
                headers=self.headers,
                json={"clusters": ["ok-ai"]},
            )
        self.assertEqual(200, response.status_code, response.text)
        payload = self.assert_correlated(response)
        self.assertEqual("unknown", payload["clusters"][0]["status"])
        assert_contract_response(self, "/v1/get_platform_health", payload)

    def test_inventory_investigation_is_self_describing_and_conformant(self) -> None:
        observed_at = datetime(2026, 8, 11, 12, tzinfo=timezone.utc)
        with (
            patch("app._now", return_value=observed_at),
            patch("app._get_workload_pods", AsyncMock(return_value=[])),
        ):
            response = self.client.post(
                "/v1/investigate_workload",
                headers=self.headers,
                json={
                    "cluster": "ok-ai",
                    "namespace": "payments",
                    "workload": "checkout-api",
                    "time_range": "PT1H",
                },
            )
        self.assertEqual(200, response.status_code, response.text)
        payload = self.assert_correlated(response)
        self.assertEqual("payments", payload["namespace"])
        self.assertTrue(payload["evidence"][0]["id"])
        self.assertEqual(
            {"start": "2026-08-11T12:00:00Z", "end": "2026-08-11T12:00:00Z"},
            payload["effective_time_range"],
        )
        assert_contract_response(self, "/v1/investigate_workload", payload)

    def test_investigation_provider_failure_is_a_correlated_503(self) -> None:
        with patch(
            "app._get_workload_pods",
            AsyncMock(side_effect=AgentError("private provider detail")),
        ):
            response = self.client.post(
                "/v1/investigate_workload",
                headers=self.headers,
                json={
                    "cluster": "ok-ai",
                    "namespace": "payments",
                    "workload": "checkout-api",
                },
            )
        self.assertEqual(503, response.status_code)
        payload = response.json()
        self.assertEqual("provider_unavailable", payload["code"])
        self.assertNotIn("private provider detail", payload["message"])
        self.assertEqual(
            response.headers["X-Invocation-Id"], payload["invocation_id"]
        )
        error_schema = {
            "$schema": "https://json-schema.org/draft/2020-12/schema",
            "components": SPEC["components"],
            "$ref": "#/components/schemas/Error",
        }
        errors = list(Draft202012Validator(error_schema).iter_errors(payload))
        self.assertEqual([], [error.message for error in errors])

    def test_evidence_bundle_is_self_describing_and_conformant(self) -> None:
        with (
            patch("app._get_workload_pods", AsyncMock(return_value=[])),
            patch("app._call_read_tool", AsyncMock(return_value={"items": []})),
        ):
            response = self.client.post(
                "/v1/collect_diagnostic_evidence",
                headers=self.headers,
                json={
                    "cluster": "ok-ai",
                    "namespace": "payments",
                    "workload": "checkout-api",
                    "time_range": "PT1H",
                    "evidence_types": ["events", "host_journal"],
                },
            )
        self.assertEqual(200, response.status_code, response.text)
        payload = self.assert_correlated(response)
        ids = [item["id"] for item in payload["evidence"]]
        self.assertEqual(len(ids), len(set(ids)))
        unavailable = next(
            item for item in payload["evidence"] if item["type"] == "host_journal"
        )
        self.assertEqual("unavailable", unavailable["status"])
        self.assertNotIn("uri", unavailable)
        assert_contract_response(
            self, "/v1/collect_diagnostic_evidence", payload
        )

    def test_exported_provider_failures_have_safe_reasons(self) -> None:
        internal_detail = "fixture-only provider diagnostic"
        request = {"cluster": "ok-ai", "namespace": "payments", "workload": "checkout-api"}
        with (
            patch("app.invoke_agent", AsyncMock(side_effect=AgentError(internal_detail))),
            patch("app._get_workload_pods", AsyncMock(side_effect=AgentError(internal_detail))),
        ):
            health = self.client.post("/v1/get_platform_health", headers=self.headers, json={})
            bundle = self.client.post(
                "/v1/collect_diagnostic_evidence", headers=self.headers, json=request
            )

        self.assertEqual(200, health.status_code)
        self.assertEqual(200, bundle.status_code)
        self.assertNotIn(internal_detail, health.text)
        self.assertNotIn(internal_detail, bundle.text)
        self.assertEqual("unknown", self.assert_correlated(health)["clusters"][0]["status"])
        evidence = self.assert_correlated(bundle)["evidence"]
        self.assertTrue(evidence)
        self.assertTrue(all(item["status"] == "unavailable" and item["reason"] for item in evidence))

    def test_unexpected_error_is_generic_and_correlated(self) -> None:
        internal_detail = "fixture-only internal detail"
        with (
            patch("app._get_workload_pods", AsyncMock(side_effect=RuntimeError(internal_detail))),
            self.assertLogs("platform-diagnostics.invocation", level="ERROR") as audit,
        ):
            response = self.client.post(
                "/v1/investigate_workload",
                headers=self.headers,
                json={"cluster": "ok-ai", "namespace": "payments", "workload": "checkout-api"},
            )

        self.assertEqual(500, response.status_code)
        payload = self.assert_correlated(response)
        self.assertEqual("internal_error", payload["code"])
        self.assertEqual("diagnostics provider failed", payload["message"])
        self.assertIn(payload["invocation_id"], audit.output[-1])
        self.assertNotIn(internal_detail, audit.output[-1])
        Draft202012Validator({
            "components": SPEC["components"],
            "$ref": "#/components/schemas/Error",
        }).validate(payload)

    def test_windowed_results_exclude_untimed_logs_and_use_retained_events(self) -> None:
        observed_at = datetime(2026, 8, 11, 12, tzinfo=timezone.utc)
        request = {
            "cluster": "ok-ai", "namespace": "payments", "workload": "checkout-api",
            "time_range": "PT30M",
        }
        pod = {
            "metadata": {"name": "checkout-api-1"},
            "spec": {"containers": [{"name": "api"}]},
            "status": {
                "phase": "Running",
                "containerStatuses": [{"name": "api", "ready": False, "restartCount": 1}],
            },
        }

        def event(reason, **timestamps):
            return {
                "regarding": {"name": "checkout-api-1", "kind": "Pod"},
                "reason": reason,
                "message": "fixture raw event message",
                **timestamps,
            }

        events = [
            event("ProbeFailed", eventTime="2026-08-11T11:55:00Z"),
            event("Old", lastTimestamp="2026-08-11T11:20:00Z"),
            event("Repeated", eventTime="2026-08-11T11:20:00Z",
                  series={"lastObservedTime": "2026-08-11T11:48:00Z"}),
            event("Future", eventTime="2026-08-11T12:00:01Z"),
            event("Untimed"),
        ]

        async def read_tool(name, arguments):
            if name == "k8s_get_events":
                return {"items": events}
            self.assertIn(name, {"k8s_describe_resource", "k8s_get_pod_logs"})
            return "fixture raw tool output"

        unsafe_summary = "password=offline-only-fixture"

        async def diagnose(prompt):
            _, _, observation_text = prompt.partition("FACADE-COLLECTED OBSERVATIONS (authoritative):\n")
            observations, _ = json.JSONDecoder().raw_decode(observation_text)
            self.assertEqual(["Repeated", "ProbeFailed"], [item["reason"] for item in observations["events"]])
            self.assertNotIn("fixture raw", prompt)
            for entry in observations["evidence_catalog"]:
                self.assertNotEqual("pod_logs", entry["type"])
            return json.dumps({
                "summary": unsafe_summary,
                "symptoms": ["Readiness probe failed"],
                "probable_causes": [{
                    "hypothesis": "The readiness probe failed",
                    "confidence": "medium",
                    "evidence_refs": [observations["allowed_evidence_ids"][0]],
                    "counter_evidence_status": "none_found",
                }],
                "recommended_next_steps": [unsafe_summary, "Review workload readiness"],
                "references": ["data:text/plain,fixture", "ADR-021"],
            })

        with (
            patch("app._now", return_value=observed_at),
            patch("app._get_workload_pods", AsyncMock(return_value=[pod])),
            patch("app._call_read_tool", AsyncMock(side_effect=read_tool)) as tool,
            patch("app.invoke_agent", AsyncMock(side_effect=diagnose)),
        ):
            investigation = self.client.post(
                "/v1/investigate_workload", headers=self.headers, json=request
            )
            bundle = self.client.post(
                "/v1/collect_diagnostic_evidence", headers=self.headers, json=request
            )
            tool.reset_mock()
            logs_only = self.client.post(
                "/v1/collect_diagnostic_evidence",
                headers=self.headers,
                json={**request, "evidence_types": ["logs"]},
            )
            self.assertEqual(["k8s_get_pod_logs"], [call.args[0] for call in tool.await_args_list])

        expected = {"start": "2026-08-11T11:48:00Z", "end": "2026-08-11T12:00:00Z"}
        for operation, response in (
            ("investigate_workload", investigation), ("collect_diagnostic_evidence", bundle)
        ):
            with self.subTest(operation=operation):
                self.assertEqual(200, response.status_code, response.text)
                payload = self.assert_correlated(response)
                self.assertEqual(expected, payload["effective_time_range"])
                log = next(item for item in payload["evidence"] if item["type"] in {"logs", "pod_logs"})
                self.assertEqual("partial", log["status"])
                self.assertTrue(log["uri"])
                self.assertNotIn("fixture raw", response.text)
                self.assertNotIn(unsafe_summary, response.text)
                assert_contract_response(self, f"/v1/{operation}", payload)
        self.assertEqual(["Review workload readiness"], investigation.json()["recommended_next_steps"])
        self.assertEqual(["ADR-021"], investigation.json()["references"])
        self.assertEqual(200, logs_only.status_code)
        self.assertEqual(
            {"start": expected["end"], "end": expected["end"]},
            logs_only.json()["effective_time_range"],
        )


class ChartContractTests(unittest.TestCase):
    def test_chart_requires_consumer_secret_and_disables_kube_token(self) -> None:
        chart_dir = FACADE_DIR.parent / "charts" / "platform-diagnostics-facade"
        values = yaml.safe_load((chart_dir / "values.yaml").read_text())
        chart = yaml.safe_load((chart_dir / "Chart.yaml").read_text())
        deployment = (chart_dir / "templates" / "deployment.yaml").read_text()

        self.assertEqual("0.2.0", chart["version"])
        self.assertEqual("1.1.0", chart["appVersion"])
        self.assertEqual("0.1.8", values["image"]["tag"])
        self.assertEqual(
            "platform-diagnostics-mcp-consumer",
            values["consumerAuth"]["secretName"],
        )
        self.assertIn("automountServiceAccountToken: false", deployment)
        self.assertIn("DIAGNOSTICS_BEARER_TOKEN", deployment)
        self.assertIn(".Values.consumerAuth.secretName", deployment)
        self.assertNotIn("serviceAccountName:", deployment)


if __name__ == "__main__":
    unittest.main()
