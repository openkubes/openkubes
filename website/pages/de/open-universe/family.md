# Open Universe Familie — Vollständiger Technologie-Leitfaden

**Das vollständige OpenKubes Open Universe Technologie Radar.**

Dies ist ein lebendiges Architekturinventar, kein Produktkatalog oder Garantie für unterstützte Funktionalität. Jeder Eintrag gibt seine Rolle und die Art seiner aktuellen Inklusion an. **Interne Bereitstellung entspricht nicht der allgemeinen Verfügbarkeit.**

[← Zurück zum Universum öffnen](index.md)

## Durchgeführt

### OpenKubes

** Bereich:** Plattformkern · **Radarstatus:** Implementiert

Ein Kubernetes-Plattform-Framework, das Infrastruktur, Cluster-Lebenszyklus, Console, Entwicklerfunktionen und kontrollierten Betrieb unter expliziten Verträgen zusammenfasst.

### OpenTofu

**Gebiet:** Infrastruktur als Code · **Radarstatus:** Implementiert

Deklarative Infrastrukturbereitstellung. OpenKubes nutzt sie derzeit und konsolidiert ihre Integration, anstatt einen konkurrierenden IaC-Motor zu schaffen.

### Offene Suche

**Gebiet:** Beobachtbarkeit · **Radarstatus:** Implementiert

Such- und Analysefähigkeit im vorhandenen Beobachtungsstapel; seine Verwendung unterscheidet sich vom gesamten OpenKubes-Beobachtbarkeitsvertrag.

### Offener Code

**Area:** KI-gestützte Entwicklung · **Radarstatus:** Implementiert

Coding-agent-Laufzeit in den Console Developer Workspace integriert; kein Anspruch eines allgemein verfügbaren Enterprise Workspace.

### WebUI öffnen

** Bereich:** KI-Schnittstelle · **Radar-Status:** Implementiert

Selbstgehostete Schnittstelle für LLM-Workflows, die bereits intern von Kollegen auf OK AI verwendet werden.

### OpenClaw

** Bereich:** KI-Agenten · **Radarstatus:** Implementiert

Agent Framework bereits intern auf OK AI verwendet; autonome Operationen erfordern noch separate Autorisierungs- und Beweisgrenzen.

## Bewertung

### OpenShell

** Bereich:** KI-Laufzeitsicherheit · **Radarstatus:** Bewertung

Kandidaten Sandkasten Laufzeit für begrenzt Agenten. Evaluieren Sie tatsächliche Isolation, Identität, Exgress und operative Behörde vor der Annahme.

### OpenTelemetrie

**Gebiet:** Beobachtungsstandards · **Radar-Status:** Bewertung

Vendorneutrale Instrumentierung, Metriken, Protokolle und Spuren; Bewertung der Korrelation mit bestehenden OpenSearch- und Betriebsnachweisen.

### Offener Policy Agent (OPA)

** Bereich:** Governance · **Radarstatus:** Bewertung

Politische Entscheidungen als Code. Bewerten Sie, wo Zulassung und Betriebsgenehmigung leben, ohne die Durchsetzung zu duplizieren.

### OpenCost

*Gebiet:** FinOps · **Radarstatus:** Bewertung

Kubernetes Kosten Sichtbarkeit und Allokation; Bewertung erforderlicher Metriken, Genauigkeit und Mieter-Ebene Berichterstattung.

### OpenBao

*Bereich:** Secrets Management · **Radarstatus:** Bewertung

Open-Source-Geheimspeicher und Lebenszyklusmanagement; berücksichtigen bestehende Unternehmensgewölbe und Integrationsgrenzen.

### OpenFGA

**Gebiet:** Autorisierung · **Radarstatus:** Bewertung

Beziehungsbasierte feinkörnige Zugriffskontrolle; Vergleich mit Kubernetes RBAC und OpenKubes Ressourcenbesitz.

### Offene Clusterverwaltung

** Bereich:** Multi-Cluster-Operationen · **Radar-Status:** Bewertung

Mögliche Flottenplatzierung, Add-on-Lebenszyklus und politische Fähigkeiten. OpenKubes behält Cluster-Erstellung und Lebenszyklusbesitz.

### openDesk

** Bereich:** Collaboration apps · **Radar-Status:** Bewertung

Mögliche optionale digitale Arbeitsplatzanwendung; Bewertung von Verpackung, Persistenz, Identität, Upgrades und betrieblichen Anforderungen.

### Projekt öffnen

**Bereich:** Projektmanagement-Apps · **Radarstatus:** Bewertung

Potenzielle Kubernetes-gelieferte Projektmanagement-App; Bewertung nur als optionaler Workload statt als Plattformabhängigkeit.

### ÖFFNUNGSMITTEL

**Gebiet:** Identität und Zugang · **Radarstatus:** Bewertung

Erster Identity-Management-Kandidat zur Bewertung der Anforderungen an Föderation und Unternehmenslebenszyklus. OpenKubes bleibt IdP-neutral.

## Geplant

### OpenStack

**Gebiet:** Infrastruktur · **Radarstatus:** Geplant

Langfristige optionale IaaS-Komposition und CAPO-Integration; Architekturreferenzen: ADR-Platform-040, OK-184, OK-106 und OK-108.

### OpenStorage

**Gebiet:** Lagerung · **Radarstatus:** Geplant

Vorgeschlagene OpenKubes Speicherinitiative um Rook und Ceph gebaut. Gabelumfang, vorgeschaltete Synchronisation und Betriebsmodell bleiben zu entscheiden.

## Merkliste

### OpenFeature

** Bereich:** Feature-Management · **Radar-Status:** Watchlist

Potenzielle herstellerneutrale Feature-Flag-Schnittstelle; Überwachung der Nachfrage vor dem Hinzufügen einer weiteren Laufzeitabhängigkeit.

### HAMi

*Area:** GPU-Orchestrierung · **Radarstatus:** Watchlist

GPU-Sharing- und Terminierungstechnologie zur Überwachung der KI-Workload-Ökonomie und -Isolierung.

### Karmada

** Bereich:** Multi-Cluster-Planung · **Radar-Status:** Watchlist

Alternatives Multi-Cluster-Workload Scheduling-Konzept; Vergleich mit Open Cluster Management vor jeder Verpflichtung.

### KubeVirt

**Bereich:** Virtuelle Maschinen · **Radar-Status:** Watchlist

VM-Workloads auf Kubernetes; nur relevant, wenn eine validierte Kunden-Workloads dafür benötigt werden.

### Kubestellar

*Bereich:** Multi-Cluster-Workloads · **Radar-Status:** Watchlist

Mögliche Multi-Cluster-Workload-Distributionsfunktionen; Überwachung von Architekturüberlappungen und Projektreife.

## Entscheidungs- und Instandhaltungsvorschriften

Eine Änderung des Status erfordert Nachweis von Umfang, Betriebseigentum, Sicherheit, Lizenzierung, Support-Anforderungen und Integrationstests. Optionale Apps bleiben optional. Die vorgelagerte Technologie und die OpenKubes-Integration haben unterschiedliche Lebenszyklus.

**Prioritäten:** Die Stabilisierung des OpenKubes CLI, des Clusterlebenszyklus und des `ok up` bleibt dringender als die Erweiterung des Technologiekatalogs.

_Letzte erste redaktionelle Aktualisierung: November 2026. Diese Seite wird absichtlich durch überprüfte GitHub Pull Requests gepflegt._
