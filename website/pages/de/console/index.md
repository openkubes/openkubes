# OpenKubes Console

<span id="ok-console"></span>

**See it. Learn it. Deploy it.**

Prüfen Sie die Bereitschaft Ihrer Cluster, verfolgen Sie die Verbindung eines Workloads zu seinem Speicher und sehen Sie Zugriffsentscheidungen ein. Auch nach der Anbindung an die Console behalten Sie die Kontrolle über den Lebenszyklus Ihrer Kubernetes-Cluster.

<a class="md-button md-button--primary" href="#installer-option">Lokal ausprobieren</a>
<a class="md-button" href="https://trainer.openkubes.org/">Operator Trainer</a>

<span id="ok-konsole"></span>
<span id="entdecken-sie-die-vorschau-der-konsole"></span>
<span id="rundgang-durch-die-console"></span>

## Rundgang

<figure>
  <video controls playsinline muted preload="none" width="1248" height="934" style="width:100%;height:auto" poster="/assets/images/console/openkubes-console-v1.2.5.png" aria-label="Rundgang durch die OpenKubes Console v1.2.5">
    <source src="/assets/videos/openkubes-console-v1.2.5.mp4" type="video/mp4">
  </video>
  <figcaption>Console v1.2.5 in 30 Sekunden · ohne Ton · <a href="/assets/videos/openkubes-console-v1.2.5.mp4">MP4 öffnen</a> · <a href="/assets/images/console/openkubes-console-v1.2.5.png">Standbild ansehen</a></figcaption>
</figure>

**Flotte und Infrastruktur.** Vergleichen Sie die Bereitschaft und die verfügbaren Ressourcen Ihrer Cluster. Im Video ist die optionale, schreibgeschützte VM-Übersicht aktiviert. Standardmäßig ist sie ausgeblendet.

**Ressourcen und Zustand.** Durchsuchen Sie Workloads und Ereignisse im Resource Explorer. Die Resource Map zeigt Beziehungen, die in Kubernetes-Objekten definiert sind. Unter Observability prüfen Sie den Zustand der Workloads, unter Security Posture die beobachteten Sicherheitsindikatoren.

**Nachweise und Audit.** Prüfen Sie Beobachtungen, protokollierte Ergebnisse und Zugriffsentscheidungen mit Quelle und Zeitstempel.

### App Catalog M2 · Preview

Mit dem optionalen App Catalog prüfen Sie Änderungen vorab und können unterstützte, in Git definierte Anwendungen installieren, aktualisieren oder deinstallieren. Dafür benötigen Sie Native Access und eigene Kubernetes-Berechtigungen auf dem Zielcluster. Die Administration der Console allein gewährt keine Berechtigung zur Bereitstellung.

[Beispielkatalog](https://github.com/openkubes/ok-console/tree/main/examples/app-catalog-reference/) · [Funktionsumfang und Einschränkungen](https://github.com/openkubes/ok-console/releases/tag/console-v1.2.5)

## Einstieg

Öffnen Sie den [OpenKubes Operator Trainer](https://trainer.openkubes.org/) und wählen Sie **Lektion 10.1**. Die Anleitung zur Installation, zur ersten Anmeldung und zur Bereitstellung mit Helm ist auf Deutsch und Englisch verfügbar.

## Installation

Wählen Sie einen der beiden Wege. Beide funktionieren unabhängig von BYOH.

<span id="lokale-kind-installation"></span>
<span id="voraussetzungen"></span>
<span id="alternative-mit-installer"></span>
<span id="installer-option"></span>

### One-Line Installer · lokaler Rechner

Starten Sie Docker unter macOS oder Linux. Stellen Sie sicher, dass kind, Helm und kubectl verfügbar sind. [Prüfen Sie das Skript](https://get.openkubes.ai/ok-console) vor der Ausführung.

```sh
curl -fsSL https://get.openkubes.ai/ok-console | sh
```

Das Skript erstellt den kind-Cluster `ok-console` mit eigener kubeconfig oder verwendet den vorhandenen Cluster dieses Namens. Ein erneuter Aufruf kann die Installation aktualisieren.

### Helm · vorhandener Kubernetes-Cluster

Prüfen Sie vor der Neuinstallation den aktuellen kubectl-Kontext. Für die mitgelieferte PostgreSQL-Datenbank benötigen Sie eine Standard-StorageClass.

```sh
helm install ok-console oci://ghcr.io/openkubes/charts/ok-console \
  --version 1.2.5 \
  --namespace openkubes --create-namespace \
  --wait --timeout 10m
```

[Helm-Konfiguration](https://github.com/openkubes/ok-console/tree/main/deploy/helm/openkubes-console) · [GitHub](https://github.com/openkubes/ok-console) · [Releases](https://github.com/openkubes/ok-console/releases)

<span id="fuhren-sie-den-vollstandigen-lokalen-beweis-aus"></span>
<span id="lokale-verifikation-ausfuhren"></span>
<span id="halten-sie-den-cluster-fur-visuelle-inspektion"></span>
<span id="cluster-zur-ansicht-behalten"></span>
<span id="was-das-beweist-und-was-es-nicht-tut"></span>
<span id="umfang-der-lokalen-verifikation"></span>

Für Mitwirkende · [Lokale Verifikation](https://github.com/openkubes/ok-console/tree/main/docs/evidence/ok-169) · [Diagnose](https://github.com/openkubes/ok-console/tree/main/docs/evidence/ok-200)

**Open Source. Contracts First. Human Controlled.**
