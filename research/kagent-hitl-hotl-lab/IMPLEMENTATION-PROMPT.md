# Implementation prompt for a coding agent (Codex or Claude Code): OK-236 kagent HITL/HOTL proof of concept

**This file is your task. Execute it now.** Start with Phase 0 and work through the phases in order. Stop at **Checkpoint 1** and **Checkpoint 2** and wait for Daniel's approval. Do not wait for a further instruction.

You are implementing the proof of concept for Jira ticket **OK-236**
(project `OK`, kubernauts.atlassian.net, successor of OK-129). Talk to Daniel in
**German**. Write all code comments, docs, commit messages and PR text in **English**.

## 1. Goal

Build a **demonstrable, reproducible PoC** on a **local kind cluster** that shows how
a Kubernetes AI agent (kagent) can act safely, and when a human must stay in control.
It compares **Human-in-the-Loop (HITL)** and **Human-on-the-Loop (HOTL)**. It is a real
running environment, **not a simulation**. The end result is something Daniel can show.

What the PoC must demonstrate:

1. **HOTL: autonomous repair.** The agent runs inside the cluster and checks it
   **periodically**. It finds a deliberately broken pod/deployment in a dedicated test
   namespace and repairs it on its own, but only under a **standing mandate**: a narrow,
   pre-authorized, reversible, namespace-scoped action set that a human issued earlier and
   can revoke at any time. Every mutation leaves verifiable evidence, and revoking the
   mandate demonstrably stops the agent.
2. **HITL: approval before action.** **Ingress** changes are never executed without a
   prior human approval. The agent proposes the exact change and its scope, a human
   approves or rejects it, and a rejection changes nothing.
3. **Learning permission loop.** With insufficient rights the agent does not guess and
   does not fail silently. It asks whether it may perform a concrete action (exact verb,
   resource, namespace). The human answers with a **one-time permission** or a
   **standing mandate** (the long-term variant, see sections 5 and 6).
4. **Interaction through kagent's own web UI** first. No custom UI at the start.

**Working model (derived from Arash's guidance on 2026-11-23, to be validated in the
design note of Phase 3):** HITL means every mutation needs a fresh, one-time human
approval. HOTL means mutations are covered by a standing mandate that a human issued
earlier and can revoke. In both cases every single mutation is independently authorized
against that approval or mandate and leaves verifiable evidence.

## 2. Read first (in this order)

1. `/Users/gawenda/temp/kubernauts/ok/openkubes/CLAUDE.md` (untracked in the main
   checkout, so it is **not** in your worktree and is not loaded automatically, whichever
   agent you are; there is no `AGENTS.md`). Read it explicitly by this absolute path. Its
   ground rules apply. The only override is in section 4 below.
2. `CONTRIBUTING.md` (make-based workflow, standard targets, self-documenting `help`).
3. `docs/kagent-standalone/` (`reference.md`, `runbook.md`, `evidence-protocol.md`) and
   `research/kagent-standalone/` (`README.md`, `access/README.md`, `agents/`, `fixtures.yaml`).
   This is the historical OK-129 baseline, **not** a current security proof.
4. `/Users/gawenda/temp/kubernauts/ok/ok-cluster/ok-kagent/kagent/` (installer, `access-config.yaml`,
   `ok129_access.py`) to see how the write tool server and its identity are generated today.
5. `/Users/gawenda/temp/kubernauts/ok-console/demos/wjax-2026/` for the digest-bound approval
   **pattern only** (explicitly not real authorization).
6. Jira OK-236 and OK-129 **including all comments**, read-only. Do **not** create or edit
   Jira content unless Daniel explicitly asks.

## 3. Where to work

- Worktree: `/Users/gawenda/temp/kubernauts/ok/openkubes-ok-236`
- Branch: `feat/ok-236-kagent-hitl-hotl-poc`, based on `feat/kagent-standalone` (`5333d8c`).
- Put the PoC under `research/kagent-hitl-hotl-lab/` (not `platform/`: this PoC has no ADR,
  no contract and no consumer; see `research/kagent-standalone/README.md`).
- Small, focused commits: `feat(kagent): ... (OK-236)`.
- **Never push to `main`, never force-push, and do not push at all unless Daniel asks.**
- Three stale files `.git/stale-ok236-*` in the main checkout are harmless leftovers and can be deleted.

## 4. Cluster safety (overrides the Kubernetes section of CLAUDE.md for this PoC only)

- **Execution environment:** this work needs Docker, `kind`, `kubectl` and `helm` on Daniel's
  machine. If your sandbox blocks Docker, the network or writes outside the worktree, say so
  in Phase 0, list the exact commands Daniel has to run himself, and continue with everything
  that does not need the cluster. Never fake cluster output.

- The only cluster you may mutate is the **disposable kind cluster this PoC creates**
  (name it e.g. `ok-hitl-hotl-lab`). Never touch `ok-ai`, `ok-infra`, `ok-kagent`, `ok-shared`,
  `ok-mgmt`, `ok-robotics` or `ok-openstack`.
- The scripts must write a **dedicated, gitignored kubeconfig** (`kind create cluster --kubeconfig ...`)
  and must **not** modify or switch the user's default kubeconfig or context.
- Before every mutating command, assert the expected context name. Fail closed on mismatch.
- All cluster actions go through `make` targets (CONTRIBUTING.md). Do not run ad-hoc
  `kubectl apply` / `helm install` outside of targets.
- Never put secrets, IPs, private endpoints or live logs into Git. Config such as the model
  endpoint and API keys lives in an untracked `.env` (provide `.env.example`).
  Live evidence is stored outside the repo and only sanitized excerpts are committed.

## 5. Decisions already made (do not re-litigate)

- kind cluster, everything local, reproducible from a script (`make up` / `make clean`).
- **kagent 0.9.12**, pinned, installed from the official Helm/OCI charts. Daniel did not choose;
  this is the default because the repo is built on it. kagent 1.0 (released 2026-11-09, breaking
  changes) is **out of scope**; do not upgrade. Note it as a follow-up only.
- **Model provider must be configurable** via `.env`. Default: a local Ollama with `gpt-oss:20b`
  (`num_ctx=32768`) as in OK-129. Ask Daniel for the endpoint at the start. If the kind pods
  cannot reach it, say so and stop instead of switching providers.
- **Long-term permission is a narrowly scoped, revocable standing mandate, not a permanent RBAC
  extension for the agent** (Arash, 2026-11-23). A mandate is a recorded, auditable object that the
  human creates and revokes through a make/CLI script (e.g. `make mandate-grant` /
  `make mandate-revoke`), never the agent. It names the action, the resource kind and name pattern,
  the namespace and any limits, and should carry an expiry or review date (justify if you omit it).
  **One-time** means a single approval, or a mandate valid for exactly one mutation. The OK-129
  generator grants write RBAC to the tool server: reuse its guardrails, not that
  RBAC-as-authorization model.
- Interaction via the kagent UI (port-forward). Periodic checks are triggered from outside the agent.

## 6. Security rules (not negotiable)

1. **Prompts and the agent's built-in approval switches are not authorization.** Limits come
   from narrow tool identities, Kubernetes RBAC, admission policies and an execution
   boundary that is verified independently of the model.
2. **Every mutation must be independently authorized and verifiable** (Arash, 2026-11-23).
   Even under a standing mandate, each concrete mutation is checked against that mandate by a
   component other than the agent and the model, and leaves evidence: mandate or approval id,
   what changed (diff or digest), which identity executed it, the result, a timestamp, and an
   independent read-back of the resulting state. Revoking a mandate must stop the very next
   mutation. Do not implement a mandate by adding a Role/RoleBinding for the agent or its tool
   server that outlives the mandate. The executor's own narrow RBAC is the outer limit, the
   mandate is the authorization.
3. The agent **never** gets rights on RBAC, Secrets, ServiceAccounts, Namespaces, admission
   policies or cluster-scoped resources, and never rights outside the test namespace. It must
   not be able to grant itself anything.
4. A confirmation typed in the chat is **not** authorization. A mandate or approval exists only
   once the independent mechanism has recorded it, and it must be auditable (who issued it, what
   it covers, when, expiry or review date, revocation state).
5. kagent's `requireApproval` is a workflow gate on the agent's tool reference, **not** a
   server-side enforcement. Agents sharing one tool server share one permission set. Use
   **separate tool servers/identities per tier** (HOTL repair vs. HITL ingress). RBAC is the outer
   limit of what an identity can do, not the authorization of an individual mutation (see the rule
   on independent authorization above).
6. `update`/`patch` on a workload controller can switch `serviceAccountName`, mount a Secret
   or change image and command. Do **not** hand out generic `patch` on Deployments. Either
   use narrow tools (e.g. delete a failing pod so its controller recreates it) or prove with
   negative tests that an admission policy (Kyverno preferred) blocks the escalation paths.
7. Never work around a guardrail to produce evidence. Ungated writes and cluster-wide write
   scope are refused by design.
8. **Do not claim anything is verified unless you ran it.** Report every property as
   **PASS / FAIL / NOT PROVEN** and name the steps that would close a gap.

## 7. Facts to verify first (taken from docs/web, not tested here)

- In kagent docs, `requireApproval` is a list of tool names under an `mcpServer` entry in the
  Agent's tools; the UI shows **Approve / Reject** with the proposed YAML and a rejection reason
  that reaches the agent. `ask_user` is built in. The doc page targets 0.10.x, so **verify the
  behavior in 0.9.12** before building on it.
- A one-time vs. standing choice is **not** documented as a built-in UI feature, and kagent has
  no notion of mandates. Plan for a custom mechanism.
- No built-in scheduler was found. The A2A endpoint is on the kagent controller service port
  8083 at `/api/a2a/{namespace}/{agent}`. A `CronJob` that calls it with a fixed prompt is the
  planned trigger (event-driven alternative: `khook`). Verify both.
- The tool server identity (a ServiceAccount), not the agent pod, executes Kubernetes calls.

## 8. Work plan (run, record, commit per phase)

**Phase 0: Preflight.** Check docker (or equivalent), kind, kubectl, helm, git and the model
endpoint. Ask Daniel for the endpoint and model. Report what is missing instead of installing
things silently.

**Phase 1: `make up`.** kind cluster, kagent 0.9.12, model config, read-only by default. `make verify`.

**Phase 2: Fixtures and read-only agent.** Test namespace with a healthy control, a crashing
pod/deployment, an image-pull failure and an Ingress. A read-only inspector agent usable in the UI.

**Phase 3: Authorization boundary design note.** Before building any write path, write a
**short design note** that answers: (a) the mandate schema (action, resource kind and name
pattern, namespace, limits such as max uses or rate, issuer, expiry or review date, revocation
state); (b) where mandates and one-time approvals are stored; (c) which independent component
validates and executes every single mutation. Recommended starting point to evaluate: a small
executor (policy enforcement point) with its own narrow identity that exposes the repair and
Ingress tools to the agent as MCP tools, checks each call against the active mandate or approval,
executes only on a match and writes an evidence record, while the agent only proposes. Compare it
with at least one alternative (e.g. admission-policy-based checking) and state the trade-offs;
(d) how the agent's request for more rights is surfaced; (e) how HITL (fresh one-time approval per
mutation) and HOTL (standing mandate) map onto this one mechanism.
**CHECKPOINT 1: stop and review the note with Daniel before coding.**

**Phase 4: HITL for Ingress.** Built on the boundary from Phase 3. Every Ingress change in the
test namespace needs a fresh, one-time approval. Approve and reject drills; prove the rejection
changed nothing and that the reason reached the agent (re-issuing the identical call is a FAIL).
**CHECKPOINT 2: stop, summarize in German, let Daniel look at it in the UI.**

**Phase 5: HOTL repair loop.** Periodic trigger from outside the agent. The repair actions
(narrow, reversible, namespace-scoped) run only under a standing mandate, and each action leaves
an evidence record. `make hotl-stop` revokes the mandate, and the next mutation attempt is
demonstrably denied (show before and after state).

**Phase 6: Permission loop.** When rights are missing, the agent asks for a concrete action
(verb, resource, namespace). Implement `make mandate-grant` / `make mandate-revoke` (run by the
human, never by the agent) and demonstrate: a one-time permission (single use), a standing
mandate, a denied request, and a revocation that takes effect on the next mutation.

**Phase 7: Negative tests.** At least: foreign namespaces and resources, missing, expired or
revoked approval or mandate, an out-of-scope mutation under a valid mandate, replay of an
approval and reuse of a one-time permission, unauthorized identity, stop before execution, and
indirect privilege escalation through workload specs (ServiceAccount, Secret reference,
hostPath/host access, privileged container) with the Kyverno policies that block them. Verify the
**actual** rights of every executing identity against the API (`kubectl auth can-i`) and show that
no Role/RoleBinding for the agent or its tool server outlives a mandate. When you add or change a
test, break the thing on purpose, watch it go red, restore it.

**Phase 8: Docs.** In English under `research/kagent-hitl-hotl-lab/`: runbook (exact versions,
commands, sanitized logs), the mandate model (schema, lifecycle, evidence record format), a
compact **HITL/HOTL comparison matrix** (permissions, approval, expiry/revocation,
audit/evidence, failure behavior), the PASS/FAIL/NOT PROVEN evidence list, and a **1-2 page
implementation proposal for OpenKubes** (building blocks, reusable contracts, risks,
**GO / REVISE / DEFER**). Separate clearly: isolated lab PoC vs. a possible production feature.

**Phase 9: Teardown.** `make clean` removes everything; verify nothing is left. Link versions
and commit SHAs in the evidence.

## 9. Definition of done (acceptance criteria of OK-236)

- [ ] kind cluster + kagent + demo workloads created and removed by script; agent usable in the kagent UI.
- [ ] Agent checks periodically and repairs a broken pod/deployment under a standing mandate (HOTL), with evidence for each mutation and a revocation that demonstrably stops it.
- [ ] Ingress change executes only after explicit approval; one approved and one rejected case; rejection leaves the cluster unchanged (HITL).
- [ ] Permission loop works: insufficient rights make the agent ask; a one-time permission and a standing mandate are each demonstrated; mandates are created and revoked by an independent mechanism, never by the agent, and a revocation takes effect on the next mutation.
- [ ] Every mutation is independently authorized and verifiable: out-of-scope, expired, revoked, replayed and unapproved attempts are denied, and each executed mutation has an evidence record (mandate or approval id, what changed, executing identity, result, time) plus an independent read-back.
- [ ] Executing ServiceAccount rights verified against the API; negative tests documented.
- [ ] All spike resources cleaned up; versions/commits and evidence linked.
- [ ] Recommendation separates lab PoC from a possible production OpenKubes feature.

## 10. Alignment and out of scope

- Arash's guidance: focus on the fourth boundary, "Operational Authority". **HOTL is a research
  direction, not an approved or production-ready exception**; in the proposed OpenKubes path every
  concrete agent-initiated mutation still needs human approval. Latest note (2026-11-23):
  long-term permissions must be **narrowly scoped, revocable standing mandates, not permanent RBAC
  extensions for the agent**, and **every mutation must be independently authorized and
  verifiable**. The PoC must not establish platform mutation rights. Results feed OK-231 and later
  console governance. The test-action list is **not yet agreed with Arash**, so keep write
  permissions minimal and say so in the docs.
- OpenShell is an optional evaluation: note what it would add over RBAC, NetworkPolicy and Kyverno. No integration.
- Out of scope: kagent 1.0 / Agent Substrate, custom UI, OIDC, HA, production connection, GHCR
  publishing, changes to the private `ok-cluster` repo (propose them to Daniel instead), Jira edits.

## 11. How to work with Daniel

Stop at the two checkpoints and whenever a decision is his (model endpoint, anything touching
rights beyond the test namespace, anything outside this directory). Keep status reports short:
what ran, what passed, what is NOT PROVEN, what you need. Do not ask permission for routine steps inside this plan.
