# Erste Schritte mit OpenKubes OK CLI v1.0.1

> **Community Preview:** v1.0.1 ist nicht produktionszertifiziert. Release-Artefakte sind unsigniert; verifizieren Sie die veröffentlichte SHA-256 vor der Installation.

Verwenden Sie diese Anleitung, um den `ok` CLI zu installieren, lokal zu erkunden und eine Workload-Cluster-Anfrage vorzubereiten.

![Wie OpenKubes OK CLI mit dem Management-Cluster arbeitet](ok-cli-v1.0.1-management-workflow.svg)


## Was du brauchst

- macOS (Apple Silicon oder Intel) oder Linux AMD64.
- Git, Make, Python 3 **mit PyYAML verfügbar für dasselbe `python3`, das `ok up` verwendet**, kubectl, clusterctl und Helm.
- Für die Erstellung eines Clusters: ein bereits vorbereiteter Kubernetes-Managementcluster, der den Anforderungen von **Same-Plane Talos/KubeVirt** und einem autorisierten Managementkubeconfig entspricht.

Der CLI installiert nicht** Kubernetes oder bereitet das Management-Cluster, CAPI, KubeVirt, Storage, Networking, CDI, Cert-Manager oder Talos Golden Images vor.

Das Workstation-Bundle und die Workload-Architektur sind unterschiedlich: Der CLI läuft nativ auf Apple Silicon, aber v1.0.1 bietet nur **AMD64** Workload-VMs.

### PyYAML vor `ok up` überprüfen

Führen Sie auf **macOS, Linux oder WSL2**:

```bash
python3 -c 'import yaml; print("PyYAML", yaml.__version__)'
```

Falls der Import fehlschlägt, verwenden Sie eine dedizierte Umgebung (empfohlen auf allen Plattformen):

```bash
python3 -m venv "$HOME/.local/share/ok/python-env"
env -u PYTHONPATH "$HOME/.local/share/ok/python-env/bin/python" -m pip install 'PyYAML>=6,<7'
export PATH="$HOME/.local/share/ok/python-env/bin:$PATH"
env -i HOME="$HOME" PATH="$PATH" PYTHONNOUSERSITE=1 python3 -c 'import yaml; print("PyYAML", yaml.__version__)'
```

Auf Ubuntu/Debian oder WSL2 installieren `python3-venv` mit Ihrem Distributionspaket Manager zuerst, wenn `venv` ist nicht verfügbar. Dieselben PATH beim Laufen wiederverwenden `ok up`.

** Wichtig für v1.0.1:** `ok up` startet Python mit einer eingeschränkten Umgebung, die **nicht** durch `PYTHONPATH` geht. Installieren von PyYAML über `pip --target` plus `PYTHONPATH` kann `import yaml` in Ihrem Terminal arbeiten lassen, aber trotzdem den CLI-Vorflug fehlschlagen. Verwenden Sie das Venv oben, mit seinem `bin`-Verzeichnis am Anfang von `PATH`, anstatt. Unter Linux/WSL2, ist ein distro-provided `python3-yaml`-Paket auch geeignet, wenn es für denselben Interpreter installiert wird, der vom CLI ausgewählt wurde. Verwenden Sie `--break-system-packages` nicht.

## 1. Downloaden und verifizieren

Laden Sie das passende Archiv aus dem [v1.0.1 GitHub Release](https://github.com/openkubes/ok-cluster/releases/tag/v1.0.1) herunter.

| Arbeitsplatz | Archiv | SHA-256 |
|---|---|---|
| Apple Silicon Mac | `ok-v1.0.1-darwin-arm64.tar.gz` | `28e412ea9fa6c116d85caf4650c6449030d17d8b50de9d964c6ed2ee39795d11` |
| Intel Mac | `ok-v1.0.1-darwin-amd64.tar.gz` | `3b69891825e641e1f1dc09c7102b9f8fc82205577d08713341394bb3b1cb5369` |
| Linux AMD64 | `ok-v1.0.1-linux-amd64.tar.gz` | `722c09f3307d70bb5e05a76d93dd685c9fa9918ac2c2ce69a316d3afaee7e694` |

Beispiel für Apple Silicon (Ändern Sie das Archiv und die Checksumme für Ihre Plattform):

```bash
ARCHIVE=ok-v1.0.1-darwin-arm64.tar.gz
EXPECTED=28e412ea9fa6c116d85caf4650c6449030d17d8b50de9d964c6ed2ee39795d11

printf '%s  %s\\n' "$EXPECTED" "$ARCHIVE" | shasum -a 256 -c - || exit 1

tar -xzOf "$ARCHIVE" "ok-v1.0.1-darwin-arm64/ok-cluster/scripts/install-ok.sh" > install-ok.sh
sh install-ok.sh --archive "$ARCHIVE" --sha256 "$EXPECTED" --link

ok version
```

Unter Linux `shasum -a 256 -c -` durch `sha256sum -c -` ersetzen. Der Installer überprüft das Bundle erneut und installiert es unter `~/.local/share/ok/`; der Link `ok` wird in `~/.local/bin/` platziert. Fügen Sie dieses Verzeichnis bei Bedarf zu Ihrem `PATH` hinzu.

**Ein Bundle, eine Toolchain:** Das Release beinhaltet die CLI, gepinnte `ok-cluster` und `ok-linux` Quellen, Cilium Diagramm und `release.txt`. Benutzer müssen diese Repositorys nicht klonen oder verwalten.

## 2. Entdecken Sie die CLI

Diese Befehle sind lokal und bieten keine Infrastruktur:

```bash
ok version
ok --help
ok config --help
ok up --help
ok cluster plan --help
```

## 3. Einen Management-Cluster einrichten

Verwenden Sie für die Live-Provisionierung das kubeconfig für Ihren vorbereiteten Management-Cluster (keine Workload-Kubeconfig):

```bash
MGMT="$HOME/.kube/management-operator.yaml"
chmod 600 "$MGMT"

kubectl --kubeconfig "$MGMT" config current-context
kubectl --kubeconfig "$MGMT" get nodes

ok config init --management "$MGMT"
ok config show
```

Überprüfen Sie die Bundle-Verifikation und gespeicherte Pfade vor der Bestätigung. `ok config init` speichert nur den Kubeconfig-Pfad; es kopiert keine Anmeldeinformationen, kontaktiert Kubernetes oder erstellt einen Cluster. Es überschreibt niemals eine bestehende Konfiguration.

## 4. Einen Nur-Lese-Cluster-Plan erstellen

Speichern Sie dies unter `my-cluster.yaml`:

```yaml
apiVersion: cli.openkubes.io/v1alpha1
kind: ClusterRequest
metadata:
  name: my-cluster
spec:
  profile: talos-kubevirt-reference
  network:
    endpoint: auto
    podCIDR: auto
    serviceCIDR: auto
```

Überprüfung des Plans:

```bash
ok cluster plan -f my-cluster.yaml
```

Der v1.0.1 Referenzstandard ist eine Control Plane VM und ein Worker VM. Der Plan validiert die Anforderung und zeigt den beabsichtigten Make-Workflow an. Er kontaktiert nicht Kubernetes, reserviert Adressen oder ändert Ressourcen.

## 5. Optional: Erstellen und Verifizieren des Clusters

Nur mit expliziter Autorisierung und einem verfügbaren, kompatiblen Management-Cluster fortfahren:

```bash
ok up -f my-cluster.yaml
```

Überprüfen Sie das Ziel und planen Sie sorgfältig. Der CLI bittet um zwei separate typisierte Bestätigungen: eine vor der Provisionierung und eine vor dem Bootstrap.

Ein erfolgreicher Befehl ist kein Beweis dafür, dass die Workload Ready ist. Überprüfen Sie es unabhängig:

```bash
WORKLOAD="$HOME/.config/ok/kubeconfigs/my-cluster.yaml"

kubectl --kubeconfig "$WORKLOAD" get nodes -o wide
kubectl --kubeconfig "$WORKLOAD" get pods -A
kubectl --kubeconfig "$MGMT" -n my-cluster get cluster,machines,vm,vmi,pvc
```

Verwenden Sie nach Beendigung das gleiche v1.0.1 CLI Bundle**, um den Cluster zu zerstören:

```bash
ok destroy my-cluster
```

Überprüfen Sie die Management-Identität und Löschen Inventar vor der Bestätigung. Vergewissern Sie sich, dass die Workload-Ressourcen sind weg. Entfernen Sie nicht manuell Lebenszyklus Beweise, Finalizer oder Speicher, um eine Ablehnung zu umgehen.

**Verifiziert auf Hetzner (21 November 2026):** Das offizielle macOS ARM64 v1.0.1 Bundle hat den gesamten Same-Plane-Lebenszyklus abgeschlossen: 1 Talos Control-Plane Node und 1 Worker Node Ready (Kubernetes v1.34.1), Cilium und CoreDNS Running, ein BusyBox Pod Ready mit erfolgreichem DNS-Incluster Lookup und ein fünfstufiges `ok destroy` mit unabhängig beobachtetem Risedown. Das Golden Image und andere Cluster wurden erhalten. Dies ist ein erfolgreicher Community-Preview-Umgebungstest und keine allgemeine Produktionszertifizierung.

## Nächster

Dieses Tutorial nimmt eine bestehende Managementebene an. Follow-up-Tutorials decken die Vorbereitung dieser Ebene, einschließlich OpenKubes BYOH, und der zukünftigen ARM64 Workload-Unterstützung ab.

## Literaturverzeichnis

- [OK CLI v1.0.1 Release](https://github.com/openkubes/ok-cluster/releases/tag/v1.0.1)
- [Official Same-Plane quickstart](https://github.com/openkubes/ok-cluster/blob/main/docs/cli-v1-same-plane-quickstart.md)
- [OpenKubes ok-Cluster](https://github.com/openkubes/ok-cluster)
