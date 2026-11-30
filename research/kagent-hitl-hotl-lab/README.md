# kagent HITL/HOTL local lab (OK-236)

An isolated research PoC. The current bootstrap installs **read-only kagent**.
HITL/HOTL execution is not implemented before the design checkpoint is approved.
See [STATUS.md](STATUS.md) for what actually ran.
The proposed write boundary is in [AUTHORIZATION-DESIGN.md](AUTHORIZATION-DESIGN.md);
Daniel approved continuing on 2026-11-30, subject to the action-level
[risk assessment](RISK-CLASSIFICATION.md). Phase 4 is in development; its write
path is not verified by the historical read-only evidence.

Run these commands from this directory:

```sh
make help
make configure             # once; refuses an existing .env
# Edit the private .env if necessary. Never put credentials in command arguments.
make preflight
make model-pull            # explicit, only if the selected Ollama model is absent
make up
make verify
make dashboard             # http://localhost:8086; foreground, Ctrl-C to stop
# Use the native UI for the first diagnosis, then an optional A2A smoke test:
make invoke-inspector
```

`make up` now also installs the Phase 2 fixtures and inspector. `make fixtures`
reapplies their initial state explicitly: `healthy`, `crashloop`, `imagepull`,
two Services and `lab-ingress`. There is no Ingress controller; later HITL drills
verify real Ingress API state, not external traffic delivery. The two Services
initially select the same healthy control.

`MODEL_HOST_URL` is used on the operator's machine. `MODEL_CLUSTER_URL` must be
reachable from a kind pod. On Docker Desktop the example uses
`host.docker.internal`. A pod connectivity failure stops installation; the
scripts never substitute another model or provider. Ollama `gpt-oss:20b`,
`num_ctx=32768`, is the selected baseline. The OpenAI-compatible configuration
path is available but **NOT PROVEN** and has not been used in this run.

On this machine Docker and localhost networking require execution outside the
Codex sandbox. If that access is unavailable, the operator must run the exact
`make preflight`, `make model-pull` (if needed), `make up` and `make verify`
commands above on the host. No output should be invented in their place.

## Isolation and lifecycle

- Only `ok-hitl-hotl-lab` / `kind-ok-hitl-hotl-lab` is allowed. The script owns
  `.runtime/kubeconfig`; it never reads or switches the default kubeconfig.
- Before each Kubernetes/Helm mutation, the script checks the current context,
  original API server, Docker container ID and kind label, and cluster UID.
  Initial cluster creation is the bootstrap exception: the name is fixed,
  existing clusters are never adopted, and the kubeconfig path is explicit.
- The bundled tool chart creates its ServiceAccount but no RBAC. A versioned
  Role grants only selected workload reads in `kagent-lab`; the inspector
  runtime identity has no workload API permissions and disables default API token
  mounting. kagent still projects an internal token with audience `kagent`.
  The controller's infrastructure identity is distinct and remains privileged
  enough to manage the kagent installation. This is not yet a complete isolation
  proof against a compromised agent runtime or controller API.
- There is no write executor, approval store, standing mandate or scheduler yet.
  `requireApproval` alone will never authorize a mutation.
- Lifecycle commands serialize through `.runtime/lifecycle.lock`. Do not edit a
  running lifecycle script. After an interrupted bootstrap, inspect the fixed
  lab container and local ownership files rather than adopting an unknown cluster
  or deleting by name alone. A stale lock requires explicit operator review.

```sh
make lint
make test-mutation         # intentionally broken guard must make the suite fail
make test                  # restored implementation must pass
make diff                  # kubectl exit 1 means differences; make reports error 2
make debug                 # private diagnostics outside Git
make clean                 # only the owned lab cluster; keeps evidence and models
```

`clean` does not delete a model from the operator's shared Ollama installation.
Raw evidence lives outside the repository; its location is recorded in the
gitignored `.runtime/evidence-dir`. Kubeconfig, Helm state, rendered values and
`.env` are ignored and created with private permissions. Only sanitized findings
belong in Git. The model cache and chart cache are not evidence of a successful
agent action.

Manifest reconciliation and `diff` both use server-side apply with field manager
`ok236-lab`, preserving controller-owned metadata. They never force conflicts.

## Versions and source provenance

- kagent/application and CRD charts: **0.9.12** from
  `oci://ghcr.io/kagent-dev/kagent/helm/`. Downloaded archives are checked against
  the SHA-256 pins in `.env.example`. The running controller reports source
  [`b459905`](https://github.com/kagent-dev/kagent/releases/tag/v0.9.12).
- Kubernetes node: **1.34.0**, pinned by the multi-architecture image digest from
  the official [kind 0.30.0 release](https://github.com/kubernetes-sigs/kind/releases/tag/v0.30.0).
  The installed kind client is recorded separately in the execution record.
- The [upstream HITL tutorial](https://kagent.dev/docs/kagent/0.x/examples/human-in-the-loop/)
  targets 0.10.x. Its claims require live checks in 0.9.12. The downloaded 0.9.12
  CRD has `spec.declarative.tools[].mcpServer.requireApproval` as a list of tool
  names. Schema presence is not proof of Approve/Reject behavior.
- [khook](https://github.com/kagent-dev/khook) is an event-trigger alternative;
  it is not installed. A CronJob invoking A2A is the candidate periodic trigger.

All future write tools remain subject to Checkpoint 1 and the unresolved
agreement on test actions with Arash. No platform or shared-cluster permission
is established by this lab.
