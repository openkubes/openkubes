# Identity, roles and transport (v1alpha1)

Implements ADR-Platform-036 §11. Lab profile: Dex inside the kind lab (decision D5).
Platform profile: Keycloak (ADR-Platform-015).

## Human principals

- Authentication: OIDC authorization code flow with PKCE, performed by the console
  backend (BFF). The browser gets an HttpOnly, `SameSite=Strict`, host-only session
  cookie and a CSRF token, as in the lab console today.
- On every state-changing call, the console forwards the user's **access token**
  (audience `openkubes-control-plane`). The control plane validates it itself:
  - `iss` equals a configured issuer; signature from that issuer's JWKS
    (cached, refreshed on unknown `kid`); algorithms `RS256` or `ES256` only;
  - `aud` contains `openkubes-control-plane`; `exp`, `nbf`, `iat` checked with
    60 s maximum clock skew; maximum token age 15 minutes for decisions;
  - token type is an access token (`typ`/`token_use` per provider profile).
- **Principal identity** = `(iss, sub)`. `email`, `name` and `preferred_username` are
  display data only and never used for authorization or four-eyes comparison.
- Groups come from a configured claim (default `groups`) and map to roles through
  static configuration owned by `policy_admin`, not through the policy file.

The console backend therefore cannot create a decision for a user who is not
present; a stolen console session without a valid access token can read but not
decide.

## Roles and permissions

| Permission | viewer | approver | mandate_issuer | reconciler | policy_admin |
|---|:-:|:-:|:-:|:-:|:-:|
| read proposals, operations, blocks, events, stream | ✓ | ✓ | ✓ | ✓ | ✓ |
| create a proposal (human origin) | | ✓ | ✓ | | |
| approve / reject a proposal | | ✓ | | | |
| revoke a one-time authorization | | ✓ | ✓ | | ✓ |
| request / approve / reject a mandate | | | ✓ | | |
| revoke a mandate, stop all automation | | ✓ | ✓ | ✓ | ✓ |
| collect reconciliation evidence, acknowledge, approve | | | | ✓ | |
| activate a policy, export audit | | | | | ✓ |

Revocation and stop are deliberately available to more roles than issuance:
withdrawing authority must never wait for a specific person.

## Separation of duties

- A human proposer cannot approve their own proposal.
- Approval counts are over distinct `(iss, sub)` principals.
- A mandate request counts as the requester's approval; production needs a second
  `mandate_issuer`.
- A reconciliation request counts as the requester's approval; production needs a
  second `reconciler`.
- Policy activation in production needs two distinct `policy_admin` principals.

## Service identities

| Service | Kubernetes ServiceAccount | Transport identity | May call |
|---|---|---|---|
| console | `ok-console` (no RBAC) | client cert `spiffe://<trust-domain>/ns/<ns>/sa/ok-console` | control-plane API (user token forwarded), witness `POST /v1/observations` (read-only views) |
| control-plane | `ok-executor-<profile>` (generated write Role + read Role) | server and client cert for its SA | Kubernetes API, witness, Git provider (for `propose_git_pr`) |
| witness | `ok-witness` (read-only Role) | server cert | Kubernetes API (read) |
| diagnostics | `ok-diagnostics` (read-only Role incl. `pods/log`, `events`) | server cert | Kubernetes API (read) |
| agent-adapter | `ok-agent-adapter` (no RBAC) | client cert | control-plane `POST /v1/proposals`, `GET /v1/proposals/{own}`; diagnostics |
| kagent agents | e.g. `lab-inspector` (no RBAC) | static per-agent credential to the adapter (kagent `headersFrom` Secret) | agent-adapter only |

- **mTLS** between all components, with certificates from a cluster CA
  (cert-manager in the lab). The control plane authorizes service calls by the URI
  SAN, not by network location.
- Agent → adapter authentication stays a per-agent bearer credential until kagent
  supports client certificates or projected tokens for remote MCP servers. **NOT
  PROVEN** whether kagent 0.9.12 can. This is acceptable because an agent credential
  only permits proposing (INV-035-2, INV-036-6).

## Witness signing

- Ed25519 key pair per witness instance; the private key is mounted only into the
  witness Pod. The control plane holds the public keys with key IDs.
- Attestation envelope:
  `{schema:"ok.attestation/v1", key_id, witness_identity, cluster_uid, operation_id,
  purpose, observed_at, observed}`. `payload_digest` = sha256(JCS(envelope)),
  `signature` = Ed25519(payload_digest bytes), base64url.
- Rotation: add the new public key, switch the witness, remove the old key after the
  longest verification and reconciliation window. Attestations stay verifiable via
  the stored key ID.

## Development mode

- Enabled only by `--auth-mode=dev-local-key` **and** `--dev`. With anything else
  the control plane refuses to start.
- Listeners bind to loopback only; startup fails otherwise.
- The principal is `(iss="dev:local", sub=<key id>)` and every decision records
  `auth_method = dev`.
- A policy with `environment: production` cannot be activated in dev mode.

## Audit fields

Every decision and event records `actor_iss`, `actor_sub`, `actor_display`,
`actor_groups`, `actor_roles` (as evaluated at that moment) and `auth_method`.
Service actions record the service's SPIFFE ID as the actor.
