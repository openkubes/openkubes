# Erstellen Sie eine lokale OpenKubes BYOH Entwicklungsumgebung mit CAPD

> ** Gemeinschaftsbeitrager-Tutorial — 21 November 2026**
>
> Dieses Tutorial dokumentiert die lokale CAPD-Entwicklerumgebung in
> `openkubes/ok-baremetal-byoh`. Das Management-Cluster Bootstrap, Anbieter
> Überprüfungen, Docker-Socket-Verifikation und erste CAPD Workload-Erstellung haben
> erfolgreich auf macOS Apple Silicon mit Colima. Beide Workload Nodes und die
> artnet DaemonSet erreichte Ready. Die CAPI-gesteuerte Workload-Lösung und Linux
> Validierung bleibt bestehen, bevor dieses Tutorial als vollständig Ende-zu-Ende betrachtet wird
> Verifiziert über Plattformen hinweg.

## TL;DR

Von der Projektarchiv-Root, diese fünf Befehle decken die wichtigsten lokalen CAPD
Lebenszyklus des Entwicklers:

| Befehl | Zweck |
| --- | --- |
| `make ok-capd-setup` | Starten Sie die komplette Umgebung: Management Cluster, CAPI/CAPD-Provider, Smoke-Tests und Sample Workload Cluster. |
| `make ok-capd` | Erstellen oder Verifizieren Sie nur die Kind-Managementebene mit CAPI, Kubeadm, CAPD und Cert-Manager. |
| `make ok-capd-workload-up` | Erstellen oder verifizieren Sie den Workload-Cluster CAPD. |
| `OK_CAPD_CONFIRM_WORKLOAD_DELETE=ok-capd-smoke make ok-capd-workload-down` | Löschen Sie nur die Sample-Workload über CAPI; bewahren Sie den Management-Cluster. |
| `OK_CAPD_CONFIRM_DELETE=ok-capd-dev make ok-capd-clean` | Löschen Sie das Management-Art-Cluster nach Sicherheitsüberprüfungen und expliziter Bestätigung. |

Für Inspektionen ohne Änderung der Ressourcen verwenden Sie `make ok-capd-status`,
`make ok-capd-workload-status` und `make ok-capd-report`. Für die Fehlersuche,
`make ok-capd-workload-diagnose` verwenden. Diese unterstützenden Befehle werden erklärt
in der nachstehenden ausführlichen Referenz des Make-Targets.

`make ok-capd-setup` ist der empfohlene Pfad zum ersten Mal. Es installiert nicht
der OpenKubes BYOH Controller. Der vorhandene `make ok-up` Workflow ist getrennt
und darf den CAPD Kind Cluster oder kubeconfig nicht teilen.

Die Ziele RuntimeSDK und No-Replacement sind reserviert, aber nicht implementiert:
`make ok-capd-inplace-test` und `make ok-capd-guard-test` berichten derzeit
Dieser Status statt Prüfungen durchzuführen.

## Was du bauen wirst

Sie erstellen einen isolierten lokalen Cluster API (CAPI) Management Cluster mit
Dann installieren Sie den Cluster API Docker Infrastrukturanbieter (CAPD).
CAPD lässt CAPI Einweg-Kubernetes Workload-Cluster-Maschinen erstellen als
Docker-Behälter.

Die Umgebung ist für OpenKubes-Mitwirkende bestimmt, die entwickeln und testen
der Infrastrukturanbieter BYOH. CAPD liefert wiederholbar, Einweg
Infrastruktur; BYOH bleibt der in Entwicklung befindliche Anbieter.

Der Workflow wird bewusst von der bestehenden lokalen BYOH-Verwaltung getrennt
Arbeitsablauf:

| Umwelt | Zweck | Art-Cluster | Kubeconfig |
| --- | --- | --- | --- |
| Bestehender BYOH-Workflow (`make ok-up`) | BYOH Management und Host-Lebenszyklus | `ok-byoh-dev` | `~/.config/ok/byoh-dev/kubeconfig` |
| Lokaler CAPD-Workflow (`make ok-capd`) | Einweg-Entwicklung CAPI/CAPD | `ok-capd-dev` | `~/.config/ok/capd/kubeconfig` |

Sie dürfen keinen Kind-Cluster oder Kubeconfig teilen. CAPD Arbeitsablauf nicht
Nutzung von Host-Inventars, SSH-Tunneln, OpenTofu-Status oder BYOH-Host-Anmeldeinformationen.
Es ändert `ok-up` nicht.

## 1. Eine kurze Einführung in Cluster API

Kubernetes verwaltet die Workloads innerhalb eines Clusters. Cluster API verwaltet
den Lebenszyklus von Kubernetes-Clustern selbst.

CAPI läuft in einem **Management-Cluster**.
CAPI-Objekte und Anruf-Infrastruktur und Bootstrap-Anbieter zu erstellen oder
die Maschinen zu konfigurieren, die einen separaten **Workload Cluster** bilden.

Ein CAPI `Machine` ist nicht dasselbe Objekt wie ein Kubernetes `Node`:

- Ein CAPI `Machine` ist ein Management-Plane API Objekt, das eine Maschine darstellt
  das in einem Workload-Cluster existieren sollte. Es zeichnet den gewünschten Kubernetes auf
  Version, Bootstrap-Konfiguration und Infrastrukturreferenz.
- Ein Infrastrukturanbieter schafft das zugrunde liegende Infrastrukturobjekt und
  CAPD verwendet Docker-Container; BYOH verbindet CAPI Lebenszyklus mit einem
  vorhandener Host.
- Sobald die Maschine gestiefelt ist und dem Workload-Cluster beigetreten ist,
  Das Kubelet des Workload-Clusters registriert einen Kubernetes `Node`.
- CAPI Controller verwenden Anbieterstatus und Workload-Cluster-Beobachtungen für
  den Lebenszyklus von `Machine` miteinander in Einklang zu bringen. Ein `Machine` und ein `Node` sind verwandt,
  aber es sind verschiedene API Objekte mit unterschiedlichen Verantwortlichkeiten.

### Die Steuerungshierarchie und ihre Kubernetes Analogie

Die folgende Analogie ist nützlich, wenn man CAPI lernt.
*Beziehung zwischen Controllern*, nicht identische APIs oder identische Laufzeit
Semantik.

![CAPI-Controllerhierarchie und Kubernetes Analogie](capi-controller-hierarchy.svg)

Das Diagramm ist ein nativer SVG-Asset: Etiketten, Knoten, Anschlüsse und Pfeile bleiben erhalten
vektorbasiert und skalieren Sie sauber bei unterschiedlichen Bildschirmgrößen.

Lesen Sie die Worker-Seite von oben nach unten:

| Cluster API | Rough Kubernetes Analogie | Verantwortung |
| --- | --- | --- |
| `MachineDeployment` | `Deployment` | Erklärt die gewünschte Anzahl und Vorlage der Worker-Machines; verwaltet MachineSets |
| `MachineSet` | `ReplicaSet` | Hält die gewünschte Anzahl an Maschinen |
| `Machine` | Kein exaktes Äquivalent; ein Pod ist die nächste *Lebenszyklus-Objekt* Analogie | Stellt eine Workload-Cluster-Maschine dar und verbindet Bootstrap- und Infrastrukturreferenzen |
| InfrastrukturMachine | Grundlegende Rechenunterstützung eines Knotens | Anbieterspezifische Maschinenressource; für CAPD ist dies eine Docker-gestützte Maschine |
| Kubernetes `Node` | Kubernetes `Node` | Der eigentliche Knoten, der von kubelet im Workload-Cluster registriert wurde |

Ein Worker `MachineDeployment` verwaltet daher `MachineSet`-Objekte und
`MachineSet` verwaltet `Machine`-Objekte. Dies ähnelt einem Kubernetes
`Deployment` verwaltet `ReplicaSets`, die `Pods` verwalten. Es ist eine nützliche
mental Modell, aber eine CAPI Maschine ist kein Pod und ein Kubernetes Knoten ist kein
MachineSet.

Die Kontrollebene folgt normalerweise einem anderen Weg.
`KubeadmControlPlane` (KCP) Steuerung verwaltet Control Plane Maschinen und
ihre kubeadm Konfiguration. Es ist verantwortlich für die Steuerungs-Plane Rollout und
Gesundheitsverhalten; es schafft **nicht** eine MachineDeployment/MachineSet-Kette.
KCP hat eine hohe Wunsch-Staats-Rolle, aber es ist kein Eins-zu-eins-Äquivalent
einer Kubernetes Deployment oder StatefulSet.

Das CAPI `Cluster` Objekt bindet den Workload-Cluster zusammen.
ein Infrastruktur-Cluster-Objekt (für CAPD, ein `DevCluster`) und eine Steuerung
Flugzeugobjekt (für dieses Tutorial ein `KubeadmControlPlane`).

### Was CAPD und BYOH beitragen

CAPI core definiert die gemeinsamen Cluster- und Maschinenlebenszyklus-APIs.
Durchführung der Infrastruktur- und Bootstrap-spezifischen Teile:

- *CAPD** (Cluster API Anbieter Docker) Bestimmungen Einweg-Docker-gestützt
  Es ist ideal für wiederholbare lokale Tests und CI.
- **BYOH** (Bring Your Own Host) verwaltet vorhandene Linux-Hosts über die
  OpenKubes BYOH Infrastrukturanbieter und Host Agent. Es ist der Anbieter
  wird hier entwickelt.

Die Verwendung von CAPD für das Testsubstrat bedeutet nicht, dass BYOH durch CAPD ersetzt wird.
Die gleichen CAPI-Konzepte können gegen unterschiedliche Infrastruktur ausgeübt werden
Anbieter, während jeder Anbieter seine eigenen Infrastrukturressourcen behält und
Betriebsgrenzen.

## 2.5 Was die Ziele tatsächlich machen

Die Make Targets sind dünne, benannte Einstiegspunkte. Die eigentliche Arbeit wird durchgeführt durch
die Skripte, die sie aufrufen. Dieser Abschnitt beschreibt beide lokalen Workflows, weil
sie dienen verschiedenen Zwecken und dürfen nicht verwechselt werden.

### CAPD Entwicklungs-Workflow

| Ziel setzen | Skript | Was eigentlich passiert |
| --- | --- | --- |
| `make ok-capd-setup` | `dev/ok-capd/scripts/setup.sh` | Orchestriert die vollständige Sequenz: bootstrap/verify management cluster, führen CAPI/CAPD Smoke-Tests aus, erstellen/verifizieren Sie den Workload-Cluster, dann Druckverwaltung und Workload-Status. Es installiert nicht BYOH. |
| `make ok-capd` | `dev/ok-capd/scripts/up.sh` | Kontrolliert lokale Tools und Docker, erstellt den dedizierten Kind-Management-Cluster falls nicht vorhanden, schreibt seine private kubeconfig, initialisiert CAPI core + Kubeadm + CAPD mit `clusterctl init`, überprüft dann das Provider-Inventar und den Status. Bestehende verifizierte Cluster bleiben erhalten. |
| `make ok-capd-status` | `dev/ok-capd/scripts/status.sh` | Read-only-Inspektion des dedizierten Kind-Knotens, CAPI Provider-Objekte, Controller-Deployments und CAPI-Workload Clusters. |
| `make ok-capd-test` | `dev/ok-capd/scripts/test.sh` | Überprüft die Voraussetzungen und Provider-Versionen, wartet auf die sieben CAPI/cert-manager Bereitstellungen und überprüft, ob der Docker Sockel im Kind Node und CAPD Controller montiert ist. Er erzeugt keinen Workload-Cluster. |
| `make ok-capd-workload-render` | `dev/ok-capd/scripts/workload-render.sh` | Schneidet die vorgelagerte CAPI v1.14.4 CAPD Vorlage in `/tmp/ok-capd-smoke.yaml` um. Es werden keine Kubernetes Ressourcen geschrieben. |
| `make ok-capd-workload-up` | `dev/ok-capd/scripts/workload-up.sh` | Prüft den Management-Cluster, rendert die Vorlage, führt serverseitigen Trockenlauf aus, wendet CAPI Ressourcen an, wartet auf CAPI Bereitschaft, extrahiert den Workload kubeconfig Secret und wartet auf Workload Nodes zu Ready. |
| `make ok-capd-workload-status` | `dev/ok-capd/scripts/workload-status.sh` | Read-only Ansicht des CAPI Clusters, KCP, MachineDeployment, Maschinen, CAPD DevCluster/DevMachines, Workload Nodes und passende Docker Container. |
| `make ok-capd-workload-diagnose` | `dev/ok-capd/scripts/workload-diagnose.sh` | Sammelt schreibgeschützte Fehlerdiagnosen: CAPI-Bedingungen, KCP/Machines, CAPD-Infrastruktur, ClusterResourceSet-Bindungen, CNI ConfigMap, Docker-Container, CAPD-Controllerprotokolle und aktuelle Kubernetes-Events. Speichert einen privaten Bericht unter `~/.local/state/ok/capd/diagnostics/`. |
| `make ok-capd-workload-down` | `dev/ok-capd/scripts/workload-down.sh` | Erfordert `OK_CAPD_CONFIRM_WORKLOAD_DELETE=ok-capd-smoke`, löscht nur, dass CAPI Cluster, wartet auf Maschinen und CAPD Container zu verschwinden, und entfernt seine private Workload-Kubeconfig. Das Management-Cluster bleibt laufen. |
| `make ok-capd-report` | `dev/ok-capd/scripts/report.sh` | Derzeit schreibgeschützt: listet Workload-Cluster auf. Es stoppt oder löscht nichts. |
| `make ok-capd-clean` | `dev/ok-capd/scripts/clean.sh` | Löscht nur das dedizierte `ok-capd-dev` Kind Management Cluster nach expliziter Bestätigung und nur, wenn keine CAPI Workload Cluster, Maschinen oder CAPD-markierte Docker Container verbleiben. |
| `make ok-capd-inplace-test` | Platzhalter | Reserved for RuntimeSDK in-place upgrade szenarien; derzeit beendet mit NICHT DURCHFÜHRUNG. |
| `make ok-capd-guard-test` | Platzhalter | Reserviert für No-Replacement Guard Szenarien; derzeit endet mit NICHT DURCHFÜHRUNG. |

Der CAPD-Workflow installiert derzeit den CAPI-Core, Kubeadm Bootstrap,
Kubeadm Control Plane, CAPD und cert-manager. Es tut **nicht** installieren die
OpenKubes BYOH Controller oder registrieren BYOH Hosts. Diese Integration ist eine spätere,
Einzelplanphase.

### Bestehender BYOH-Verwaltungsworkflow

Der vorhandene `make ok-up`-Workflow ist anders. Er bringt die lokale
BYOH-Managementebene, nicht die CAPD-Umgebung:

```bash
make ok-up
```

Standardmäßig `BYOH_KIND_NAME=ok-byoh-dev`. Das Ziel ruft
`byoh-kind-up`, das `hack/dev/byoh-controller.sh up` läuft. Dieses Skript:

1. Verifiziert den Docker-Daemon und das exakte erlaubt-aufgeführte Kind-Ziel.
2. Erzeugt den dedizierten `ok-byoh-dev` Kind-Cluster, wenn er nicht existiert.
3. Initialisiert CAPI-Kern, Kubeadm Bootstrap und Kubeadm Control Plane
   v1.14.4 wenn das Provider-Inventar fehlt.
4. Baut das OpenKubes BYOH Controller-Image lokal, gekennzeichnet mit dem Git
   Revision.
5. Lädt das Bild in den ausgewählten Kind-Cluster.
6. Renders und validiert das BYOH Controller-Deployment Manifest.
7. Legt den Controller in den `byoh-system`-Namensraum.
8. Prüft sein Image, Rollout, RBAC und den manuellen CSR-Zulassungsmodus.

Nützliche Einzelziele zeigen die gleichen Stufen auf:

| Ziel setzen | Tatsächliche Verantwortung |
| --- | --- |
| `make byoh-preflight` | Vorraussetzungsprüfungen |
| `make byoh-kind-create` | Nur den isolierten Kind Cluster erstellen |
| `make byoh-capi-init` | CAPI Core und Kubeadm Provider installieren |
| `make byoh-capi-verify` | Überprüfen Sie den Bestand und Rollouts des CAPI-Anbieters |
| `make byoh-controller-build` | Erstellen Sie das lokale BYOH-Controllerbild |
| `make byoh-controller-load` | Laden Sie das Bild in den ausgewählten Kind Cluster |
| `make byoh-controller-render` | Render ein fehlgeschlossener Controller manifest; kein Cluster schreiben |
| `make byoh-controller-deploy` | Validierung und Anwendung des BYOH-Controllers |
| `make byoh-controller-verify` | Bild, Rollout, RBAC und manuellen CSR-Modus überprüfen |
| `make ok-up` | Orchestrieren Sie die komplette lokale Kind + CAPI + BYOH Controller Fluss |

Die optionale `BYOH_ENROLL=true`-Flag fordert `ok-up` auf, in die
host-enrollment Vorbereitung Ziel. Dies ist eine separate Vertrauensgrenze, nicht
Teil der Controller-Installation. Das aktuelle Registrierungsskript ist
beschränkt auf den Einweg `ok-byoh-make-test` Management Cluster und eine
Passende explizite Inventar. Es erstellt oder überprüft kurzlebige Bootstrap
Anmeldeinformationen, überträgt sie sicher und bereitet Agent-systemd-Einheiten in einem
stoppt Zustand. Es tut ausdrücklich **nicht** Start Agenten, genehmigt CSRs oder installieren
Kubernetes. Das sind getrennte Lebenszyklus- und Vertrauensentscheidungen.

### Wie ein BYOH-Host zu einem Kubernetes-Worker wird

Der BYOH Controller stellt keine physischen oder virtuellen Hosts her.
versöhnt CAPI-Infrastrukturobjekte mit bereits vorhandenen Hosts und
wurden absichtlich eingeschrieben.

Auf einem hohen Niveau ist der Fluss:

1. Ein Linux-Host existiert und ist über seinen genehmigten Managementpfad erreichbar.
2. Der Einschreibungs-Workflow bereitet ein kurzlebiges Bootstrap-Zertifikat vor und
   die BYOH-Agenteneinheit. Die Aktivierung des Agenten ist ein separater expliziter Schritt.
3. Der Agent startet und fordert seine Bootstrap-Identität. Seine CSR wird überprüft
   und manuell gemäß der konfigurierten Treuhandrichtlinie genehmigt.
4. Der Host wird als BYOH-Hostressource im Management-Cluster registriert.
5. Eine CAPI `Machine` bezieht sich auf die BYOH-Infrastrukturressource, die für
   Der BYOH Controller und der Host Agent arbeiten zusammen, um den Host vorzubereiten
   für den gewünschten Maschinenlebenszyklus.
6. Kubeadm bootstrap/control-plane logic konfiguriert den Host und schließt ihn an
   der Workload-Cluster. Das Kubelet registriert dann einen Kubernetes `Node`.
7. Für einen Worker die CAPI `MachineDeployment` / `MachineSet` Hierarchie
   behält die gewünschte Anzahl von Maschinen; KCP verwaltet die Control Plane
   durch seinen separaten Steuerungspfad.

Die genauen Host-Registrierungs-, Maschinenbindungs- und Worker-Installationsschritte
sind anbieterspezifisch. Diese High-Level-Sequenz ist ein architektonischer Überblick,
keine Behauptung, dass `make ok-up` oder `BYOH_ENROLL=true` alle von ihnen vervollständigt.

### Zwei Infrastrukturpfade, ein CAPI-Managementmodell

![Zwei Infrastrukturpfade: CAPD und BYOH unter einem CAPI-Managementmodell](capd-vs-byoh-infrastructure.svg)

Der Docker Daemon ist der Infrastruktur-Host für die Containermaschinen von CAPD.
Es ist nicht selbst ein Kubernetes Worker-Knoten. Die Docker Container sind die
Maschineninstanzen, die gestiefelt werden und dem Workload-Cluster beitreten als
Kubernetes Knoten.

Der Docker Daemon ist der Infrastruktur-Host für die Containermaschinen von CAPD.
Es ist nicht selbst ein Kubernetes Worker-Knoten. Die Docker Container sind die
Maschineninstanzen, die gestiefelt werden und dem Workload-Cluster beitreten als
Kubernetes Knoten.

Im BYOH-Pfad existieren die Linux-Hosts bereits. Sie werden nicht von
CAPI oder durch den BYOH Controller. Einmal korrekt eingeschrieben und an CAPI gebunden
Maschinen können als Workload-Cluster Nodes vorbereitet und miteinander verbunden werden.

**Aktuelle Implementierungsgrenze:** `ok-capd-dev` und `ok-byoh-dev` sind
separate Kind Management Cluster mit separaten Kubeconfigs. Die aktuellen
`ok-capd` Bootstrap setzt BYOH nicht in CAPD ein. Das Diagramm zeigt die beiden
Anbieterpfade konzeptuell, nicht ein einzelner kombinierter Cluster, der bereits
Sie wurden eingesetzt.

## 2. Architektur und gepinnte Versionen

Der anfängliche lokale Management-Cluster enthält:

- Kind / Kubernetes-Knotenbild: `kindest/node:v1.36.4`
- CAPI Kern: `v1.14.4`
- Kubeadm Bootstrap Anbieter: `v1.14.4`
- Kubeadm Control Plane Anbieter: `v1.14.4`
- CAPD: `v1.14.4`
- cert-manager: `v1.21.3`

Die Version Vertrag wird in
[`dev/ok-capd/versions.env`](https://github.com/openkubes/ok-baremetal-byoh/blob/main/dev/ok-capd/versions.env). Halten Sie die CAPI.
Anbieter auf der gleichen Release-Linie. Schließen Sie nicht die lokale Cluster-Version
aus dem Go-Modul des Provider-Repositorys: Das aktuelle Go des Repositorys
Abhängigkeiten und die lokale CAPI Management-Cluster-Version sind getrennt
Bedenken hinsichtlich der Versionierung.

Der Kind-Knotenhalter mountet `/var/run/docker.sock`. Der Controller von CAPD montiert auch
so dass es Docker-Container erstellen und verwalten kann. Zugriff auf diese
Socket ist effektiv Docker-Daemon-Ebene Autorität. Verwenden Sie nur eine dedizierte
lokale Entwicklung Docker Daemon, nie ein geteilter oder Produktions-Daemon.

## 3. Voraussetzungen

Installieren und stellen Sie die folgenden Tools auf `PATH` zur Verfügung:

- Git (um das Projektarchiv zu klonen)
- GNU Make (`make`) und Bash
- Docker CLI und ein laufender Docker-Daemon, der Linux-Container läuft
- Art
- Kubektl
- clusterctl `v1.14.4`
- jq
- Curl (Arbeitslast-API-Endpunktsonde)
- Python 3 (wird vom Pinned Template Renderer und der Dekodierung von kubeconfig verwendet)

Colima ist **nicht** eine universelle Voraussetzung. Es ist eine Möglichkeit, eine
Linux Docker Daemon auf macOS; Docker Desktop ist ein anderer. Verwenden Sie unter Linux einen lokalen
Docker-Engine. Der CAPD-Workflow spricht je nachdem, welcher der aktive Docker-Dämon ist.
context selects. Bestätigen Sie diesen Kontext vor dem Start, da CAPD die
Docker-Buchse in den Kind-Verwaltungsknoten und hat daher Docker-Daemon
Die Kommission hat dies in ihrer Mitteilung an den Rat, das Europäische Parlament, den Wirtschafts- und Sozialausschuß und den Ausschuß der Regionen bereits getan.

Auf macOS kann Docker Desktop oder Colima den Linux Docker Daemon bereitstellen.
Linux, verwenden Sie eine lokale Docker Engine. Bestätigen Sie, dass der aktive Docker Kontext ist
der vorgesehene Einweg-Entwicklungs-Daemon:

```bash
docker context show
docker info
kind version
kubectl version --client
clusterctl version
jq --version
python3 --version
```

Das getestete macOS/Apple Silicon-Setup verwendet ein Colima-Profil mit 6 CPUs und
16 GiB RAM. Diese Ressourcen waren ausreichend für das Management Cluster und
der erste kleine Workload-Cluster-Test. Workload-Cluster-Erstellung wird benötigt
zusätzlichen Speicher und CPU jenseits des Management-Clusters selbst.

### macOS / Colima-Grenzwerte

Der erste Kind-Knotenstart auf dem getesteten Colima-Profil ist fehlgeschlagen, bevor er erreicht
systemds Multi-User-Ziel. Die lokale Shell hatte eine Open-File-Soft-Grenze von
256 und die Colima VM hatten `fs.inotify.max_user_instances=128`. Der Test war
erfolgreich nach Erhöhung der Shell-Grenze und die VM inotify
Instanzen. Diese Sequenz wird als beobachtetes Fehlerbehebungsmaß aufgezeichnet;
Es beweist nicht, dass beides die einzige Ursache war.

Für die getestete Shell-Sitzung:

```bash
ulimit -n 65536
```

Für das Colima-Profil, das vom Docker-Kontext verwendet wird (Beispielprofilname
`ok-cli-kvm`):

```bash
colima ssh --profile ok-cli-kvm -- sudo sysctl -w \
  fs.inotify.max_user_instances=512

colima ssh --profile ok-cli-kvm -- \
  sysctl fs.inotify.max_user_instances fs.inotify.max_user_watches
```

Dies sind Laufzeiteinstellungen; sie müssen möglicherweise nach einem VM-Neustart wieder aufgenommen werden.
Ändern Sie keine anderen Colima-Profile. Bestätigen Sie den Docker-Kontextendpunkt
und Profil vor Änderungen.

## 4. Erstellen des CAPD-Managementclusters

Klonen Sie das Projektarchiv und geben Sie sein Wurzelverzeichnis ein. Verwenden Sie während der Entwicklung
der `feat/ok-capd-local-dev-environment`-Zweig; nachdem diese Arbeit zusammengeführt wurde,
Die Tutorial-Befehle werden im Standardzweig verfügbar sein.

```bash
git clone https://github.com/openkubes/ok-baremetal-byoh.git
cd ok-baremetal-byoh
git checkout feat/ok-capd-local-dev-environment
```

Führen Sie die Bootstrap:

```bash
make ok-capd
```

Beim ersten Start dieses Befehls:

1. Führt eine schreibgeschützte Vorraussetzungsprüfung durch.
2. Erstellt den dedizierten Kind-Cluster `ok-capd-dev`, wenn er nicht existiert.
3. Schreibt seine private kubeconfig
   `~/.config/ok/capd/kubeconfig` (Ordnermodus `0700`, Dateimodus
   `0600`).
4. Läuft `clusterctl init` für CAPI Kern, Kubeadm Bootstrap, Kubeadm Steuerung
   Flugzeug und CAPD, alle an `v1.14.4` befestigt.
5. Installiert den Cert-Manager `v1.21.3` durch das gepinnte Clusterctl
   Konfiguration.
6. Prüft das Inventar des Anbieters und meldet den Management-Cluster-Status.

Ein wiederholter `make ok-capd` bewahrt einen bestehenden verifizierten Cluster.
blind wieder laufen Provider Initialisierung. Unerwartete oder partielle Zustände scheitern
geschlossen zur manuellen Inspektion.

Der Workflow übergibt seine dedizierten Kubeconfig immer an Kubernetes-Operationen.
Sie stützt sich nicht auf den aktuellen Kubectl-Kontext oder die Umgebung
`KUBECONFIG` Variable.

## 5. Überprüfung des Management-Clusters

Ausführen:

```bash
make ok-capd-status
make ok-capd-test
```

Der Statusbefehl meldet den Kind-Node, Provider-Inventar, Controller
Bereitstellungen und beliebige CAPI Workload Cluster.

Der Smoke-Test prüft:

- die vier erwarteten CAPI-Anbieter sind bei `v1.14.4` registriert;
- CAPI-Kern, beide Kubeadm-Anbieter, CAPD und alle drei Cert-Manager
  erfolgreiche Bereitstellungen;
- die Docker-Buchse ist im Kind-Knoten vorhanden und vom CAPD montiert
  Steuergerät.

Auf dem getesteten macOS/Apple Silicon Setup sind alle sieben Provider/cert-Manager
Controller-Bereitstellungen erreicht `1/1` und der Smoke-Test bestanden.

An dieser Stelle ist der Management-Cluster bereit. CAPD Arbeitsaufwand
Erstellung ist seitdem erfolgreich abgeschlossen; siehe den Workload-Lebenszyklus
und die folgenden Netzabschnitte.

## 6. Render und Validierung des ersten CAPD Workload-Manifests

Die Komponenteninstallation des CAPD-Anbieters und die Vorlage für Workload-Cluster
sind separate Artefakte. In CAPI `v1.14.4` ist der Docker-Anbieter installiert
von `infrastructure-components-development.yaml`; die Standardeinstellung
`clusterctl generate cluster` Suche nach einem Release Asset namens
`cluster-template.yaml` gelingt für diesen Provider/Version nicht.

Für diesen lokalen Workflow pinnt das Repository daher die entsprechenden Upstreams
CAPI `v1.14.4` E2E Vorlagenquellen unter
[`dev/ok-capd/templates/upstream-v1.14.4/`](https://github.com/openkubes/ok-baremetal-byoh/tree/main/dev/ok-capd/templates/upstream-v1.14.4).
Der Renderer kombiniert den vorgelagerten Cluster, Worker und ClusterResourceSet
Ressourcen, ersetzt die lokalen Werte und bettet das gepinnte Kindnet CNI ein
Das ist klar.

Render ohne Änderung des Management-Clusters:

```bash
make ok-capd-workload-render
```

Die gerenderte Datei wird geschrieben an:

```text
/tmp/ok-capd-smoke.yaml
```

Prüfen Sie die Objekte:

```bash
grep -E '^kind:|^  name:|^  replicas:' /tmp/ok-capd-smoke.yaml
wc -l /tmp/ok-capd-smoke.yaml
```

Validieren Sie gegen den Management-Cluster API ohne anhaltende Ressourcen:

```bash
kubectl --kubeconfig "$HOME/.config/ok/capd/kubeconfig" \
  apply --dry-run=server -f /tmp/ok-capd-smoke.yaml
```

Die ursprüngliche Vorlage enthält einen `DevCluster`, CAPI `Cluster`,
control-plane und worker `DevMachineTemplate` Objekte, a
`KubeadmControlPlane`, a `KubeadmConfigTemplate`, a `MachineDeployment`,
eine CNI ConfigMap und ein `ClusterResourceSet`.

Ein erfolgreicher serverseitiger Trockenlauf bedeutet, dass der API-Server die Objekte akzeptiert und
Ihre Schemata. Es beweist nicht ** nicht, dass CAPD Maschinen erstellen kann oder dass die
Der Workload-Cluster wird Ready.

## 7. Erstellen und Prüfen des CAPD Workload-Clusters

Nach Überprüfung des gerenderten manifesten und erfolgreichen serverseitigen Trockenlaufs
Workload-Lebenszyklusziele sind:

```bash
make ok-capd-workload-up
make ok-capd-workload-status
```

Der beabsichtigte Smoke-Test-Cluster heißt `ok-capd-smoke`, mit einer Control Plane
Maschine und ein Worker, beide mit Kubernetes `v1.36.4`.

Der Workload-Up-Workflow re-renders die gepinnte Vorlage, führt eine
serverseitiger Trockenlauf, Anwendung der CAPI-Objekte, wartet auf den CAPI Cluster,
KubeadmControlPlane und MachineDeployment verfügbar zu werden, extrahiert die
Workload kubeconfig aus dem CAPI-generierten Secret und wartet auf Workload
Kubernetes Nodes zu werden Ready. Mit den CAPI v1beta2 APIs hier verwendet, die
relevante Bedingung ist `Available=True`; das Cluster-Objekt stellt keine
Legacy Top-Level `Ready=True` Bedingung.

Der Workload kubeconfig wird separat gehalten bei:

```text
~/.config/ok/capd/workloads/ok-capd-smoke.kubeconfig
```

Auf macOS mit Colima weist der CAPI-generierte Kubeconfig zunächst auf die
CAPD Lastausgleicher Docker-Brückenadresse. Diese Adresse ist erreichbar von
Container im Docker-Netzwerk, ist aber nicht unbedingt von der
macOS-Host. Der Workload-up-Helfer entdeckt daher den Load Balancer
veröffentlichter Host-Port mit `docker port`, Überprüfungen
`https://127.0.0.1:<published-port>/readyz` und aktualisiert nur die lokale
Workload kubeconfig zur Verwendung dieses Loopback-Endpunktes. Das API Serverzertifikat
Diese Vorlage enthält `localhost` und `127.0.0.1` SANs.
Die TLS-Verifizierung bleibt aktiviert und das Zertifikat selbst wird nicht verändert.
Der CAPI kubeconfig Secret und der In-Cluster API Endpunkt werden nicht verändert.

Das Management kubeconfig bleibt
`~/.config/ok/capd/kubeconfig`. Keine Kubeconfig-Eingabe vornehmen.

> **Überprüft am 21 November 2026:** `make ok-capd-workload-up` abgeschlossen
> erfolgreich auf macOS Apple Silicon mit Colima. CAPI berichtete über den Cluster,
> KubeadmControlPlane und MachineDeployment verfügbar; die Workload kubeconfig
> Der lokale API-Endpunkt wurde auf den veröffentlichten
> localhost port; und sowohl die Control Plane und Arbeiter Kubernetes Knoten
> erreicht `Ready`. Die CAPI-gesteuerte Workload-Lösung und Linux-Validierung sind
> noch aussteht.

## 8. Eine Workload-Diagnose, die nicht Ready wird

Wenn `make ok-capd-workload-up` mal aus, nicht sofort wiederholen Sie es oder
Docker-Container löschen. Die CAPI-Ressourcen können bereits existieren und die
Die Verantwortlichen könnten sie noch miteinander in Einklang bringen.

Führen Sie die wiederverwendbare Read-Only-Diagnose aus:

```bash
make ok-capd-workload-diagnose
```

Der Befehl prüft:

1. CAPI Clusterphase, Bereitschaft und Bedingungen der Infrastruktur/Steuerungsebene.
2. KubeadmControlPlane, CAPI Maschinen, CAPD DevMachines und DevCluster.
3. ClusterResourceSets, ihre Bindungen und die CNI ConfigMap.
4. CAPD Docker-Container und aktuelle CAPD-Controllerprotokolle.
5. Kubernetes-Ereignisse über Namespaces, geordnet nach Erstellungszeit.

Der Bericht wird außerhalb des Repositorys unter
`~/.local/state/ok/capd/diagnostics/`. Das Verzeichnis ist der Modus `0700` und die
report is mode `0600`. Es enthält lokale Clusterdiagnostik; inspizieren und
Redact es vor dem Teilen außerhalb Ihrer Maschine.

Die Diagnose ist schreibgeschützt: es gilt nicht Manifeste, Neustart-Controller,
Ressourcen löschen, CNI-Konfiguration ändern oder Docker-Container ändern. A
Der fehlgeschlagene Abschnitt wird als Warnung aufgezeichnet und die restlichen Kontrollen werden fortgesetzt.

Nutzung der Nachweise zur Unterscheidung von Ausfallen in der Infrastruktur
control-plane Bootstrap, ClusterResourceSet/CNI und Worker-Join-Ausfälle.
Nehmen Sie nicht an, dass jeder Cluster Ready-Timeout ein CNI-Fehler ist: der CNI
In erster Linie wirkt sich auf Workload Pod-Netzwerk, während CAPD Bereitstellung und
control-plane Bootstrap haben ihre eigenen Bedingungen und Ereignisse.

### Diagramm für die Netzwerkarchitektur

Das untenstehende Diagramm fasst den getesteten macOS/Colima-Pfad zusammen. Es unterscheidet
die Docker-Brückenadresse innerhalb der Colima VM aus dem veröffentlichten
localhost-Endpunkt, der von kubectl auf macOS verwendet wird.

![OpenKubes CAPD lokale Netzwerkübersicht](capd-local-network.svg)

Quelle: [`docs/ok-capd/images/capd-local-network.svg`](https://github.com/openkubes/ok-baremetal-byoh/blob/main/docs/ok-capd/images/capd-local-network.svg).
Das SVG ist editierbar und kann in der OpenKubes-Tutorial-Website wiederverwendet werden.

### Wie CAPD den Kubernetes API Load Balancer mit HAProxy implementiert

CAPD erstellt einen speziellen Docker-Container für den externen Workload-Cluster
control-plane Lastausgleicher. In dieser Umgebung wird der Container benannt
`ok-capd-smoke-lb` und verwendet das gepinnte Bild
`kindest/haproxy:v20230606-42a2262b`.

Dies ist kein Kubernetes Service, kein Ingress Controller oder Lastausgleicher
läuft innerhalb des Workload-Clusters. Es ist Infrastruktur erstellt von CAPD auf
das Docker-Netzwerk. Seine Aufgabe ist es, einen stabilen Endpunkt für Clients und
Knoten zum Erreichen des Kubernetes API-Servers auf der Steuerungsmaschine(n).

#### Was wir in dieser Umgebung beobachtet haben

Die Docker-Laufzeit berichtete:

```text
ok-capd-smoke-lb
  image: kindest/haproxy:v20230606-42a2262b
  container IP: 172.18.0.5
  container API frontend: 6443/tcp
  container stats frontend: 8404/tcp
  published host ports: 32768 -> 6443, 32769 -> 8404
```

Die exakten Host-Ports werden dynamisch von Docker zugewiesen und können sich am
Ein weiterer Lauf. Entdecken Sie sie statt hart zu kodieren:

```bash
docker port ok-capd-smoke-lb
docker inspect ok-capd-smoke-lb \
  --format 'Image={{.Config.Image}} Entrypoint={{json .Config.Entrypoint}} Networks={{json .NetworkSettings.Networks}} Ports={{json .NetworkSettings.Ports}}'
```

Der beobachtete Containereingangspunkt war:

```text
haproxy -W -db -f /usr/local/etc/haproxy/haproxy.cfg
```

Die CAPD v1.14.4 Quelle pinnt das Standardbild Repository, Tag und
Konfigurationspfad. Es startet HAProxy mit dieser Konfigurationsdatei und
veröffentlicht den Steuerplane API-Port sowie den HAProxy-Statistikport.

#### Die Verkehrsströme

1. Ein lokaler Client verwendet den Workload kubeconfig.
2. Auf macOS mit Colima zeigt die lokale Kubeconfig auf den Docker-veröffentlichten
   Loopback-Endpunkt, zum Beispiel `https://127.0.0.1:32768`.
3. Docker leitet den Port an HAProxys Containerport `6443` weiter.
4. HAProxy `control-plane` Frontend lauscht auf `6443` im TCP-Modus und
   leitet Verbindungen zum `kube-apiservers`-Backend weiter.
5. Das Backend enthält die Steuerungs-Plane Containeradresse(n) am Hafen
   `6443`. CAPD entdeckt diese Container und aktualisiert die HAProxy
   Konfiguration, wenn Steuerungsmaschinen hinzugefügt oder entfernt werden.
6. HAProxy führt einen TLS-fähigen Gesundheitscheck gegen den API-Server durch
   `/healthz`-Endpunkt. Die Standardvorlage verwendet `check-ssl verify none`;
   Dies ist das Backend-Gesundheitscheck-Verhalten, nicht eine Empfehlung zum Deaktivieren
   TLS-Verifikation in Kubectl-Clients.

Für den ersten Smoke-Test-Cluster gibt es ein Control-Plane-Backend:
`ok-capd-smoke-control-plane-j64l2` bei `172.18.0.6:6443`. Mit mehreren
control-plane Maschinen, CAPD kann die entsprechenden Backend-Einträge hinzufügen.
Standardvorlage weist jedem entdeckten Backend ein Gewicht von 100 zu.

Die Management-Cluster und Workload-Knoten teilen sich das Docker-Netzwerk namens
`kind` innerhalb des Colima VM. Der Managementknoten kann den Load Balancer erreichen
Container IP (`172.18.0.5:6443`), während macOS erreicht es durch die veröffentlichten
localhost-Port. Deshalb darf die interne Docker-Brücke IP nicht kopiert werden
unverändert in einem macOS kubeconfig.

#### HAProxy-Statistikendpunkt

CAPD stellt auch das Statistik-Frontend von HAProxy auf Containerport `8404` frei.
Im beobachteten Lauf wurde Docker auf den Hostport `32769` gemappt.
Die Konfiguration dient der Statistikseite bei `/stats`.

Dieser Endpunkt ist für die lokale Diagnostik, nicht für die öffentliche Exposition.
template enables the staty admin option, so halten Sie den CAPD Docker Daemon und
ihre veröffentlichten Häfen auf die lokale Entwicklungsumgebung beschränkt.
den statistischen Hafen an ein nicht vertrauenswürdiges Netz weiterzuleiten.

#### Inspizieren von HAProxy

Das minimale HAProxy-Bild enthält nicht unbedingt Universalwerkzeuge
wie `ps`; in unserem Container, `docker exec ... ps aux` zurückgegeben
`executable file not found`. Das ist kein HAProxy-Fehler. Verwenden Sie Docker
Metadaten, Protokolle und die Konfigurationsdatei stattdessen:

```bash
# Container image, entrypoint, network and port mappings.
docker inspect ok-capd-smoke-lb \
  --format 'Image={{.Config.Image}} Entrypoint={{json .Config.Entrypoint}} Networks={{json .NetworkSettings.Networks}} Ports={{json .NetworkSettings.Ports}}'

# HAProxy startup, backend health and reload messages.
docker logs --tail 100 ok-capd-smoke-lb

# Read the generated configuration (if the image includes cat).
docker exec ok-capd-smoke-lb \
  cat /usr/local/etc/haproxy/haproxy.cfg

# Discover the published statistics port, then query it locally.
docker port ok-capd-smoke-lb 8404/tcp
```

Wenn auch `cat` fehlt, kopieren Sie die Datei ohne Werkzeuge innerhalb der
Behälter:

```bash
docker cp ok-capd-smoke-lb:/usr/local/etc/haproxy/haproxy.cfg \
  /tmp/ok-capd-smoke-haproxy.cfg
```

Die Standardkonfiguration wird von CAPD aus seiner Vorlage generiert. CAPD
aktualisiert die Datei, wenn der Satz von Control-Plane Backends ändert, liest die
Datei zurück, um es zu überprüfen wurde geschrieben, und Signale HAProxy mit `SIGHUP`
Laden Sie es neu.

#### Wichtige Unterscheidung

HAProxy frontiert nur den Kubernetes API Endpunkt. Es liefert keine Pod
Netzwerk, Service-Routing oder Anwendungseinstieg. Diese sind getrennt
Workload-Cluster-Netzwerkfunktionen:

- HAProxy: Client/Kontrollebene API-Traffic auf TCP `6443`.
- kindnet CNI: Pod-Vernetzung zwischen Workload-Nodes und Pods.
- kube-proxy: Kubernetes Dienstverkehr.
- Ein Ingress Controller oder Gateway: Nord-Süd-Anwendungsverkehr, wenn
  separat installiert.

Upstream-Implementierung für die CAPI v1.14.4-Version:

- [CAPD Docker Manager: Container-Eingangspunkt und veröffentlichte Ports](https://github.com/kubernetes-sigs/cluster-api/blob/v1.14.4/test/infrastructure/docker/internal/docker/manager.go)
- [CAPD Last-Balancer Lebenszyklus und Backend Updates](https://github.com/kubernetes-sigs/cluster-api/blob/v1.14.4/test/infrastructure/docker/internal/docker/loadbalancer.go)
- [Standard HAProxy-Konfigurationsvorlage](https://github.com/kubernetes-sigs/cluster-api/blob/v1.14.4/test/infrastructure/docker/internal/loadbalancer/config.go)
- [Standardbild und Konfigurationspfad](https://github.com/kubernetes-sigs/cluster-api/blob/v1.14.4/test/infrastructure/docker/internal/loadbalancer/const.go)

### CNI, kindnet und das Workload Pod-Netzwerk

Ein Kubernetes-Cluster benötigt eine Container Network Interface (CNI) Implementierung
Pods miteinander und mit dem Cluster-Netzwerk zu verbinden.
aus dem Docker-Netzwerk, mit dem CAPD die Maschinencontainer erstellt.

In dieser Rauchumgebung installiert die Workload-Vorlage **kindnet** durch
ein CAPI ClusterResourceSet (CRS):

1. Das gepinnte Kindnet-Manifest ist in die ConfigMap eingebettet
   `cni-ok-capd-smoke-crs-0` im Management Cluster.
2. Der `ClusterResourceSet` wählt den Workload Cluster und verweist darauf, dass
   Die ConfigMap.
3. Der ClusterResourceSet Controller von CAPI erzeugt eine Bindung und wendet die
   manifestiert sich in den Workload Cluster.
4. Das Kindnet DaemonSet läuft auf den Workload-Knoten und konfiguriert Pod
   Netzwerk mit dem Workload Pod CIDR (`192.168.0.0/16` in diesem Test).

kindnet ist die CNI-Implementierung, die von dieser CAPD-Testvorlage verwendet wird; es ist nicht
das CNI, das vom Cluster Kind-Management verwendet wird, einfach weil beide Umgebungen
verwenden Kind-bezogene Bilder. Das Management Cluster und Workload Cluster haben
separate Kubernetes APIs und separater Netzwerkzustand.

Die folgenden Netzwerklagen dürfen nicht verwechselt werden:

| Netzwerkebene | Was es verbindet | Beispiel in dieser Umgebung |
| --- | --- | --- |
| Colima / Docker Netzwerk | Docker-Container, die CAPD-Maschinen und den Lastausgleicher CAPD darstellen | Interne Adressen im Docker Netzwerk, einschließlich des Workloads API Endpunktes |
| Arbeitslast Kubernetes API Endpunkt | kubectl/clients zum Workload API-Server über den Lastausgleicher CAPD | `172.18.0.5:6443` wie in diesem Test beobachtet |
| Kubernetes CNI (kindnet) | Pods und Node Networking im Workload Cluster | Pod CIDR `192.168.0.0/16` |
| Kubernetes Service-Netzwerk | Virtuelle ClusterIP-Serviceadressen | Service CIDR konfiguriert für den Workload |

Ein Timeout zum Workload API-Endpunkt beweist für sich genommen keinen CNI
Fehler. Der API-Endpunkt wird erreicht, bevor Kubectl Pods auflisten oder inspizieren kann
der kinderet DaemonSet. Zunächst beweisen, dass der Client den Load Balancer erreichen kann
und API-Server; dann CNI Gesundheit von einem Working Workload-Cluster überprüfen
Verbindung.

#### Artnet nach Workload überprüfen API-Zugriff funktioniert

Verwenden Sie die Workload kubeconfig erst, nachdem sie extrahiert wurde und ihre API
Der Endpunkt ist erreichbar:

```bash
WORKLOAD_KUBECONFIG="$HOME/.config/ok/capd/workloads/ok-capd-smoke.kubeconfig"

kubectl --kubeconfig "$WORKLOAD_KUBECONFIG" -n kube-system \
  get daemonset kindnet
kubectl --kubeconfig "$WORKLOAD_KUBECONFIG" -n kube-system \
  get pods -l app=kindnet -o wide
kubectl --kubeconfig "$WORKLOAD_KUBECONFIG" \
  get nodes -o wide
kubectl --kubeconfig "$WORKLOAD_KUBECONFIG" \
  get pods -A -o wide
```

Erwartete Evidenz ist ein kindert DaemonSet mit einem Ready Pod für jede Workload
Knoten, gefolgt von Ready Kubernetes Knoten. Wenn der API Endpunkt nicht erreichbar ist
aus dem Mac, führen Sie die Netzwerk-Pfad-Checks unter zuerst; nicht CNI zu entnehmen
Gesundheit aus einem API-Verbindungs-Timeout.

#### Fehlerbehebung eines Workloads API-Endpunkt-Timeout auf macOS / Colima

Ein beobachteter Fehler beim ersten CAPD-Lauf war:

```text
Get "https://172.18.0.5:6443/api?timeout=32s":
dial tcp 172.18.0.5:6443: i/o timeout
```

Der Cluster CAPI, KubeadmControlPlane und MachineDeployment hatte bereits
`Available=True`, und CAPD hatte die Control Plane erstellt, Arbeiter
und Last-Balancer-Container. Der API-Endpunkt der Workload kubeconfig war ein
interne Docker-Netzwerkadresse. Auf macOS wird die Docker-Vernetzung durch
die Colima Linux VM; eine Adresse innerhalb der Docker-Brücke von VM ist nicht
automatisch vom macOS-Host routingfähig.

Die Ebenen vor dem Ändern der Konfiguration separat diagnostizieren:

```bash
# 1. Read the API endpoint from the workload kubeconfig (do not print credentials).
kubectl --kubeconfig "$HOME/.config/ok/capd/workloads/ok-capd-smoke.kubeconfig" \
  config view --minify -o jsonpath='{.clusters[0].cluster.server}'

# 2. Inspect CAPD containers and published ports.
docker ps -a --format \
  'table {{.Names}}\\t{{.Status}}\\t{{.Ports}}' | grep -E 'NAMES|ok-capd-smoke'

# 3. Inspect the load-balancer container network and port bindings.
docker inspect ok-capd-smoke-lb --format \
  'Networks={{json .NetworkSettings.Networks}} Ports={{json .NetworkSettings.Ports}}'

# 4. Test the endpoint from the Kind management node, attached to the Docker network.
docker exec ok-capd-dev-control-plane \
  bash -c 'timeout 5 bash -c "</dev/tcp/172.18.0.5/6443"'

# 5. Inspect the CAPD load-balancer logs.
docker logs --tail 100 ok-capd-smoke-lb
```

Verwenden Sie den tatsächlichen Endpunkt in Schritt 1 gedruckt, wenn es sich von unterscheidet
`172.18.0.5:6443`. Ein erfolgreicher TCP-Test vom Managementknoten, aber ein
Timeout von macOS zeigt eine Host-to-Colima/Docker-Netzwerk-Erreichbarkeit
Problem, nicht ein Workload-CNI-Fehler. Wenn der TCP-Test auch in der
Management-Knoten, untersuchen Sie den Lastausgleicher, seine Backend-Ziele und
Control-Plane-Hörer vor dem Ändern des Host-Routings.

Keine Route zur Docker Brücke hinzufügen, Ports veröffentlichen, die
load-balancer Container oder ändern Sie die Workload kubeconfig bis zum aktuellen
Container-Netzwerk und Portbindungen wurden überprüft.
Die Lösung muss das API-Serverzertifikat SANs erhalten und wiederholbar sein auf
macOS/Colima und Linux.

## 8. Nur den CAPD Workload-Cluster löschen

Wenn der Workload-Lebenszyklus überprüft wurde, löschen Sie die verfügbare Workload
durch CAPI:

```bash
OK_CAPD_CONFIRM_WORKLOAD_DELETE=ok-capd-smoke \
  make ok-capd-workload-down
```

Der Befehl erfordert eine explizite Bestätigung, löscht nur den CAPI Cluster
`ok-capd-smoke`, wartet auf das Verschwinden des Clusters und seiner Maschinen,
und überprüft, dass CAPD-markierte Docker Container entfernt wurden.
entfernt nur den Workload kubeconfig.

Der Kind-Management-Cluster `ok-capd-dev` bleibt erhalten.

CAPD-Container nicht manuell entfernen, während ihre CAPI-Ressourcen noch
vorhanden. CAPI muss das Löschen der Infrastruktur so steuern, dass Kubernetes-Objekte und
Die Docker-Infrastruktur bleibt konstant.

## 9. CAPD und BYOH: zwei Anbieter, ein CAPI Lebenszyklusmodell

CAPD ist nützlich für die lokale Entwicklung, weil es Einweg-Docker erstellt
Maschinen schnell und konsequent. Es ist kein Ersatz für die Prüfung der
Verhalten von BYOH auf echten Linux-Hosts.

Die Entwicklungsstrategie ist:

1. Verwenden Sie CAPD für schnelle, isolierte CAPI- und Controllerexperimente.
2. Installieren Sie den OpenKubes BYOH-Provider in einer separaten Testphase der
   Management-Umgebung, wenn sein Integrationsplan fertig ist.
3. Übung BYOH-spezifische Host-Registrierung, Infrastruktur Lebenszyklus und
   Verhalten von Host-Agenten gegen dedizierte Testhosts.
4. Gegebenenfalls die Testkonzepte auf CAPI-Ebene wiederverwenden, während
   anbieterspezifische Ressourcen und Nachweise getrennt.

Der anfängliche CAPD Bootstrap installiert nicht den BYOH-Provider RuntimeSDK
Verlängerungen oder der No-Replacement Guard.

## 10. LaufzeitSDK- und No-Replacement-Teststufen

Die nächsten Entwicklungsschritte werden den bestehenden OpenKubes Test integrieren
Gurte anstatt sie neu zu erstellen:

- LaufzeitSDK akzeptieren, verringern, aktualisieren Fehler und Controller neu starten Fälle;
- Ortliche Aktualisierung der Nachweise und Überprüfungen der Identitätserhaltung;
- No-Replacement Guard Zulassungstests, einschließlich verweigerter Ersatz und
  Löschungsvorgänge;
- Prüfungsnachweise und Fehlerklassifizierung.

Die Make-Ziele für diese Stufen dürfen nicht als bestandene Tests behandelt werden, bis
die entsprechenden vorhandenen Spitzenvermögen wurden inventarisiert, integriert und
in dieser isolierten Umgebung ausgeführt.

## 11. Fehlersuche und Lektionen aus dem ersten Lauf

### Kind kann das Systemd Multi-User Bootlog nicht finden

beobachteter Fehler:

```text
could not find a log line that matches
"Reached target .*Multi-User System.*|detected cgroup v1"
```

Der erste Versuch scheiterte bei der Vorbereitung des Kind-Knotens.
Colima Profil, Anhebung der Shell-Datei-Deskriptor Grenze und Erhöhung der
Colima VM inotify Instanzen, der nächste Versuch erstellt den Kind Knoten
erfolgreich. Überprüfen Sie den Docker Kontext, das richtige Colima Profil, verfügbar
Ressourcen und VM-Grenzen vor dem Wechsel von Kubernetes oder Kind-Versionen.

### Provider-Verifikation meldet die falsche Version

CAPI `Provider` Inventarobjekte setzen `version` an der Ressourcenwurzel aus,
nicht unter `.spec.version`. Prüfen mit:

```bash
kubectl --kubeconfig "$HOME/.config/ok/capd/kubeconfig" \
  get providers.clusterctl.cluster.x-k8s.io -A -o wide
```

### clusterctl verbindet sich mit dem falschen Kubernetes API Endpunkt

Geben Sie den CAPD kubeconfig immer explizit an Befehle, die ihn unterstützen:

```bash
clusterctl generate cluster ... --kubeconfig "$HOME/.config/ok/capd/kubeconfig"
```

Der CAPD-Workflow darf nicht von der Umgebungskubeconfig oder dem aktuellen
cubectl Kontext.

### clusterctl kann die CAPD Clustervorlage nicht finden

Das CAPI v1.14.4 Docker-Provider-Komponente-Artefakt liefert nicht
erwartete Veröffentlichung `cluster-template.yaml`. Verwenden Sie das Projektarchiv angeheftet
vorgelagerter E2E Template Renderer, anstatt anzunehmen, dass
`clusterctl generate cluster` kann eine Standard-CAPD-Vorlage abrufen.

### CAPI Workload-Up-Zeiten trotz Maschinen verfügbar

CAPI v1beta2 stellt die Verfügbarkeitsbedingungen auf dem Cluster aus,
KubeadmControlPlane und MachineDeployment. Ein Skript wartet auf
`condition=Ready` im Cluster kann auch dann ausfallen, wenn der Cluster meldet
`Available=True`, die Control Plane ist initialisiert und der Arbeiter ist
Das Workload-Up-Skript wartet daher auf `Available=True` auf
diese drei Ressourcen, dann überprüft die Workload Kubernetes Knoten separat.

`make ok-capd-workload-diagnose` zur Erfassung von Bedingungen, Maschinen,
ClusterResourceSet Bindungen, CNI-Konfiguration, Docker-Container, Controller
Protokolle und Ereignisse ohne Ressourcen zu ändern.

### CAPD Docker Container haben nicht das erwartete Cluster-Label

Die beobachteten CAPD Container wurden benannt
`ok-capd-smoke-control-plane-...`, `ok-capd-smoke-md-...` und
`ok-capd-smoke-lb`. Verlassen Sie sich nicht nur auf die
`cluster.x-k8s.io/cluster-name` Docker-Label vorhanden ist.
Diagnose- und Bereinigungskontrollen identifizieren diesen Einwegtest, der durch seine
konfigurierte Workload-Namen-Präfix statt.

### Ein Helfer-Skript gibt Erlaubnis verweigert zurück

Die Make-Ziele rufen Hilfsskripte mit `bash` explizit auf. Behalten Sie das
Muster beim Hinzufügen neuer Skripte, es sei denn, ausführbare Dateimodi sind absichtlich
Set und verifiziert in Git.

## 12. Reinigung der gesamten lokalen CAPD-Managementumgebung

Üblicherweise halten Sie den Management-Cluster zwischen Entwicklungssitzungen laufen.
Die Arbeitsbelastung kann unabhängig erstellt und gelöscht werden.

Wenn die gesamte Einweg-CAPD-Umgebung entfernt werden muss, stellen Sie zunächst sicher, dass
CAPI Workload Cluster und Maschinen wurden gelöscht.

```bash
make ok-capd-report
OK_CAPD_CONFIRM_DELETE=ok-capd-dev make ok-capd-clean
```

Das Bereinigungsziel ist auf den dedizierten `ok-capd-dev` Kind Cluster beschränkt,
erfordert eine explizite Bestätigung und weigert sich zu gehen, während CAPI Workload
Cluster, Maschinen oder CAPD-markierte Docker-Container bleiben erhalten.

Verwenden Sie niemals `kind delete clusters --all`. Löschen Sie nie das vorhandene BYOH
Management-Cluster im Rahmen der Reinigung von CAPD.

## Prüfliste für Nachweise und Reproduzierbarkeit

Wenn Sie diesem Tutorial folgen, notieren Sie Folgendes im Prüfprotokoll oder CI
Artefakt:

- Projektarchiv übergeben SHA und Zweig;
- Docker-Kontext und Colima-Profil (falls zutreffend);
- Versionen von Docker, Art, Kubectl, Clusterctl und Python;
- CAPI/CAPD-Anbieterinventar und Cert-Manager-Version;
- `make ok-capd-status`- und `make ok-capd-test`-Ausgang;
- gerenderte Vorlage SHA256 und serverseitige Trockenlaufausgabe;
- CAPI Cluster, KubeadmControlPlane, MachineDeployment und Maschinenstatus;
- Workload-Cluster-Notenbereitschaft;
- Arbeitsaufwand Löschergebnis und verbleibende CAPD Docker Container.

Halten Sie Roh-Kubeconfigs, Zertifikate, Token und private Host-Informationen aus
Git und öffentliche Ausgabe Anlagen.
