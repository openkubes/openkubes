---
title: "Kubeception V2: Vom Kubernetes-in-Kubernetes bis zum Virtual Cluster Lifecycle Management"
description: "Von Kubernauts KiK in 2020 bis OpenKubes: klassische CAPI/BYOH-Cluster, vCluster, KubeVirt-based VNC und geplante gehostete Steuerungsebenen – eine vertragsorientierte Plattformvision."
---

# Kubeception V2: Vom Kubernetes-in-Kubernetes bis zum Virtual Cluster Lifecycle Management

<p class="ok-editorial-dates"><span>Veröffentlicht: <time datetime="2026-11-23">2026-11-23</time></span> <span class="ok-editorial-dates__separator" aria-hidden="true">·</span> <span>Zuletzt aktualisiert: <time datetime="2026-11-23">2026-11-23</time></span></p>

*Vom 2020 Kubernauts Experiment bis hin zu einer anbieterneutralen Architektur für klassische, virtuelle, verschachtelte und gehostete Kubernetes Modelle.*

![Kubeception V2: Architekturvergleich von klassischen Kubernetes, Shared-Node vCluster, KubeVirt-basiertem VNC und gehosteten Control Planes](kubeception-v2-architecture.svg)

[Betrachten Sie das Architekturdiagramm bei voller Größe](kubeception-v2-architecture.svg) – ein zweispaltiger Vergleich von Steuerungs-Plane, Worker-Node und Infrastrukturbesitz.

*Abbildung: Vier verschiedene Kubernetes-Betriebsmodelle. Der übliche OpenKubes-Vertrag ist eine architektonische Richtung, nicht die Behauptung, dass jeder Adapter implementiert ist.*

## Von KiK in 2020 bis Kubeception V2

Am **Dezember 17, 2020** haben wir ein Kubernauts Online-Meetup gehostet, ** .KiK: Kubernetes in Kubernetes mit K3s. . .** Zusammen mit Alexander Giesa untersuchte ich eine faszinierende Frage: * Können wir Kubernetes-Umgebungen innerhalb eines bestehenden Kubernetes-Clusters betreiben?*

Die Diskussion umfasste K3s, die in Kubernetes-Namensräumen, Loft und K8Spin laufen, Kosteneffizienz, Agilität und Sicherheitsbedenken. Wir untersuchten, was wir jetzt **Kubeception** nennen möchten.

[Watch die ursprüngliche Kubernauts KiK Aufnahme](https://www.youtube.com/watch?v=FLkRp7R9_-c). Unsere Präsentation ist auch öffentlich verfügbar; seine URL wird hinzugefügt, wenn der freigebende Link bestätigt wird.

Sechs Jahre später hat sich die Frage weiterentwickelt:

> ** Kubeception V1 war über das Laufen von Kubernetes in Kubernetes. Kubeception V2 ist über die Verwaltung der verschiedenen Weisen Kubernetes läuft.**

Kubeception V2 ist **nicht** eine neue Kubernetes-Distribution oder eine neue Version des vCluster-Projekts. Es ist unser Name für die architektonische Richtung, die verschiedene Clustermodelle durch explizite Verträge handhabbar macht.

## Eine Plattform, mehrere Kubernetes Modelle

Traditionell bleiben volle Kubernetes-Cluster erstklassige Bürger in OpenKubes. Die Vision reicht über verschachtelte Cluster bis hin zu vier komplementären Bereitstellungsmodellen.

### 1. Classic Kubernetes: Bare Metal und virtuelle Maschinen

Cluster API (**CAPI**) bringt ein deklaratives Modell für Cluster und Machine Lifecycle. **Bring Your Own Host (BYOH)** verbindet dieses Modell mit bestehenden Linux-Hosts, ob von physischen Servern unterstützt oder entsprechend vorbereitete VMs. Der Lebenszyklus der Infrastruktur bleibt in der Verantwortung des entsprechenden Anbieters.

Unser Ehrgeiz ist **Batterien enthalten, nicht alles ist überall installiert**: auf geeigneten Profilen kann OpenKubes Cilium Networking, Storage, Ingress, GitOps, Observability und Security-Fähigkeiten komponieren, ohne dass jede Komponente für jeden Cluster eine obligatorische Abhängigkeit darstellt.

Dies ist ein aktiver Integrations- und Validierungspfad – kein Anspruch, dass jedes Bereitstellungsprofil und jedes Ausfallszenario produktionszertifiziert ist.

**Testen Sie den aktuellen Workflow:** [Getting Beginnet mit dem OpenKubes OK CLI v1.0.1](https://openkubes.org/tutorials/ok-cli-v1.0.1-getting-started/) umfasst Release-Verifikation, lokale Exploration, Lese-only Clusterplanung und optionale autorisierte Bereitstellung eines unterstützten Talos/KubeVirt Workload-Clusters auf einer zuvor vorbereiteten kompatiblen Managementebene. Das v1.0.1 Release ist eine **Community Preview**, kein universeller Kubernetes Installer.

### 2. vCluster: virtuelle Kubernetes-Control Planes

Das ursprünglich von Loft Labs entwickelte Open-Source-Projekt [vCluster](https://github.com/loft-sh/vcluster) bietet virtuelle Kubernetes API-Umgebungen. In seinem **shared-Node**-Modell verfügt jeder virtuelle Cluster über eine logisch getrennte API-, RBAC- und Namespace-Ansicht, während synchronisierte Workloads auf gemeinsamen Host-Cluster-Knoten laufen.

Das kann Kosten und Startaufwand für die Entwicklung, CI und ausgewählte Multi-Tenant-Umgebungen reduzieren. Aber **getrennter Kubernetes API-Zugang impliziert keine separaten Worker-Kernel, ein hostunabhängiges CNI oder vollständige Infrastrukturisolation**. Andere vorgelagerte vCluster-Betriebsmodi können unterschiedliche Node-Eigentümer und -Funktionen haben.

Für OpenKubes ist die vCluster-Lebenszyklusintegration **vorgeschlagen** statt allgemein verfügbar; sie muss Host-Cluster-Eigentum, Mietverhältnisse, Credential- und Cleanup-Grenzen respektieren.

### 3. Virtuelle verschachtelte Cluster (VNC): volle Kubernetes auf KubeVirt VMs

**Virtual Nested Cluster (VNC)** ist unser OpenKubes Begriff für einen kompletten Kubernetes Cluster, der auf Gast-VMs läuft, die von **KubeVirt** in einem bestehenden Kubernetes Host Cluster verwaltet werden.

Der Gast verfügt über ein eigenes Control Plane, Worker-VMs, Betriebssysteme, Kubelets und Gast-CNI. Der Host besitzt immer noch KubeVirt-Infrastruktur und seine Verfügbarkeit. Der KubeVirt-Host kann auf Bare Metal mit nativem KVM oder auf kompatiblen VMs laufen, die **nested KVM** aussetzen.

Dies unterscheidet sich von Shared-Node vCluster: Ein VNC kann volles Gast-Node-Lebenszyklus, Cluster-Upgrade und Networking-Szenarien durchführen. Es unterscheidet sich auch vom Einsatz von Kubernetes direkt auf bloßem Metall: **Nesting** erfordert einen Host-Kubernetes/KubeVirt-Schicht.

VNC ist ein Architekturmodell, kein anderer Name für die vorgelagerte vCluster-Technologie. OpenKubes hat bereits KubeVirt/CAPI Grundriss, während ein generischer VNC-Adapter eine separate Bewertungsspur bleibt.

### 4. Hosted Control Planes: eine zukünftige Richtung

**Hosted Control Plane (HCP)** Architekturen platzieren eine Kubernetes-Control Plane in einer Hosting-Domäne getrennt von den Mitarbeitern des Clusters. Mitarbeitereigentum, Konnektivität und Ausfalldomänen müssen unabhängig definiert werden.

Wir planen zu bewerten HCP Technologie, aber haben **nicht** eine universelle HCP Umsetzung oder erklärt HCP Unterstützung verfügbar in OpenKubes. Auch ist HCP automatisch die gleiche Architektur wie Shared-Node vCluster.

| Clustermodell | Kontrollebene | Beteiligung der Arbeitnehmer | OpenKubes-Status |
| --- | --- | --- | --- |
| Klassischer Kubernetes | Dedizierte Cluster-Control Plane | Infrastruktur / CAPI-Anbieter | CAPI/BYOH Integration und E2E Validierung |
| vCluster (gemeinsame Knoten) | Virtuelle API/Steuerungsebene im Host | Gemeinsamer Host Kubernetes | Vorgeschlagen: ADR-050 |
| VNC / KubeVirt | Voller Gast Kubernetes Steuerungsebene | Gast-VMs verwaltet durch Host KubeVirt | KubeVirt Grundarbeit; generische VNC-Bewertung |
| Hosted Control Plane | Gehostet getrennt von Workern | Getrennt geführte Arbeitnehmer | Künftige Bewertung |

*Die mitgelieferten Batterien sind eine optionale Zusammensetzung von Plattformfunktionen, nicht ein fünfter Clustertyp.*

## Der harte Teil ist Lebenszyklus – keine Installation

Ein Cluster-Erstellungsbefehl ist nur der Start. Eine zuverlässige Plattform muss explizit sein über:

- **Identität und Eigentum:** Wer ist berechtigt, diesen spezifischen Cluster zu erstellen, zu aktualisieren, zu registrieren, zurückzugewinnen oder zu löschen?
- **Kapazitäten:** Beeinflusst eine Operation virtuelle APIs, Gastknoten, Hostknoten oder tatsächliche Infrastruktur?
- **Isolation:** Was trennt Kubernetes APIs, Host Namespaces, Workloads, Netzwerke, Kernel und Mieterrechte?
- **GitOps und Rekonstruktion:** Kann die gewünschte Konfiguration und Übergangshistorie ohne Laptop eines Bedieners wiederhergestellt werden?
- **Evidence:** Was beweist, dass ein Übergang autorisiert, ausgeführt und unabhängig verifiziert wurde – vor allem nach dem Aufräumen?
- **Failure-Domains:** Was bleibt verfügbar, wenn das Management oder Hosting-Cluster fehlschlägt?

Deshalb ist das OpenKubes-Prinzip **-Own die Verträge, nicht die Komponenten. . .** Wir wollen CAPI, BYOH, KubeVirt und vCluster für ihre jeweiligen Stärken verwenden, sie nicht neu aufbauen oder so tun, als wären ihre Grenzen identisch.

## Management der Manager: unser CAPI Architecture Blueprint

Die kürzlich veröffentlichte **[Managing the Managers: A Resilient CAPI Architecture for OpenKubes](https://openkubes.org/architecture/capi/blueprint/)** befasst sich mit dem Managementproblem hinter Kubernetes Clustern.

Es untersucht ** selbstverwaltete CAPI** und ** zentralisierte CAPI mit BYOH-Schattenmanagement** und trennt die Workload-Kontinuität von der Management-Behörde. Es legt eine kritische Regel fest: *bei den meisten effektiven Lifecycle-Autor*. Es unterscheidet auch geplante Blue/Green-Management-Übergabe von Kälte-Katastrophenrückgewinnung und Git-gespeicherte Erklärungen von unabhängig autorisierten Operationen.

Der Entwurf enthält **akzeptierte Architekturentscheidungen**, aber der vollständige Blue/Green-Wechsel, Fencing und Wiederherstellung nach Totalverlust sind **noch nicht als integrierter E2E-Produktionsablauf nachgewiesen**. Wir machen diese Grenze explizit.

Diese Managementprinzipien werden wichtiger – nicht weniger – wenn virtuelle und verschachtelte Clustertypen hinzugefügt werden.

## Lernen und experimentieren heute

Zwei praktische Ausgangspunkte ergänzen den Entwurf:

**[OpenKubes OK CLI v1.0.1 – Erste Schritte](https://openkubes.org/tutorials/ok-cli-v1.0.1-getting-started/)**<br>
Installieren und verifizieren Sie die Community-Preview CLI, inspizieren Sie eine Clusteranfrage, generieren Sie einen Read-only-Plan und führen Sie optional den unterstützten Same-Plane-Lebenszyklus auf einer kompatiblen, autorisierten Umgebung aus.

**[Lokale OpenKubes-BYOH-Entwicklungsumgebung mit CAPD](https://openkubes.org/tutorials/capd-local-dev-environment/)**<br>
Explore kind, Cluster API und der Docker Infrastruktur-Provider (CAPD). Das Tutorial erklärt CAPI Machines vs Kubernetes Knoten, isolierte Management-/Workload Kontexte und wiederholbare lokale Entwicklung. Sein dokumentierter macOS/Colima Erfolg bedeutet nicht, dass alle Cross-Plattform- oder Risedown-Tests abgeschlossen sind; CAPD ist ein Testsubstrat, ** kein Ersatz für BYOH**.

Diese Beispiele zeigen den Wert einer klaren Lebenszyklus-Abstraktion, noch bevor Virtual-Cluster-Adapter Teil der unterstützten Produktoberfläche sind.

## Was kommt als nächstes: ADR-050 und die vCluster-Auswertung

Unsere **[ADR-Platform-050 — Virtual Cluster Models und Provider-Neutral Lifecycle Boundaries](https://github.com/openkubes/openkubes/pull/527)** ist derzeit **vorgeschlagen**. Es definiert die Taxonomie von kompletten Infrastrukturclustern, virtuellen Control Planes und KubeVirt-basierten VNCs und bewertet drei vCluster-Integrationsansätze: einen direkten `ok`-Adapter, einen Kubernetes Operator/CRD-Ansatz und ein optionales Add-On.

Ein geplanter technischer Spike wird die Integration durch gemessene End-to-End-Tests in geeigneten **LAB Stack B / C** Umgebungen nach Vorraussetzungen und expliziter Autorisierung auswerten. Tests umfassen virtuelle kubeconfig/API-Zugang, RBAC, Workload und CRD-Verhalten, Zwei-Cluster-Isolierung, Quote, Ressourcenverbrauch, Status, Update, Löschen und Bereinigung.

Die Architektur bleibt bewusst **Infrastruktur-Anbieter-neutral**. Weder vCluster-Unterstützung noch die vorgeschlagenen VNC/HCP-Modelle sollten für fertige produktionsfähige Integrationen verwechselt werden.

## Vom Experiment zum Betriebsmodell

In 2020 fragten wir uns, was passiert, wenn Kubernetes innerhalb von Kubernetes läuft. Heute fragen wir uns, wie man viele verschiedene Kubernetes Modelle verantwortungsvoll verwaltet, ohne ihre Unterschiede zu löschen.

Klassische Bare-Metal- und VM-Cluster, shared-node virtuelle Steuerungsebenen, komplette KubeVirt-Gäste und zukünftige gehostete Kontrollebenen haben jeweils einen Platz. OpenKubes zielt darauf ab, sie mit der gleichen **Intent, Ownership, Police and Evidence Disziplin** zu verbinden – nicht mit nicht unterstützten Annahmen über gleichwertiges Isolations- oder Lebenszyklusverhalten.

** Eine Plattform. Mehrere Kubernetes-Modelle. Konsistente Lebenszyklusverträge.**

Das ist die Idee hinter **Kubeception V2**.

---

### Literaturhinweise

- [Kubernauts KiK Aufnahme (Dezember 17, 2020)](https://www.youtube.com/watch?v=FLkRp7R9_-c)
- [OpenKubes CAPI Architektur Blueprint](https://openkubes.org/architecture/capi/blueprint/)
- [OK CLI v1.0.1 Erste Schritte](https://openkubes.org/tutorials/ok-cli-v1.0.1-getting-started/)
- [Local CAPD Entwicklerumgebung](https://openkubes.org/tutorials/capd-local-dev-environment/)
- [ADR-Platform-050 (vorgeschlagen)](https://github.com/openkubes/openkubes/pull/527)
- [vCluster](https://github.com/loft-sh/vcluster) · [KubeVirt](https://kubevirt.io/) · [Cluster API](https://cluster-api.sigs.k8s.io/)
