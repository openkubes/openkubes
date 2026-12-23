"""Ephemeral caller credentials for loopback and in-process conformance tests."""
import json
from datetime import datetime, timezone
from functools import lru_cache
from pathlib import Path
from tempfile import TemporaryDirectory

import jwt
from cryptography.hazmat.primitives.asymmetric import rsa
from jwt.algorithms import RSAAlgorithm

from consumer_auth import ConsumerAuth

ISSUER = "https://issuer.example.test/diagnostics"
AUDIENCE = "offline-diagnostics"
SUBJECT = "offline-caller"


@lru_cache(maxsize=1)
def signing_key() -> rsa.RSAPrivateKey:
    return rsa.generate_private_key(public_exponent=65537, key_size=2048)


def fixture_auth(
    cluster: str,
    namespace: str,
    extra_grants: dict | None = None,
) -> ConsumerAuth:
    public_key = RSAAlgorithm.to_jwk(signing_key().public_key(), as_dict=True)
    public_key.update(kid="offline", use="sig", alg="RS256")
    profile = {
        "issuer": ISSUER,
        "audience": AUDIENCE,
        "cluster": cluster,
        "jwks": {"keys": [public_key]},
        "grants": {
            SUBJECT: [
                {"operation": "get_platform_health"},
                {"operation": "investigate_workload", "namespace": namespace},
                {"operation": "collect_diagnostic_evidence", "namespace": namespace},
            ],
            **(extra_grants or {}),
        },
    }
    with TemporaryDirectory(prefix="diagnostics-fixture-") as directory:
        path = Path(directory) / "profile.json"
        path.write_text(json.dumps(profile), encoding="utf-8")
        return ConsumerAuth.from_file(str(path))


def fixture_token(subject: str = SUBJECT, **overrides) -> str:
    now = int(datetime.now(timezone.utc).timestamp())
    claims = {"iss": ISSUER, "aud": AUDIENCE, "sub": subject,
              "iat": now, "exp": now + 240}
    claims.update(overrides)
    return jwt.encode(
        claims, signing_key(), algorithm="RS256",
        headers={"kid": "offline", "typ": "at+jwt"},
    )
