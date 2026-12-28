# OpenKubes Console

<span id="ok-console"></span>

**See it. Learn it. Deploy it.**

Check fleet readiness, trace a workload to its storage and review access decisions in one web interface. Connect existing Kubernetes clusters while retaining control of their lifecycle.

<a class="md-button md-button--primary" href="#installer-option">Try locally</a>
<a class="md-button" href="https://trainer.openkubes.org/">Operator Trainer</a>

<span id="explore-the-console-preview"></span>
<span id="console-walkthrough"></span>

## See it

<figure>
  <video controls playsinline muted preload="none" width="1248" height="934" style="width:100%;height:auto" poster="/assets/images/console/openkubes-console-v1.2.5.png" aria-label="OpenKubes Console v1.2.5 walkthrough">
    <source src="/assets/videos/openkubes-console-v1.2.5.mp4" type="video/mp4">
  </video>
  <figcaption>Console v1.2.5 in 30 seconds · silent video · <a href="/assets/videos/openkubes-console-v1.2.5.mp4">Open MP4</a> · <a href="/assets/images/console/openkubes-console-v1.2.5.png">View still image</a></figcaption>
</figure>

**Fleet and infrastructure.** Compare cluster readiness and resource availability. The walkthrough includes optional read-only VM inventory. VM visibility defaults to off.

**Resources and health.** Browse workloads and events in Resource Explorer. Resource Map shows relationships declared in Kubernetes objects. Use Observability to check workload health and Security Posture to review observed indicators.

**Evidence and audit.** Review observations, recorded outcomes and access decisions with their sources and timestamps.

### App Catalog M2 · Preview

Enable the optional App Catalog to preview changes and install, upgrade or uninstall supported applications defined in Git. Operations require Native Access and your own Kubernetes permissions on the target. Console administration alone grants no deployment rights.

[Reference catalog](https://github.com/openkubes/ok-console/tree/main/examples/app-catalog-reference/) · [Release scope and limitations](https://github.com/openkubes/ok-console/releases/tag/console-v1.2.5)

## Learn it

Open the [OpenKubes Operator Trainer](https://trainer.openkubes.org/) and choose **Lesson 10.1** for guided installation, first sign-in and Helm deployment in English or German.

## Deploy it

Choose one path. Both work independently of BYOH.

<span id="local-kind-installation"></span>
<span id="prerequisites"></span>
<span id="installer-option"></span>

### One-Line Installer · local workstation

On macOS or Linux, start Docker and make sure kind, Helm and kubectl are available. [Review the installer](https://get.openkubes.ai/ok-console) before running it.

```sh
curl -fsSL https://get.openkubes.ai/ok-console | sh
```

The installer creates or reuses the kind cluster `ok-console` with its own kubeconfig. Running it again can upgrade that installation.

### Helm · existing Kubernetes cluster

For a fresh installation, check your current kubectl context first. Bundled PostgreSQL requires a default StorageClass.

```sh
helm install ok-console oci://ghcr.io/openkubes/charts/ok-console \
  --version 1.2.5 \
  --namespace openkubes --create-namespace \
  --wait --timeout 10m
```

[Helm configuration](https://github.com/openkubes/ok-console/tree/main/deploy/helm/openkubes-console) · [GitHub](https://github.com/openkubes/ok-console) · [Releases](https://github.com/openkubes/ok-console/releases)

<span id="run-the-complete-local-proof"></span>
<span id="keep-the-cluster-for-visual-inspection"></span>
<span id="what-this-proves-and-what-it-does-not"></span>
<span id="scope-of-the-local-verification"></span>

For contributors · [Local verification](https://github.com/openkubes/ok-console/tree/main/docs/evidence/ok-169) · [Diagnostics](https://github.com/openkubes/ok-console/tree/main/docs/evidence/ok-200)

**Open Source. Contracts First. Human Controlled.**
