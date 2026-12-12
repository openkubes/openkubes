# Local operator console

The local operations console observes Kubernetes, tracks incidents and connects
them to kagent repair workflows with separate operator authorization and
verification. The current model is digest-pinned Ministral 3 8B
([reporting profile](MINISTRAL-REPORTING-FIX.md)).

## Operations dashboard

- **Cluster health** reports Deployment and replica health in `kagent-lab`.
  The native collector samples every 25 seconds even with the browser closed.
  The browser receives live snapshots over an authenticated event stream. The console tracks
  workloads by Kubernetes UID and identifies rollout failures even when
  previous replicas still report Ready.
- **Active incidents** contains Pod status, Warning events and configured
  resource requests and limits. A separate read-only kagent agent analyzes
  the incident using live workload and ReplicaSet facts, Warning reasons and
  indicators extracted from bounded logs for the affected Pods. Raw logs stay
  out of the incident history and model context. Resource usage metrics
  require a separate integration.
- **Prepare HITL repair** binds the proposal to the incident's namespace,
  Deployment name and UID. Open the YAML field diff to review the exact
  change. The card explains affected configuration and rollback options.
  Use **Approve change** or **Reject change**. The verifier checks the
  approved change and the complete Deployment rollout. Two healthy
  observations close the incident. Removing or scaling a workload to zero
  ends the incident with its corresponding status.
- **Automation rules** configures the Deployment, use limit, expiry and
  rollback scope for an operator-issued mandate. Each Deployment holds at most
  one mandate; up to 10 Deployments can hold one in parallel. **Active
  mandates** lists every live mandate (Deployment, uses, expiry, rollback,
  issuer, last result) with **Select** and a per-mandate **Revoke**. The
  scheduled check rotates reports across the mandated Deployments. The executor
  independently handles due repairs and enforces each mandate's limits. An
  uncertain outcome blocks automation only for its own Deployment. **Pause automation & revoke**
  withdraws authority before suspending the scheduler. Kubernetes executes
  HOTL under the existing separate executor identity. The history reports
  decisions, refusals and observed outcomes using the executor ledger.
  A failed or uncertain submission blocks further automated mutations.
  Review that incident through HITL.
- Deployments labeled as managed by Helm, Argo CD or Flux are routed to the
  source repository. The backend refuses direct changes to those workloads.
  Review and apply the source change through the established GitOps workflow.

The current policy is intentionally scoped to the owned local lab and the
`kagent-lab` namespace. It supports up to 10 parallel HOTL mandates (one per
Deployment) and one pending operator-managed HITL request. Incident polling runs with the host console.
The scheduler and both mutation ledgers run in Kubernetes. Read-only diagnosis
has a dedicated MCP credential that cannot invoke mutation tools.

## Connect

Start the already installed owned lab console with `make local-resume`. It listens
only on **http://127.0.0.1:8086** (or the configured `UI_PORT`). Run
`make local-open` to open the private, reusable link in your default browser.
For another browser, copy `.runtime/operator-ui/connect.url` and paste its
contents into the address bar once.
If the native first-run wizard appears, choose **Skip wizard**; the lab agents already exist.
Connecting creates no approval or mandate. The browser remembers the connection
for 30 days. Reopen the plain URL after restarting the console. Keep the
connection link private.

The native kagent surface is embedded from a separate `localhost` port. Use the
parent's `127.0.0.1` address: cookies are not isolated by port, so the two surfaces
intentionally also use different hostnames. After connecting, the following demo
steps need no terminal. The existing CLI runbooks remain available for operators.

## Reconcile a blocked operation

1. Under **Operations → Reconciliation**, select the `UNKNOWN` or `UNVERIFIED`
   operation and choose **Collect signed evidence**.
2. Compare **Before**, **Intended** and **Actual**. Check the witness and
   observation time, choose a classification and record the basis for it in
   the operator note. Collect a fresh observation if the evidence expires.
3. Choose **Review acknowledgement**, verify the operation and classification,
   check the confirmation box and choose **Record acknowledgement**.

The receipt identifies the reviewed operation. A completed acknowledgement
clears its block. The original execution stays closed and a suspended HOTL
mandate stays suspended. Any further workload change needs fresh authority.

## HITL: approve or reject

**Resource inspection** in Operations reads a named ReplicaSet, DaemonSet,
Service, or Ingress in `kagent-lab`. ReplicaSet evidence identifies its
Deployment owner when present. DaemonSet evidence reports node scheduling and
owned Pods. Service evidence counts EndpointSlice entries for the matching
Service UID. Ingress evidence lists configured routes and backends. These
observations describe Kubernetes state and do not attest to traffic delivery.

The lab permits backend review on `lab-ingress` and `lab-canary-ingress`
between the two configured ClusterIP Services. Each route has a separate
policy rule, and the writer's Role names only those two Ingresses. Inspection
of ReplicaSets, DaemonSets, and Services is read-only. Use the owning
Deployment for changes to a Deployment-managed ReplicaSet.

After a policy update, proposals and HOTL mandates issued under the previous
policy digest can no longer authorize changes. Review and issue new authority
for operations that should continue.

1. In **HITL approvals**, describe the task under **Request or describe a problem**
   and choose **Ask kagent**. For example, enter “Inspect my-live-demo and propose
   increasing it to three replicas” or “Diagnose the stalled rollout of
   my-live-demo and propose restoring a healthy revision.” Kagent can inspect the
   workload and propose scaling, a container image change, or a rollout restore.
   The existing scale and Ingress shortcuts are under **Demo shortcuts**.
2. Review the target, before/after values and effect. **Change details** explains the checks.
   **Raw audit data** shows the patch, proposal ID and digest. Click **Approve change** or **Reject change**
   once. The console records the independent decision before answering the
   matching native kagent tool confirmation.
3. Choose **Verify independent before / after** to correlate the proposal,
   authorization events and the separate verifier observation. The executor's
   `APPLIED_NOT_VERIFIED` status remains the API acknowledgement.

An approval is bound to the exact proposal, single-use and valid for 120
seconds. Rejection is final. A missing, changed or expired native call cannot
be approved in this view. If delivery is unconfirmed, refresh the current
state and use the independent proof when available. The console does not retry
an uncertain delivery.

If Kyverno refuses an approved replica change, the card displays the admission
reason. For a lab `NamespacedValidatingPolicy` labeled
`openkubes.io/replica-cap-remediation=true`, it can also offer **Copy Kyverno
policy command**. The policy must enforce a single replica cap and match
only updates to the reviewed Deployment name and UID in `kagent-lab`. The
command checks the lab cluster UID and the policy UID and resource version.
It raises the cap to the reviewed replica count and updates its explanation.
Run it with policy-maintainer permissions after review, then prepare a fresh
HITL proposal. Other denials display their original reason. GitOps-managed
policies are handled through their source.

## HOTL: repair a selected deployment

Open **HOTL repair** and choose a Deployment in `kagent-lab`. The console lists
the namespace deployments and shows why an ineligible target cannot be enrolled.
For a new target, start with a healthy rollout of at least two replicas, a
stateless Pod template with at most disposable emptyDir data, and a
same-name PodDisruptionBudget that matches the Deployment's `matchLabels`
and preserves at least one healthy peer. A Deployment managed by an HPA
requires a different operating contract.

**Set up disruption protection** creates the matching PodDisruptionBudget
with `minAvailable: "1%"`. Kubernetes calculates this minimum from the
Deployment's desired scale during a rollout with surge and rounds up, so the
budget requires at least one healthy Pod. The button also appears during an
observed mixed-revision rollout with at least one Ready replica. Review the
exact Deployment before creating the budget, then use a separate HITL proposal
to restore a healthy revision. A Deployment with zero Ready replicas needs
diagnosis first. Review existing integer-valued budgets separately before
granting rollback authority.

1. Choose **1–10 uses** and an expiry up to **1 hour**. Click **Review & grant
   mandate** and read the selected scope. The 60-second minimum interval is
   fixed. The recorded mandate pins the exact Deployment UID, workload spec
   and disruption budget. Approving a different target supersedes the mandate.
   Select **Allow rollback to the currently healthy configuration** before
   granting if kagent should also be able to restore that exact Pod template
   after a failed rollout. This option applies to the new mandate.
2. Click **Start periodic checks**. Use kubectl or the workload's own controls
   to break one Pod. Kagent inspects the live state and can propose evicting
   one Pod that is unready with exit 23,
   a crash loop, an OOM termination, or persistent failed readiness. All other
   replicas must be Ready. The executor checks before each mutation and the
   independent verifier must observe the replacement Ready with the same
   healthy Pod UIDs. **Inject fixture fault** is available for compatible workloads
   with the disposable marker.
   For a failed rollout, kagent continues in the same check when the executor
   finds exactly one eligible healthy revision matching the mandate. The
   executor validates and records the proposal, checks live state and authority
   again before submitting it, and obtains an independent readback. A denied
   or uncertain mutation ends the check. **Investigate with HITL** opens
   a free-text request for an operator-reviewed proposal when the live state
   no longer matches an eligible mandate.
3. Use **Verify current repair**. Check **VERIFIED** and the ready count. The
   model's prose is separate from the independent evidence.
4. Choose **Revoke & stop**, break another Pod, choose **Run one fixed check**
   and then **Verify revocation**. Expect `MANDATE_REVOKED_OR_STOPPED`, the same
   affected Pod and the same use count.

A Pod replacement keeps the Deployment spec and replica count. Rollback
restores the previous Pod template with the current replica count intact.
Replica-count and PDB changes invalidate the pinned scope. To enroll a workload
under its new configuration, wait for a healthy baseline and issue a new mandate.

### Create your own workload and test both workflows

Use the lab kubeconfig. The example starts with two replicas, no disruption
budget and a readiness probe that reads a file from a disposable volume.
You can choose a different Deployment name by changing the name and both
`app` labels in the manifest.

```sh
labctl() {
  kubectl --kubeconfig .runtime/kubeconfig --context kind-ok-hitl-hotl-lab \
    -n kagent-lab "$@"
}
labctl create -f examples/self-service-deployment.yaml
labctl rollout status deployment/my-live-demo --timeout=120s
```

In **HITL approvals**, ask kagent to scale `my-live-demo` to three replicas
and review **Approve change**. Verify the change and wait for
three Ready Pods. Switch to **HOTL repair** and select the same Deployment.
If the budget is missing, use **Set up disruption protection** to create and
review a matching policy that preserves at least one healthy Pod. Once the
observation reports a healthy baseline, record the mandate and start scheduled
checks. Then create a Pod-local fault yourself:

```sh
pod=$(labctl get pods -l app=my-live-demo -o jsonpath='{.items[0].metadata.name}')
labctl exec "$pod" -c app -- touch /state/unready
labctl get pods -l app=my-live-demo -w
```

The readiness failure must be observed for at least 30 seconds before a
periodic check treats it as persistent. Expect one replacement, two preserved
healthy Pods and three Ready replicas after the repair. For a stalled rollout,
use the optional rollback scope if it was granted while the original rollout
was healthy. Otherwise use **Investigate with HITL** to request a proposal.

### Prepared live demo

`make demo-workloads` creates three HOTL-ready Deployments (`hotl-cart`,
`hotl-search`, `hotl-orders`) with disruption budgets and the disposable fault
marker that **Inject fixture fault** requires, plus three HITL baselines that
`make demo-break-hitl` breaks (missing image tag, crash on start, never Ready).
Grant a mandate on several `hotl-*` Deployments, start periodic checks, then
inject a fault on each: the scheduled checks repair them one per minute. Running
`make demo-workloads` again resets all six.

The local test deployment `demo-web-ops` has three replicas and a workload-local
fault marker. Choose it, grant the mandate, and start scheduled checks. In a
second terminal in the lab directory:

```sh
labctl() {
  kubectl --kubeconfig .runtime/kubeconfig --context kind-ok-hitl-hotl-lab \
    -n kagent-lab "$@"
}
labctl get pods -l app=demo-web-ops
pod=$(labctl get pods -l app=demo-web-ops -o jsonpath='{.items[0].metadata.name}')
labctl exec "$pod" -c worker -- touch /lab/fault
labctl get pods -l app=demo-web-ops -w
```

The marker lives in the Pod's emptyDir and makes the worker exit with code 42.
The next scheduled check should replace that Pod and preserve the other two.
For the revocation demo, run the same commands again after **Revoke & stop**,
then use the single check and the independent proof. To restore the test
workload after that denied run, delete only the faulty demo Pod from the
terminal. The Deployment controller starts a fresh instance.

## Authorization boundary

The host process retains the private executor/operator keys. The browser receives
an opaque HttpOnly, SameSite=Strict, host-only session cookie and a per-session
CSRF token. The reusable connection key travels in a URL fragment and is cleared
from the address bar. A separate signed, HttpOnly cookie allows the same browser
to obtain a fresh 30-minute session after reloading or restarting the console.
The cookie is scoped to the connection endpoint, and the per-installation key
is stored under the private runtime directory. The local browser credential
lasts 30 days. Keep the loopback console private to the lab host.

The server enforces the fixed Host, exact parent Origin, JSON content type,
CSRF, session lifetime and a typed action allowlist with duplicate/unknown fields
rejected. No CORS access is enabled. The native iframe cannot read the parent
session, CSRF token or controls. Parent rendering uses text nodes for proposal,
reason and result data; it does not render agent-provided HTML. Agent network
isolation remains in force.

The native backend serializes operator actions and uses the dedicated lab
kubeconfig and recorded `kube-system` UID. It collects workload evidence as the
existing read-only observer. Native loopback tunnels connect to the kagent task
API and the separate executor and witness endpoints. Operator input stays
typed data. The executor independently checks approvals and mandates and the
witness independently verifies effects. The signed witness verdict and a fresh
independent readback support the HITL success proof.

`GET /api/events` streams full snapshots to an authenticated, same-origin
`EventSource`. A reconnect receives the latest snapshot. Action requests retain
their CSRF header and review checks. Stopping the console drains active requests
and attempts durable HOTL revocation. Mandate expiry bounds authority if host
failure interrupts revocation.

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

## Live acceptance in the local lab

The December 8 operations acceptance used separate disposable Deployments.

| Workflow | Injected failure | Verified result |
| --- | --- | --- |
| HOTL | One of two Pods of `ops-hotl-e2e` failed readiness. | The scheduler triggered kagent under a one-use mandate. The independent repair verifier observed a new Ready Pod, the original healthy peer and two Ready replicas. The test mandate was revoked. |
| HITL | A new revision of `ops-hitl-e2e` had a failing readiness probe. | The incident-bound Agent proposed the previous healthy revision. A first approval failed closed after a resource-version change. A fresh independently approved proposal restored the original probe, with two updated, Ready replicas verified. |

The local receipts are under `.runtime/ops-live-evidence/`. The dashboard
also retains the two recovered incidents and the source ledgers identify
their corresponding approval and repair operations.
