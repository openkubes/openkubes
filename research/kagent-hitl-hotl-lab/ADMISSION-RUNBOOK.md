# Admission and boundary tests (Phase 7)

Use the owned disposable lab only. The agent and model receive no policy-writing
rights. Operator-admin dry-runs deliberately reach admission rather than stopping
at RBAC. Unsafe workload variants are never persisted.

## Pinned installation

Kyverno **1.20.0**, official chart **3.10.0**, archive SHA-256 and official CLI image
digest are pinned in `.env.example`. The controller image actually observed was
`reg.kyverno.io/kyverno/kyverno@sha256:9de49c5416ea536f00a205527197ac048abdf32c5a75d633cd9afff8928f359d`.
Only the admission controller runs; background, cleanup, reports and native
ValidatingAdmissionPolicy generation are disabled. Bootstrap/migration hook Jobs
and the admission controller are trusted operator infrastructure, distinct from
the nine measured model/tool/workload identities.

Use `policies.kyverno.io/v1` `NamespacedValidatingPolicy`. Kyverno 1.20 no longer
enforces the legacy policy kinds; see the official
[upgrade notes](https://kyverno.io/docs/installation/upgrading/) and
[ValidatingPolicy reference](https://kyverno.io/docs/policy-types/validating-policy/).
No existing policy engine or production cluster is upgraded by this lab.

```sh
make kyverno-charts
make admission-install     # revokes/stops first; checks official chart digest/version
make admission-debug       # private startup/image-pull evidence
make test-admission
make verify-admission-rights
make admission-cli-pull    # official digest-pinned container, no host installation
make test-admission-mutation
make hotl-observe OBSERVATION=pre-boundary-drills
# If both replicas are Ready, run make hotl-fault before the boundary drills.
make repair-boundary-drills
make repair-positive-control # repeat only after two Ready replicas; faults/repairs one
```

The first image pull took over ten minutes and exceeded Helm's wait limit.
The unchanged retry succeeded after the image arrived. Policy readiness is
`.status.conditionStatus.ready`, not a top-level `Ready` condition. The first
readiness helper timed out without exercising any policy case; it was corrected
and the complete suite was actually rerun.

## What the real dry-runs prove

`test-admission` reads the actual `repair-once` Deployment and sends update
requests with `--dry-run=server`. Two positive cases retain approved intent.
Twenty-two negative variants cover identity switching, automatic API token
mounting, Secret volume/projection/env/envFrom/image-pull references, explicit
token projections, hostPath/hostNetwork/hostPID/hostIPC, privileged regular/init
containers, added capabilities, root UID, privilege escalation, writable root
filesystem and image/command/argument changes, including unapproved init-container
addition. The intent comparison covers regular, init and ephemeral containers.

Each negative must name both the actual Kyverno webhook/policy and the intended
`OK236 ...` validation message. A generic RBAC refusal, API input error or
Pod Security warning does not pass that assertion. A third positive control is
a foreign-namespace operator create **dry-run**, showing the workload policy's
namespace scope; a GET verifies that object was not persisted. This does not
grant the agent any foreign-namespace rights.

The final independent observations must preserve desired spec/generation,
Deployment/PDB identity and Pod UID/owner sets. Background status/resourceVersion
churn is distinguished from desired-state mutation. The measured suite passed
25 cases. These are Deployment update tests; they do not establish exhaustive
coverage of every controller or Pod subresource. Pod replacement by a compliant
ReplicaSet was separately exercised by the final authorized repair control.

## Deliberate red/green without weakening the active policy

The official CLI runs with no network, no kubeconfig, read-only mounts/root and
dropped capabilities. It evaluates an exported copy of the exact namespaced
policy against a compliant workload and a forbidden Secret reference. Then a
private local copy replaces just the Secret guard expression with `true`.
The negative assertion must fail on that mutant. The original policy must deny
the same object again. The active cluster policy is never modified for this drill.

Require exactly one evaluated policy and nonzero pass/fail counts. The initial
`.json` policy filenames were silently skipped by the CLI loader, producing
zero evaluations and exit 0; this was rejected as evidence. JSON is valid YAML,
so the same content now uses `.yaml` filenames. The pinned
[CLI loader source](https://github.com/kyverno/kyverno/blob/v1.20.0/cmd/cli/kubectl-kyverno/policy/load.go)
only reads YAML filenames on that path. No rule, scope or API kind was relaxed
to obtain the final result.

## Direct executor and identity checks

`repair-boundary-drills` requires a suspended scheduler and no running repair
Jobs. It issues only three finite operator test grants: a 120-second single-use
scope grant, a one-second expiry grant, and a 120-second single-use positive
control. No automatic renewal is installed. It measures:

- HITL client credential to repair MCP and repair client credential to private
  admin listener: both 401, even through operator port-forwards.
- Foreign namespace/name, wrong digest, unknown operation ID, forged namespace
  argument, unsupported critical tool and durable replay: denied while the scope
  grant is still valid and unused.
- Stop after proposal but before execution; actual wall-clock expiry: denied.
- Independent state and authorized-intent count unchanged across the negatives.
- One compliant, independently verified replacement with Kyverno active, then
  revocation of every grant and suspension of future checks.

`verify-admission-rights` measures 684 additional policy/CRD denials for nine
identities and repeats the 743 repair / 333 HITL scope checks. It does not mistake
the trusted controller/install identities for model identities. Grant/revoke
changes durable authorization records; the narrow static executor Role is only
the outer limit.

The Go suite covers revocation during a preparing live read, expiry during
fsync, uncertain API outcomes and restart blocking with deterministic injection.
Those interleavings are unit tests. A live crash during submission, HA,
tamper-proof evidence, complete ephemeral-container testing and production
availability remain **NOT PROVEN**. Current results and model failures are in
[STATUS.md](STATUS.md).
