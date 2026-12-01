# OK-234 local kind verification

## Teardown reproduction

On 2026-11-30, the original workspace uninstall at OpenKubes
`7261c14790589d7e50bd3c0c48146cdf2a10c0c7` was run after installing the capability on a fresh
disposable kind cluster. The command sequence below was run from the capability directory.

```bash
export KUBECONFIG=/tmp/ok234-reproduction.kubeconfig
export TARGET_CONTEXT=kind-ok175-preflight
kind create cluster --name ok175-preflight --kubeconfig "$KUBECONFIG" \
  --image kindest/node:v1.34.11 --wait 120s
export OK175_TARGET_UID_SHA256="$(kubectl get namespace kube-system \
  -o jsonpath='{.metadata.uid}' | shasum -a 256 | cut -d ' ' -f 1)"
make live-install
make live-uninstall
```

Helm removed Crossplane. The CRD deletion then timed out after 600 seconds.

| Remaining CRD | Terminating reason | Remaining object | Finalizer |
| --- | --- | --- | --- |
| `providerrevisions.pkg.crossplane.io` | `InstanceDeletionInProgress` | `provider-kubernetes-183133c96a30` | `revision.pkg.crossplane.io` |
| `functionrevisions.pkg.crossplane.io` | `InstanceDeletionInProgress` | `function-auto-ready-d5bb310c3bb7` | `revision.pkg.crossplane.io` |
| `locks.pkg.crossplane.io` | `InstanceDeletionInProgress` | `lock` | `lock.pkg.crossplane.io` |

On a second fresh cluster, the updated uninstall waited for the package revisions and lock
before calling Helm. It removed 21 remaining Crossplane CRDs. A second invocation succeeded
and removed zero CRDs. `kubectl get crd` returned no resources before kind removed that cluster.

## Quickstart configuration

The verified environment was Docker Desktop on macOS arm64 with Docker Engine 29.9.3, kind
v0.33.0, Kubernetes v1.34.11, kubectl v1.36.2, Helm 4.2.3, Crossplane 2.3.3 and OpenCode 1.18.33.
Ollama 0.40.19 served `qwen3-vl:8b-instruct` through the temporary
`ok234-quickstart-qwen:16k` alias. Ollama reported a loaded context of 16,384 tokens.

Create the alias and Python environment with the [local quickstart](../README.md#local-kind-quickstart).
Run the verification from the capability directory.

```bash
export KIND_WORKSPACE_MODEL=ok234-quickstart-qwen:16k
export KIND_WORKSPACE_OUT="$(mktemp -d)/run"
set -o pipefail
make kind-quickstart 2>&1 | tee "${KIND_WORKSPACE_OUT}.log"
```

The command records the target identity, implementation file hashes, imported image digests
and the patch hash in `result.json`. OpenCode tool events and the exported Git patch are saved
in the same output directory.

Two complete runs on fresh clusters verified a clean checkout at
`375ba7dfb4f4b49bdbd7a82c567873a59a59d37d`. The initial fixture test returned 1.
OpenCode's edit command and its `sh verify.sh` command both returned 0, and the independent
test returned 0. The exported patch changed one line in `README.md` and had SHA-256
`069559d43792514ad3e01d3a962955bcd41694569686f2d03a2eab7e0a7fec07`.
The runs produced identical patches. The patch applied cleanly to the untouched fixture,
and that copy passed `verify.sh`. In both runs, the workspace, fixture Namespace, provider
Objects, profile, and PV were gone before uninstall removed 21 remaining Crossplane CRDs
and the runner deleted the kind node. The temporary Ollama alias was removed after the
final run.

## Persistent workspace commands

- `make kind-up` created the local cluster and exited with the workspace Ready, the Deployment
  at 1/1 available replicas, and the 1 GiB `local-path` PVC Bound. A separate exec confirmed
  OpenCode 1.18.33 in the running container.
- The `kind-down` teardown path was exercised on a separately named disposable cluster. It
  removed the workspace and PV, cleared package finalizers before stopping Crossplane, removed
  21 Crossplane CRDs, then deleted the kind node and emptied the managed state directory.
  A repeat invocation reported the cluster already absent. The Make target also refused a
  missing ownership state directory while the active workspace was Ready.

Offline checks passed with `make live-selftest xrd-check admission-cel-check audit-doc-check`.

## Isolation boundaries

| Control | Observation |
| --- | --- |
| Workspace identity and RBAC | The `workspace` ServiceAccount had no mounted token. Sampled requests to get Secrets and list Namespaces returned `no`. |
| NetworkPolicy | In the final run, the workspace timed out reaching the Kubernetes API Service (curl exit 28). The fixture outside the workspace policy reached the same endpoint and received HTTP 403. Git checkout and configured inference were reachable with kindnet `v20260820-69b56db7`. |
| Resource requests and limits | ResourceQuota and LimitRange were present. The 1 GiB PVC bound to `local-path`. The quickstart did not rerun CPU throttling or memory pressure probes. |
| Persistent byte capacity | The local-path profile declares `runtimeEnforced: false`. The earlier kind spike recorded a 1.25 GiB write to a 1 GiB claim. The quickstart does not repeat that overfill probe. [Spike evidence](https://kubernauts.atlassian.net/browse/OK-234?focusedCommentId=15504) |
| XFS and idmapped mounts | The workspace used `hostUsers: true`. XFS project quotas and idmapped PVC mounts were outside this verification. |

The result applies to a disposable local developer cluster.
