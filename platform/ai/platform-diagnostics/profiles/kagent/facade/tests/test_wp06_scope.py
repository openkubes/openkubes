from datetime import datetime, timezone
from unittest import TestCase
from unittest.mock import patch

from fastapi.testclient import TestClient
from jwt import ExpiredSignatureError, InvalidTokenError
from jwt.algorithms import RSAAlgorithm
from pydantic import ValidationError

from app import app
from consumer_auth import AuthProfile, ConsumerAuth
from consumer_fixture import AUDIENCE, ISSUER, SUBJECT, fixture_token, signing_key


TARGET = {"cluster": "lab-a", "namespace": "synthetic", "workload": "same-name"}


def profile(**changes):
    key = RSAAlgorithm.to_jwk(signing_key().public_key(), as_dict=True)
    key.update(kid="offline", alg="RS256", use="sig")
    return {
        "issuer": ISSUER, "audience": AUDIENCE, "cluster": "lab-a", "jwks": {"keys": [key]},
        "grants": {}, "max_token_lifetime_seconds": 60,
        "investigation_targets": {SUBJECT: [TARGET]}, **changes,
    }


class ScopedConsumerTest(TestCase):
    def setUp(self):
        self.auth = ConsumerAuth(AuthProfile.model_validate(profile()))

    def test_scoped_profile_requires_bounded_exclusive_targets(self):
        too_many = [{**TARGET, "workload": f"dep-{i}"} for i in range(33)]
        for changes in (
            {"max_token_lifetime_seconds": 61},
            {"grants": {SUBJECT: [{"operation": "investigate_workload", "namespace": "synthetic"}]}},
            {"investigation_targets": {SUBJECT: too_many}},
            {"investigation_targets": {SUBJECT: []}},
        ):
            with self.subTest(changes=changes), self.assertRaises(ValidationError):
                AuthProfile.model_validate(profile(**changes))

    def test_only_exact_subject_operation_and_target_are_permitted(self):
        cases = [
            (SUBJECT, "investigate_workload", "lab-a", "synthetic", "same-name", True),
            ("different-user", "investigate_workload", "lab-a", "synthetic", "same-name", False),
            (SUBJECT, "investigate_workload", "lab-b", "synthetic", "same-name", False),
            (SUBJECT, "investigate_workload", "lab-a", "other-ns", "same-name", False),
            (SUBJECT, "investigate_workload", "lab-a", "synthetic", "other-name", False),
            (SUBJECT, "collect_diagnostic_evidence", "lab-a", "synthetic", "same-name", False),
        ]
        for *args, allowed in cases:
            with self.subTest(args=args):
                self.assertEqual(self.auth.permits(*args), allowed)

    def test_scoped_route_fails_closed_without_a_scoped_collector(self):
        now = int(datetime.now(timezone.utc).timestamp())
        token = fixture_token(iat=now, exp=now + 45)
        with patch.object(app.state, "consumer_auth", self.auth, create=True), \
                patch.object(app.state, "wp02_evaluation_trial", None, create=True), \
                patch("app._get_workload_pods", side_effect=AssertionError("legacy collector invoked")), \
                TestClient(app) as client:
            response = client.post("/v1/investigate_workload", json=TARGET, headers={"Authorization": f"Bearer {token}"})
        self.assertEqual(response.status_code, 503)
        self.assertEqual(response.json()["code"], "provider_unavailable")

    def test_60_seconds_has_no_expiry_grace(self):
        issued = 2_000_000_000
        token = fixture_token(iat=issued, exp=issued + 60)
        overly_long = fixture_token(iat=issued, exp=issued + 61)
        with patch("jwt.api_jwt.datetime") as clock:
            clock.now.return_value = datetime.fromtimestamp(issued + 59, timezone.utc)
            self.assertEqual(self.auth.authenticate(token), SUBJECT)
            clock.now.return_value = datetime.fromtimestamp(issued + 60, timezone.utc)
            with self.assertRaises(ExpiredSignatureError):
                self.auth.authenticate(token)
            clock.now.return_value = datetime.fromtimestamp(issued, timezone.utc)
            with self.assertRaises(InvalidTokenError):
                self.auth.authenticate(overly_long)
