# ADR and design-document audit (Productization Step 1)

Date: 2026-12-08. Baseline: commit `ed7f7c1` / tag `ok236-prod/step-00` on
`feat/ok-236-productize-control-plane`. Docs-only step; no code was changed.

**Method.** Every load-bearing claim in the documents below was checked
against the source at that commit (file:line references are to it) and the
versioned manifests. Live-cluster behavior was **not** re-measured in this
step. Where a claim can only be proven live, it is marked NOT PROVEN even if
the code suggests it holds.

**Verdicts.** ACCURATE: code matches the claim · STALE: was true, code has
moved on · INACCURATE: does not match code · NOT PROVEN: needs live evidence ·
CONFLICT: two documents (or a document and the product brief) disagree and a
human must decide.

## 1. Platform ADRs

### ADR-Platform-015 (Agentic AI) — status: Proposed

| # | Claim | Verdict | Evidence / note |
|---|---|---|---|
| 015-1 | Decision 5: agents are read-only; "applying, remediating, self-healing … are out of scope"; "any future write-capable agent requires its own ADR" | CONFLICT | OK-236 (HITL and HOTL) executes mutations, and the brief productizes them. Agents themselves still hold no write identity (015-4), but *agent-initiated* mutation and HOTL self-healing are explicitly out of scope here. The ADR's own revisit trigger requires a new ADR, so this is the expected path, not an error in 015. |
| 015-2 | Out of Scope: "auto-remediation, self-healing, agent-initiated mutations of any kind" | CONFLICT | Same as 015-1. The new ADR must amend this list explicitly rather than silently contradict it. |
| 015-3 | AR-1 containment: "Agents have no mutating actions by design (Decision 5)"; future write-capable ADR "must re-assess this risk from scratch" | ACCURATE as an obligation | The new ADR has to carry a fresh AR-1 analysis: prompt-injected content can now steer *proposals*. Containment moves to the independent PEP (policy enforcement point), digest binding and human approval. |
| 015-4 | Skills authenticate as the agent pod's own ServiceAccount, read-only, Secrets excluded | ACCURATE (manifests); live NOT PROVEN here | Agent pods run as `lab-inspector` (`manifests/hitl-agent.yaml:34`, `hotl-agent.yaml:34`, `incident-agent.yaml:32`), which has no RoleBinding. The read Role is bound to kagent's `kagent-tools` SA (`manifests/read-rbac.yaml`). The lab's `verify-hitl` target measured this live earlier; not re-run in this step. |
| 015-5 | Agent Interface Contract v1 = OpenAI Chat Completions + tool calling | ACCURATE, not exercised | The lab reaches kagent over A2A (`repair_server.go:247`) and MCP, not via Contract v1. Consistent with the 2026-07-30 amendment (A2A facade behind ADR-021). |
| 015-6 | Header: "Proposed … proposed for Accepted pending three-way sign-off" | Out of scope | Status transitions are a human decision; not touched. |

### ADR-Platform-021 (Read-Only Platform Diagnostics Contract) — status: Draft rev. 3

| # | Claim | Verdict | Evidence / note |
|---|---|---|---|
| 021-1 | `execute_approved_remediation` needs a separate ADR with human approval, RBAC, audit trail, policy enforcement, rollback, blast-radius limits and **four-eyes for PROD** | ACCURATE as an obligation, not yet met | The lab has exactly one operator credential and one approver per decision (`server.go:236,243`). There is no two-person rule. The new ADR must define four-eyes for production tiers. |
| 021-2 | `propose_remediation` is a non-executing Phase 2 option | ACCURATE, useful | This is a good fit for the brief's "LLM produces structured remediation intents". The new design should place intents here rather than invent a parallel shape. |
| 021-3 | Unavailable evidence must be reported (`status: unavailable` + reason), "silent omission is a test failure" (contract test 5) | INACCURATE for the lab collectors | `diagnosis.go:101-103` (events) and `:120-122` (logs) return nothing on API error, with no status or reason. The lab's `/diagnose` is not an ADR-021 implementation, but the expanded collectors (Step 14) must follow this rule. |
| 021-4 | Evidence carries references, never raw payloads or secrets | ACCURATE (lab) | Logs are reduced to 8 fixed indicator labels (`diagnosis.go:131-136`); raw log text never leaves the executor. |
| 021-5 | HTTP + OpenAPI normative, MCP only a thin adapter | NOT APPLIED in the lab | Executor authority APIs are MCP-first (`server.go:33-124`). The product control plane should expose a normative HTTP/OpenAPI API and derive MCP tools from it. Same principle, new contract. |
| 021-6 | Phase 1 provider identities are get/list/watch only | ACCURATE for `lab-inspector`/`kagent-tools`; N/A to executors | Write identities are out of ADR-021's scope by construction. |

### ADR-Platform-001 (Contracts, not Components) — Accepted
Applies directly. The productized control plane should be specified as a
contract (authorization API, policy schema, ledger/audit schema) with kagent,
SQLite/PostgreSQL and the OIDC provider as implementation profiles. No
inaccuracies relevant here.

### ADR-Platform-011 (GitOps) — Proposed
Relevant only to `propose_git_pr`. It establishes Argo CD as the GitOps
profile and the "AI may argue; only humans merge" line (also in 015 AR-1).
Implication: `propose_git_pr` may open a PR but must never merge, approve or
push to a protected branch. No inaccuracies relevant here.

### ADR-Platform-017 (Constraint Envelopes)
Not load-bearing for this design beyond 015's AR-2 cross-reference. No
action.

### `research/README.md` and `research/requirements-inventory.md`

| # | Claim | Verdict | Note |
|---|---|---|---|
| R-1 | Path table lists research assets | STALE | `kagent-hitl-hotl-lab/` is missing from the table. |
| R-2 | Promotion criteria: ADR, named consumer, contract, live evidence | ACCURATE | Governs where the product code may live (decision D1 below). |
| R-3 | requirements-inventory.md | Not applicable | A generic requirements-layer spike; no HITL/HOTL requirements in it. |

## 2. Lab design documents

| # | Document: claim | Verdict | Evidence |
|---|---|---|---|
| L-1 | AUTHORIZATION-DESIGN: HITL availability action limited to `healthy`, replicas 1–2 | STALE | `core.go:241-243`: any deployment name matching a DNS-1123 regex, replicas 1–10 (`maxLabReplicas = 10`, `core.go:227`). |
| L-2 | AUTHORIZATION-DESIGN: HITL RBAC "get/patch only that named Deployment's scale subresource; no template mutation" | INACCURATE | `manifests/hitl-write-rbac.yaml`: `patch` on **all** `deployments` and `deployments/scale` in `kagent-lab`. Template mutation exists via `set_deployment_image` and `restore_deployment_rollout` (`rollout.go:150-186`). The name restriction is enforced only by the executor. |
| L-3 | AUTHORIZATION-DESIGN: HOTL "No workload-controller writes" | INACCURATE | `manifests/hotl-write-rbac.yaml` grants `patch deployments` for pinned-template restore (`rollout.go:289-292`). |
| L-4 | AUTHORIZATION-DESIGN: "Issuer identity comes from that credential's key ID" | INACCURATE | Issuer is the constant `"local-operator"` (`server.go:236,243`) or `"local-repair-operator"` (`repair.go:229`). There is one operator key per tier, so key ID and constant coincide, but nothing derives one from the other. |
| L-5 | AUTHORIZATION-DESIGN: action table (1 HOTL + 2 HITL actions) | STALE | Code has 4 HITL actions (`set_ingress_backend`, `set_deployment_replicas`, `set_deployment_image`, `restore_deployment_rollout`) and 2 HOTL actions (`evict_unhealthy_owned_pod`, rollout restore under `allow_restore`). |
| L-6 | AUTHORIZATION-DESIGN / RECORDS: one-time approval ≤120 s, single use, exact digest, independent of agent | ACCURATE | `core.go:358-375,435`. |
| L-7 | Expiry revalidated before and after durable reservation | ACCURATE | HITL `core.go:446,457`; HOTL `repair.go:483`. |
| L-8 | Crash during EXECUTING becomes UNKNOWN; never retried | ACCURATE | `core.go:185-189`, `repair.go:122-126`; no retry path exists. |
| L-9 | RECORDS: "UNKNOWN, unfinished or unverified repair blocks later mutation" | ACCURATE (HOTL only) | `repair.go:395-399`. **HITL has no equivalent:** `core.go` only reads other proposals at startup (line 185). A HITL `UNKNOWN` on a Deployment does not block the next HITL execution on the same Deployment. See S2. |
| L-10 | RECORDS: capacity bounds 256 / 4096 (HITL); 256 / 64 / 4096 (HOTL); no retention | ACCURATE | `core.go:212`, `repair.go:147`. Crossing a bound sets `failed = true` until restart, and on restart the loaded ledger still exceeds the bound, so the engine stays unusable until someone edits the file by hand. |
| L-11 | RECORDS: repair `name_pattern` `^repair-once-…$` | STALE | Generalized per deployment (`repair_kubernetes.go:24-26`). Record now also has `deployment_name`, `allow_restore`, `revoked_at`; operations have a `restore` variant and statuses `REFUSED`, `NOT_SUBMITTED`, `DENIED`. HITL also has `EXPIRED_BEFORE_SUBMIT`. |
| L-12 | RECORDS / DESIGN: Eviction API only, never a direct-delete fallback | ACCURATE | No DELETE calls anywhere in non-test code; `repair_kubernetes.go:368-379`. |
| L-13 | DESIGN: admin listener is loopback-only | ACCURATE | `server.go:343`, `repair_server.go:172,200` bind `127.0.0.1:9090`. |
| L-14 | DESIGN: verification by a separate read-only identity | ACCURATE in deployment, weak in protocol | Separate SA and pod (`hotl-read-rbac.yaml`, `repair_server.go:170-174`). However, the witness response is unsigned JSON over plain HTTP, its `identity` field is a string the verifier writes itself (`repair_server.go:161`, `server.go:328`), and `VERIFIED` is written by the **executor** process (`repair.go:574`). See S3. |
| L-15 | RISK-CLASSIFICATION: image/command updates are HITL; "no generic workload patch tool" | ACCURATE but STALE in detail | `set_deployment_image` now exists. It is typed (one container's image field), not a generic patch, but see S6. |
| L-16 | OPERATOR-UI: Helm/Argo CD/Flux-managed workloads are routed to the source repo and refused | ACCURATE for the label set used; heuristic | `diagnosis.go:12-29`. Detection is label/annotation-based and unconfirmed against Argo CD's label-tracking mode (`app.kubernetes.io/instance`), which is also a common non-GitOps Helm label. See S13. |
| L-17 | OPERATOR-UI: operations poll every 25 s | ACCURATE | `operations.go:385`. The browser timer ticks every 5 s but refreshes only every 30 s, or every 5 s while a HITL task is submitted/working (`app.js:456-459`). The brief's "polls every 5 s" is therefore only partly right. |
| L-18 | OPERATOR-UI: serialized backend invokes one fixed Make target | ACCURATE, incomplete | `backend.go:68` (`make operator-ui-action`). The operations loop also shells out to `bash scripts/lab.sh operations-observe/-analyze` (`operations.go:265,317`). |
| L-19 | CHANGELOG: "Cap UI repair grants at 600 seconds, two uses" | STALE | The same file's newer entry and code say 1 h / 10 uses (`operatorui/server.go:384`, `repair.go:194`). |
| L-20 | OPENKUBES-PROPOSAL: "the proposed OpenKubes path still requires human approval for each concrete agent-initiated mutation" | CONFLICT | The product brief makes standing HOTL mandates a product feature. AUTHORIZATION-DESIGN cites Arash's 2026-11-23 instruction for "narrow, revocable standing mandates". Which one is the product position is decision D2. |
| L-21 | Untracked `kyverno.yaml` at lab root | Cleanup | A live `kubectl get` export (has `uid`, `resourceVersion`, `creationTimestamp`). Its rules match `manifests/admission-policy.yaml` (same 6 messages, 12 expressions), and nothing references the file. It was committed only as part of the Step 0 snapshot. Propose deleting it in Step 3. |

## 3. Security findings from the code read

These are inputs to the Step 2 design. None is fixed in this step. Severity
is relative to the product target, not to the disposable lab.

| ID | Severity | Finding | Product requirement it creates |
|---|---|---|---|
| S1 | Medium | HITL marks **every** patch error `UNKNOWN` (`core.go:466-470`). That includes 4xx responses such as a failed JSON-Patch `test` precondition (422) or 409, where Kubernetes definitely did not apply the change. HOTL distinguishes `REFUSED` for 4xx (`repair.go:502-505`). | One classifier for both tiers: definitive refusal (4xx) → `REFUSED`; transport error / timeout / 5xx → `UNKNOWN`. |
| S2 | High | A HITL `UNKNOWN` blocks nothing (L-9). A second approved change can run against a target whose previous mutation outcome is unknown. | `UNKNOWN`/`UNVERIFIED` blocks further writes **per target** in both modes, until reconciled (Workstream 2). |
| S3 | High | The witness is not cryptographically bound. The executor (writer) fetches an unsigned witness response over plain HTTP and writes `VERIFIED` itself. A compromised executor or anything on the network path can fabricate verification. The verifier's identity is a self-asserted string. | The witness signs its attestation with its own key (or writes to the store under its own DB identity), and the engine verifies it. mTLS between components (Workstream 4). |
| S4 | High (raised in §6) | The read-only `/diagnose` MCP endpoint is served by the **write-capable** HITL executor process under its SA (`server.go:346`), and that SA also holds `pods/log` (`hitl-read-rbac.yaml`, `hitl-diagnose`). A dispatch bug would expose write tools to the diagnostic credential. | Diagnostics run in a separate read-only process and identity. |
| S5 | Medium | Diagnostics drop API errors silently (021-3). | Collectors return explicit `unavailable` + reason. |
| S6 | Medium | `set_deployment_image` accepts any reference matching `^[a-zA-Z0-9][a-zA-Z0-9._:/@-]{0,255}$` (`core.go:229`): any registry, tags allowed. Admission exempts both executors from the "workload intent" rule (`admission-policy.yaml:81`). The human approval is the only control. | Policy-as-code: registry allow-list and optional digest-pinning requirement per namespace/policy. |
| S7 | Low | Write RBAC is namespace-wide for Deployments (L-2, L-3). Name and field scope are enforced only by the executor plus Kyverno. | Accept as RBAC's granularity limit, but document it, and generate per-policy RBAC from the capability registry instead of hand-written Roles. |
| S8 | Medium (availability) | Capacity caps permanently brick the engine (L-10). | Transactional store with retention/archival (Workstream 2). |
| S9 | High (prod) | One shared bearer key per tier and a constant issuer string. There is no per-human identity, no role separation and no four-eyes rule (021-1). | OIDC identity on every decision, roles, four-eyes for production tiers (Workstream 4). |
| S10 | Low | The HITL `/health` endpoint is unauthenticated and returns the proposal count (`server.go:347-355`). | Health returns status only. |
| S11 | Low | `execute_repair` holds the MCP request open for up to 90 s waiting for the witness (`repair.go:561`). Verification is coupled to the agent's request lifetime. | Verification becomes asynchronous in the engine; the caller gets `APPLIED_UNVERIFIED` plus an operation ID. |
| S12 | Low | Fixture special cases are in the authority path: `repair-once` skips the healthy-baseline check (`repair.go:208`), `lab.example.test` and `healthy`/`healthy-alt` are hard-coded (`kubernetes.go:169-200`). | All of these move into the policy registry, as lab-specific policy values, not code. |
| S13 | Low–Medium | GitOps ownership is inferred from labels (L-16): false negatives possible (unconfirmed for Argo CD label tracking), and plain Helm releases are treated as GitOps. | Ownership declared in policy (per namespace/selector: `gitops: {provider, repo, path}`), with label detection kept only as a deny-side safety net. |

## 4. Proposed ADR actions for Step 2 (for review, not yet applied)

1. **New ADR-Platform-028 "Human-authorized mutation control plane"**
   (draft). It satisfies 015's revisit trigger and 021's
   `execute_approved_remediation` precondition. It decides: an independent PEP;
   one engine with one-time and standing grant modes; typed action plugins;
   policy-as-code; witness separation with signed attestations; fail-closed
   reconciliation; four-eyes for production tiers; agents keep zero write
   identity; LLM output is never authority. Fresh AR-1 analysis.
2. **ADR-015 amendment (small).** Decision 5 and Out of Scope get a pointer:
   "Mutation is governed by ADR-028. Agents remain without write identity and
   may only *propose*." No other changes. This avoids two ADRs silently
   contradicting each other.
3. **ADR-021 amendment (small).** Name ADR-028 as the separate ADR required
   for `execute_approved_remediation`. State that structured remediation
   intents reuse the `propose_remediation` Phase 2 shape. The contract itself
   is unchanged.
4. **Lab docs.** Correct L-1…L-5, L-11, L-19, R-1 with dated "superseded /
   current code" notes rather than rewriting history (the lab is evidence).
   Delete `kyverno.yaml` (L-21) in Step 3.

All ADR edits are drafts for human review. Statuses are not changed; that is
the deciders' call ("AI may argue; only humans merge").

## 5. Decisions needed at Checkpoint 1 (asked at the end of Step 2)

| ID | Question | Recommendation |
|---|---|---|
| D1 | Where does product code live before promotion criteria are met? | `research/ok-control-plane/` (new Go module beside the lab). Promote to `platform/ai/control-plane/` only after Step 19 evidence. |
| D2 | Product position on standing HOTL mandates (L-20) | Allow them only for action plugins classified `HOTL_ELIGIBLE` in policy (today: evict unhealthy owned Pod; restore pinned template). Every other action is one-time HITL. Four-eyes for production tiers. |
| D3 | Dependencies vs. today's fully offline builds | Pinned `go.sum`; one explicit `deps` step that fills a module cache under `.runtime/`; all builds/tests then run `--network none` with `GOFLAGS=-mod=mod GOPROXY=off`. No vendoring in Git. |
| D4 | SQLite driver | `modernc.org/sqlite` (pure Go, no cgo, works in the alpine builder and distroless images). |
| D5 | OIDC provider for the lab | Dex in the kind lab (static users, no external IdP); Keycloak stays the platform profile per ADR-015. |
| D6 | Git provider for `propose_git_pr` | GitHub first behind a provider interface; a local Gitea in kind for offline/e2e tests. |

## 6. Addendum (Step 2, 2026-12-08): ADRs missing from this branch

The Step 1 audit read only the ADRs present on this branch. Its merge base with
the local `origin/main` ref is 233 commits behind, and that ref (last fetched
2026-08-18) contains **ADR-028 to ADR-035**, which this branch lacks. Three of
them bear directly on this work and were read in Step 2:

| ADR (status on main) | Relevance | Effect on the design |
|---|---|---|
| ADR-030 Cluster Lifecycle Control-Plane Execution Model (Proposed) | Defines the **Contract Executor** role: non-authoritative, typed semantic operations, no generic command endpoint, negative RBAC conformance tests | ADR-036 adopts the role name and its conformance obligations for workload mutation |
| ADR-034 `ok up` / authorized desired-state transitions (Proposed) | Claim-before-accept; outcomes `ACCEPTED` / `PRECONDITION_FAILED` / `ALREADY_ACCEPTED` / `INDETERMINATE`; recovery by inspecting durable state for the exact transition tuple | ADR-036 maps `REFUSED`→`PRECONDITION_FAILED` and `UNKNOWN`→`INDETERMINATE`; reconciliation follows §12; the transition-ID annotation makes the tuple inspectable on Kubernetes objects |
| ADR-035 Hybrid intent and control-plane execution (Proposed, extends ADR-015) | Agents are untrusted authoring consumers (INV-035-1…8); WYSIWYS approval binding of the rendered review artifact; MCP surface must not be built by subtracting methods from a mutating API; **scoped standing approvals require a separate ADR** | ADR-036 binds `review_digest`, keeps agents off every authorizing or executing endpoint, and is that separate ADR for HOTL, limited to deterministic (non-agent) origination |

ADR-015 is identical on main. ADR-021 on main only adds the Profile B conformance
stub. Neither changes a verdict above.

**Sharpened finding S4.** The lab's read-only `/diagnose` MCP endpoint is
`Engine.call` with every tool except `inspect_deployment` filtered out
(`server.go:37-45`). ADR-035 §5 names exactly this, deriving the agent surface by
subtracting methods from a mutating API, as non-conforming. Severity raised to
**High** for the product.

**Numbering.** ADR-028 and ADR-029 are taken on main, so the new ADR is
provisionally **ADR-Platform-036**. The number must be rechecked against the real
remote before merge.

**Decision D7 (new).** Rebase `feat/ok-236-productize-control-plane` onto current
`main` before code work starts (Step 3), or only at PR time? Recommendation: rebase
at the start of Step 3, after a fresh `git fetch`, so ADR-030/034/035 are in the tree
and relative links from ADR-036 resolve.
