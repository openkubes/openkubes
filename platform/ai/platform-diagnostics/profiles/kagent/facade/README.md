# Diagnostics facade — OpenAPI → kagent shim

Makes kagent a **conformant provider** of the Read-Only Platform Diagnostics
Contract. It implements the normative `contract/openapi.yaml` and, per request,
invokes the `openkubes-platform-agent` (kagent), then shapes the agent's output
into the contract schema
(`RankedHypothesis` with
`counter_evidence_status`, `EvidenceRef` references-only, `provider_capabilities`).

```
Authorized consumer ─(HTTP/OpenAPI)─► facade ─(A2A/API)─► openkubes-platform-agent
                                       │                    │ delegates to specialists
                                       └── ADR-021 result ◄─┴─ scoped Kubernetes tools
```

The optional MCP adapter exposes the same HTTP contract to authorized consumers.
The facade invokes the live kagent endpoint and maps its output into the
provider-neutral schema. For workload investigations it first collects the
actual pod identities, status, events, describe output, and logs through the
scoped read-only tools server. The facade owns the canonical evidence catalog;
agent-produced hypotheses may cite its stable evidence IDs but cannot mint
resource identities or evidence references.

The facade verifies a diagnostics access token and authorizes its authenticated
subject for the requested operation and target before calling the agent or tools.
Each instance serves one provider cluster. Invocation audit records distinguish
the caller and decision, correlated by `X-Invocation-Id` and optional
`X-Request-Id`. See [ADR-021](../../../../../../architecture/decisions/ADR-Platform-021-read-only-platform-diagnostics-contract.md)
for the trust and rollout decisions.

## Config (all env; endpoints are Provider Values from ok-cluster)

The agent is invoked over A2A at `{KAGENT_BASE_URL}/api/a2a/{KAGENT_NAMESPACE}/{KAGENT_AGENT}`
(JSON-RPC 2.0, `message/send`; enabled by `declarative.a2aConfig` on the Agent).

| env | meaning | default |
|---|---|---|
| `KAGENT_BASE_URL` | kagent controller svc (A2A served here) | `http://kagent.kagent.svc.cluster.local:8083` |
| `KAGENT_NAMESPACE` | namespace the Agents are deployed in | `platform-diagnostics` |
| `KAGENT_AGENT` | agent to invoke | `openkubes-platform-agent` |
| `KAGENT_TOOLS_URL` | scoped read-only Kubernetes MCP server | `http://platform-diagnostics-tools.platform-diagnostics.svc.cluster.local:8084/mcp` |
| `KAGENT_TOKEN` | bearer for kagent, if enabled | _(unset)_ |
| `DIAGNOSTICS_AUTH_PROFILE` | path to the owner-provisioned issuer and grant profile | _(unset, diagnostics disabled)_ |
| `PROVIDER_NAME` | logical provider id for audit | `kagent` |
| `PROVIDER_CAPS` | JSON of capability flags (Talos vs RKE2 delta) | see `app.py` |

The facade holds **no Kubernetes credentials** — cluster access lives only in the
kagent tool-executor's ServiceAccount. Its chart disables ServiceAccount-token
automount.

The profile supplies `issuer` (HTTPS), `audience`, the single `cluster`,
`jwks` (public `RS256` verification keys with `kid`), and `grants` keyed by
the verified token subject. Each grant declares the exact `operation` and, for
workload operations, the `namespace`. `max_token_lifetime_seconds` defaults to
300. Configure the reference issuer to issue diagnostics access tokens with the
`at+jwt` header type. Refresh the approved key set and restart the facade when
the issuer rotates keys.

The existing chart's `consumerAuth.profileSecretName` optionally mounts the
profile from an operator-provisioned Secret with key `profile.json`. Its
default release image and legacy Secret reference remain in place. Select the
matching identity-aware image and profile only after Platform IAM and security
approval. A facade without a profile reports unavailable and invokes no tools.
Use the [offline conformance suite](../../../contract/tests/README.md) for
synthetic identities.

## Build

```bash
# Image: build MULTI-ARCH. A plain `docker build` on Apple Silicon produces an
# arm64-only manifest, which the amd64 cluster nodes reject with
# "no match for platform in manifest". Use buildx and push a manifest that
# includes the node architecture (--provenance=false keeps it to real platforms):
docker buildx build --platform linux/amd64,linux/arm64 --provenance=false \
  -t ghcr.io/openkubes/platform-diagnostics-facade:0.1.8 --push .
```
