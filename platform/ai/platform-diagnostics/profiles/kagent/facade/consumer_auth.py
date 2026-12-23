"""Issuer verification and explicit grants for diagnostics targets."""
from __future__ import annotations

from pathlib import Path
from typing import Annotated, Any, Literal
from urllib.parse import urlsplit

import jwt
from pydantic import BaseModel, ConfigDict, Field, StringConstraints, model_validator

Operation = Literal[
    "get_platform_health", "investigate_workload", "collect_diagnostic_evidence"
]
Identifier = Annotated[str, StringConstraints(min_length=1, max_length=256)]
Namespace = Annotated[
    str, StringConstraints(pattern=r"^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$")
]


class Grant(BaseModel):
    model_config = ConfigDict(extra="forbid")

    operation: Operation
    namespace: Namespace | None = None

    @model_validator(mode="after")
    def check_scope(self) -> Grant:
        if (self.operation == "get_platform_health") != (self.namespace is None):
            raise ValueError("only platform health grants are cluster-scoped")
        return self


class InvestigationTarget(BaseModel):
    model_config = ConfigDict(extra="forbid")

    cluster: Identifier
    namespace: Namespace
    workload: Identifier


class KeySet(BaseModel):
    keys: list[dict[str, Any]]


class AuthProfile(BaseModel):
    model_config = ConfigDict(extra="forbid")

    issuer: str
    audience: Identifier
    cluster: Identifier
    jwks: KeySet
    grants: dict[Identifier, list[Grant]]
    max_token_lifetime_seconds: int = Field(default=300, gt=0)
    investigation_targets: dict[Identifier, list[InvestigationTarget]] = Field(default_factory=dict)

    @model_validator(mode="after")
    def check_issuer(self) -> AuthProfile:
        issuer = urlsplit(self.issuer)
        if (
            issuer.scheme != "https"
            or not issuer.hostname
            or issuer.username is not None
            or issuer.query
            or issuer.fragment
        ):
            raise ValueError("consumer auth issuer must be an HTTPS issuer URL")
        if self.investigation_targets and (
            self.max_token_lifetime_seconds > 60
            or sum(map(len, self.investigation_targets.values())) not in range(1, 33)
            or any(grant.namespace is not None for grants in self.grants.values() for grant in grants)
        ):
            raise ValueError("explicit investigation targets require short-lived tokens and exclusive target grants")
        return self


class ConsumerAuth:
    def __init__(self, profile: AuthProfile) -> None:
        self.issuer = profile.issuer
        self.audience = profile.audience
        self.cluster = profile.cluster
        self.max_token_lifetime = profile.max_token_lifetime_seconds
        self.grants = {
            subject: frozenset((grant.operation, grant.namespace) for grant in grants)
            for subject, grants in profile.grants.items()
        }
        self.investigation_targets = {
            subject: frozenset((target.cluster, target.namespace, target.workload) for target in targets)
            for subject, targets in profile.investigation_targets.items()
        }
        self.keys: dict[str, jwt.PyJWK] = {}
        for entry in profile.jwks.keys:
            if (
                entry.get("kty") != "RSA"
                or entry.get("use", "sig") != "sig"
                or entry.get("alg", "RS256") != "RS256"
                or ("key_ops" in entry and "verify" not in entry["key_ops"])
            ):
                continue
            kid = entry.get("kid")
            if not isinstance(kid, str) or not kid or kid in self.keys or "d" in entry:
                raise ValueError("verification keys must be distinct named public keys")
            key = jwt.PyJWK.from_dict(entry, algorithm="RS256")
            if key.key.key_size < 2048:
                raise ValueError("RSA verification keys must be at least 2048 bits")
            self.keys[kid] = key
        if not self.keys:
            raise ValueError("consumer auth profile must include a public RS256 key")

    @classmethod
    def from_file(cls, path: str) -> ConsumerAuth:
        return cls(AuthProfile.model_validate_json(Path(path).read_text(encoding="utf-8")))

    def authenticate(self, token: str) -> str:
        # The unverified header selects a key only from the IAM-approved local set.
        header = jwt.get_unverified_header(token)
        kid = header.get("kid")
        if (
            header.get("typ") not in ("at+jwt", "application/at+jwt")
            or not isinstance(kid, str)
            or kid not in self.keys
        ):
            raise jwt.InvalidTokenError("unsupported access token")
        claims = jwt.decode(
            token,
            self.keys[kid].key,
            algorithms=["RS256"],
            issuer=self.issuer,
            audience=self.audience,
            options={"require": ["iss", "aud", "sub", "iat", "exp"]},
        )
        subject = claims["sub"]
        if not isinstance(subject, str) or not 1 <= len(subject) <= 256:
            raise jwt.InvalidTokenError("invalid consumer subject")
        issued_at, expires = claims["iat"], claims["exp"]
        if (
            type(issued_at) is not int
            or type(expires) is not int
            or not 0 < expires - issued_at <= self.max_token_lifetime
        ):
            raise jwt.InvalidTokenError("invalid access token lifetime")
        return subject

    def permits(
        self, subject: str, operation: Operation, cluster: str, namespace: str | None,
        workload: str | None = None,
    ) -> bool:
        if operation == "investigate_workload" and self.investigation_targets:
            return (cluster, namespace, workload) in self.investigation_targets.get(subject, frozenset())
        return cluster == self.cluster and (operation, namespace) in self.grants.get(
            subject, frozenset()
        )
