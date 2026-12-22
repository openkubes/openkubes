# OK Console

Use the OpenKubes Platform Console to see Kubernetes fleets, inspect workloads
and audit evidence, and rehearse guarded operations.
[Console repository](https://github.com/openkubes/ok-console)

<span id="explore-the-console-preview"></span>

## Console walkthrough

Explore development views of clusters, virtual machines, workloads, and audit
evidence. Production acceptance is assessed separately.

<details class="ok-console-tour" open>
  <summary>Show or hide the walkthrough</summary>
  <figure>
    <picture>
      <source media="(prefers-reduced-motion: no-preference)" srcset="/assets/images/console/openkubes-console-tour.gif">
      <img src="/assets/images/console/openkubes-console-tour-still.png" width="1249" height="911" alt="OpenKubes Console development preview. The fleet overview shows cluster health and lifecycle states.">
    </picture>
    <figcaption><a href="/assets/images/console/openkubes-console-tour-still.png">Open the fleet overview as a still image</a></figcaption>
  </figure>
</details>

## Local Kind installation

Use [Kind](https://kind.sigs.k8s.io/) to try the Console with fixture data in a
disposable Kubernetes cluster on your workstation.

### Prerequisites

- Docker, Kind, and kubectl
- Bash 4.4 or newer
- Node.js 20 or newer and pnpm 9 or newer

Check the installed tools.

```bash
docker --version
kind version
kubectl version --client
bash --version
node --version
pnpm --version
```

### Run the complete local proof

```bash
git clone https://github.com/openkubes/ok-console.git
cd ok-console
pnpm install
pnpm verify:kind
```

The verifier builds the current revision, loads it into the
`ok-console-ok169` cluster, and checks the rollout, runtime settings, health
endpoints, and Console routes. It creates its own cluster and removes it when
the check finishes. An existing cluster with that name stops the check before
any changes are made.

### Keep the cluster for visual inspection

```bash
OK_CONSOLE_KEEP_CLUSTER=true pnpm verify:kind
kubectl --context kind-ok-console-ok169 \
  --namespace openkubes-console \
  port-forward service/ok-console 8787:8787
```

Open [http://127.0.0.1:8787](http://127.0.0.1:8787). When you finish, stop the
port forward and delete the test cluster.

```bash
kind delete cluster --name ok-console-ok169
```

<span id="what-this-proves-and-what-it-does-not"></span>

### Scope of the local verification

The check covers the local image, a non-root runtime with a read-only
filesystem, Kubernetes probes, port forwarding to the current Pod, and
Console routes. It uses deterministic fixtures and prototype authentication.

For production deployment requirements, including reviewed overlays, secrets,
network policy, identity, and release evidence, see the
[Kubernetes deployment runbook](https://github.com/openkubes/ok-console/blob/main/deploy/kubernetes/README.md).
The source repository also documents the
[local Kind verification](https://github.com/openkubes/ok-console/tree/main/docs/evidence/ok-169)
and [verification diagnostics](https://github.com/openkubes/ok-console/tree/main/docs/evidence/ok-200).

### Installer option

The [Console installer](https://get.openkubes.ai) offers another local
evaluation path. Review its prerequisites and inspect the script before running it.
