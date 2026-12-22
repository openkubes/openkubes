<span id="ok-konsole"></span>

# OK Console

Die OpenKubes Platform Console bietet einen Überblick über Kubernetes-Flotten.
Sie können Workloads und Audit-Nachweise einsehen und abgesicherte
Betriebsabläufe erproben. [Console-Repository (EN)](https://github.com/openkubes/ok-console)

<span id="entdecken-sie-die-vorschau-der-konsole"></span>

## Rundgang durch die Console

Der Rundgang zeigt Entwicklungsansichten für Cluster, virtuelle Maschinen,
Workloads und Audit-Nachweise. Die Freigabe für den Produktivbetrieb erfolgt
separat.

<details class="ok-console-tour" open>
  <summary>Rundgang ein- oder ausblenden</summary>
  <figure>
    <picture>
      <source media="(prefers-reduced-motion: no-preference)" srcset="/assets/images/console/openkubes-console-tour.gif">
      <img src="/assets/images/console/openkubes-console-tour-still.png" width="1249" height="911" alt="Entwicklungsvorschau der OpenKubes Console. Die Flottenübersicht zeigt den Zustand und die Lebenszyklusphase der Cluster.">
    </picture>
    <figcaption><a href="/assets/images/console/openkubes-console-tour-still.png">Flottenübersicht als Standbild öffnen</a></figcaption>
  </figure>
</details>

## Lokale Kind-Installation

Mit [Kind](https://kind.sigs.k8s.io/) können Sie die Console mit Testdaten in einem
temporären Kubernetes-Cluster auf Ihrem Rechner erproben.

### Voraussetzungen

- Docker, Kind und kubectl
- Bash ab Version 4.4
- Node.js ab Version 20 und pnpm ab Version 9

Prüfen Sie die installierten Werkzeuge.

```bash
docker --version
kind version
kubectl version --client
bash --version
node --version
pnpm --version
```

<span id="fuhren-sie-den-vollstandigen-lokalen-beweis-aus"></span>

### Lokale Verifikation ausführen

```bash
git clone https://github.com/openkubes/ok-console.git
cd ok-console
pnpm install
pnpm verify:kind
```

Die Prüfung baut den aktuellen Stand, lädt das Image in den Cluster
`ok-console-ok169` und prüft den Rollout, die Laufzeiteinstellungen, die
Health-Endpunkte und die Console-Routen. Sie erstellt einen eigenen
Testcluster und entfernt ihn nach Abschluss. Falls bereits ein Cluster mit
diesem Namen existiert, bricht die Prüfung vor jeder Änderung ab.

<span id="halten-sie-den-cluster-fur-visuelle-inspektion"></span>

### Cluster zur Ansicht behalten

```bash
OK_CONSOLE_KEEP_CLUSTER=true pnpm verify:kind
kubectl --context kind-ok-console-ok169 \
  --namespace openkubes-console \
  port-forward service/ok-console 8787:8787
```

Öffnen Sie [http://127.0.0.1:8787](http://127.0.0.1:8787). Beenden Sie danach
die Portweiterleitung und löschen Sie den Testcluster.

```bash
kind delete cluster --name ok-console-ok169
```

<span id="was-das-beweist-und-was-es-nicht-tut"></span>

### Umfang der lokalen Verifikation

Die Prüfung umfasst das lokale Image, die Ausführung ohne Root-Rechte, das
schreibgeschützte Dateisystem, die Kubernetes-Probes, die Portweiterleitung
zum aktuellen Pod und die Console-Routen. Sie verwendet deterministische
Testdaten und eine prototypische Authentifizierung.

Das [Kubernetes-Runbook für die Bereitstellung (EN)](https://github.com/openkubes/ok-console/blob/main/deploy/kubernetes/README.md)
beschreibt die Anforderungen für den Produktivbetrieb. Dazu zählen geprüfte
Overlays, Secrets, Netzwerkrichtlinien, Identität und Freigabenachweise.
Das Repository dokumentiert außerdem die
[lokale Kind-Verifikation (EN)](https://github.com/openkubes/ok-console/tree/main/docs/evidence/ok-169)
und die [Diagnose bei der Verifikation (EN)](https://github.com/openkubes/ok-console/tree/main/docs/evidence/ok-200).

<span id="installer-option"></span>

### Alternative mit Installer

Der [Console-Installer (EN)](https://get.openkubes.ai) bietet einen weiteren
Weg zur lokalen Evaluierung. Prüfen Sie die Voraussetzungen und lesen Sie
das Skript, bevor Sie es ausführen.
