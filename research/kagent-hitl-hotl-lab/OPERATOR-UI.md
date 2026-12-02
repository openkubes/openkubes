# Local operator console

This research console places the native kagent conversation and independent human
controls in one browser window. It does not add a management tool to the agent.
The current model remains digest-pinned Ministral 3 8B; see
[its reporting profile](MINISTRAL-REPORTING-FIX.md).

## Connect

Start the already installed owned lab console with `make dashboard`. It listens
only on **http://127.0.0.1:8086** (or the configured `UI_PORT`). Startup writes a
private, one-time connection link to `.runtime/operator-ui/connect-*.url` and
prints that filename. Open that link and choose **Connect operator session**.
If the native first-run wizard appears, choose **Skip wizard**; the lab agents already exist.\nConnecting creates no approval or mandate. The session expires after 30 minutes;
a new server start provides a new one-time link. Keep this file private.

The native kagent surface is embedded from a separate `localhost` port. Use the
parent's `127.0.0.1` address: cookies are not isolated by port, so the two surfaces
intentionally also use different hostnames. After connecting, the following demo
steps need no terminal. The existing CLI runbooks remain available for operators.

## HITL: approve or reject

1. Choose **Prepare scale demo** or **Prepare ingress demo**. This captures an
   independent baseline and supplies a prompt based on the actual current value.
2. Copy the prompt into a new native **HITL chat** and send it. Wait for the
   native `execute_change` confirmation card, then choose **Refresh state**.
3. Under **Pending proposals**, select **Review exact proposal**. Review the
   target, before-state, patch, proposal ID and digest. Check the review box.
4. Choose **Record one-time approval**, or enter a reason and choose
   **Record rejection**. Approval is exact, single-use and valid for 120 seconds.
   An unused approval can be revoked directly from its proposal card.
5. In the native chat choose **Approve** within that expiry, or **Reject** with
   the same reason. Both gates are required for an execution. A native approval
   alone, a chat message or a HOTL mandate grants no HITL authority.
6. After completion, expand **Recent terminal decisions** and choose
   **Verify independent before / after** for this proposal. Its result binds the
   baseline, proposal, authorization events and separate verifier observation.
   `APPLIED_NOT_VERIFIED` remains the executor's recorded API result; a separate
   proof does not rewrite it to a model-invented status.

If an action is not confirmed, refresh and inspect the authoritative state before
retrying. Do not retry an uncertain mutation. An expired proposal needs a fresh
chat/proposal and a fresh baseline; a rejected proposal is final.

## HOTL: grant, repair and revoke

1. Open **Mandates & repair**. Inspect the independent current observation,
   actual Deployment desired replicas, Ready Pods, PDB health requirement,
   mandate use count and scheduler state.
2. Choose expiry (2, 5 or 10 minutes) and maximum uses (1 or 2), then
   **Review & grant mandate**. Check the exact scope and record it. The fixed
   minimum interval is 60 seconds. There is no automatic renewal.
3. Choose **Start periodic checks**. When the fixture is already faulty, the next
   scheduled check can repair it. Otherwise choose **Inject fixture fault** and
   confirm its review dialog. Fault injection requires two Ready fixture Pods.
4. Observe the current mandate operation and **Verify current repair**. A success
   requires a real `VERIFIED` receipt with independent readback under this mandate;
   a historical success from an earlier mandate does not qualify. **Open latest
   HOTL check** shows the actual native conversation for the most recent Job.
5. Choose **Revoke & stop**. Authority is durably revoked before the scheduler is
   suspended. To demonstrate enforcement, inject another fixture fault, then
   **Run one fixed check**. This creates a check, never authority. Wait for a
   `MANDATE_REVOKED_OR_STOPPED` denial and choose **Verify revocation**.
6. Leave the mandate revoked, periodic checks suspended and no active Jobs.

The only repair permission is `create pods/eviction` for an unhealthy exit-23 Pod
owned by the pinned `repair-once` Deployment in `kagent-lab`. Owner UID, approved
spec/template/PDB digests, exact target UID/resourceVersion, remaining healthy
peer, expiry, use count and interval are rechecked by the existing independent
executor. No Deployment/Ingress/RBAC/Secret or foreign namespace mutation is
covered. The test fault button is a separate human fixture operation, not an
agent permission or an expansion of the repair mandate.

## Authorization boundary

The host process retains the private executor/operator keys. The browser receives
an opaque HttpOnly, SameSite=Strict, host-only session cookie and a per-session
CSRF token. The one-time pairing secret travels in a URL fragment, is cleared
from the address bar, and is never placed in an HTTP query or a native chat.

The server enforces the fixed Host, exact parent Origin, JSON content type,
CSRF, session lifetime and a typed action allowlist with duplicate/unknown fields
rejected. No CORS access is enabled. The native iframe cannot read the parent
session, CSRF token or controls. Parent rendering uses text nodes for proposal,
reason and result data; it does not render agent-provided HTML. Agent network
isolation remains in force.

A serialized backend invokes one fixed Make target using private JSON request
files. User values never become shell command text or recursively expanded Make
variables. Existing context/ownership checks run before cluster mutations. The
original executors, RBAC, network and admission policies remain the enforcement
boundary. Stopping the console attempts durable HOTL revocation; abrupt host
failure can interrupt that attempt, so the short mandate expiry remains required.

This is local same-user operator authentication, not production identity,
multi-user authorization, OIDC or a general Kubernetes management console.
Do not forward or publish either local port. Proofs display their scope and time;
an earlier proof is not evidence that the present state is still identical.

## Measured limits

See [the December 1-2 execution record](STATUS.md#paired-local-operator-console--2026-12-01-to-2026-12-02).
The first new HOTL denial kept the correct status/counts but failed the strict
final JSON format check. A later browser denial passed it. Both originals are
retained; the checker was not relaxed. Use the independent operator records for
authority/state decisions, and treat model delivery as fallible.

The [December 2 HOTL JSON follow-up](MINISTRAL-HOTL-JSON-FIX.md) addresses that
error-specific delivery ambiguity; the older results remain references.

The [raw-generation follow-up](HOTL-RAW-JSON.md) subsequently produced pure JSON
in six new native tasks. The active HOTL final generation now uses that stricter
profile; prior fenced/failing results remain references.
