# OpenKubes Offenes Universum

**Das offene Ökosystem um OpenKubes.**

Open Source ist mehr als eine Liste von Tools. **Open Universe** ist unser Ansatz, ausgewählte Open-Source-Technologien rund um OpenKubes zu komponieren, mit klaren Eigentumsgrenzen, offenen Schnittstellen und unabhängig überprüfbaren Ergebnissen.

[![Open Universe Family — vollständiges Kreisdiagramm mit 18 verbundenen Technologien](open-universe-family.svg)](open-universe-family.svg)

[**Öffnen Sie die Open Universe Familie SVG →**](open-universe-family.svg)

*Die Linien zeigen die Mitgliedschaft in einem bewusst zusammengesetzten Ökosystem an, nicht direkte Punkt-zu-Punkt-Integrationen. Technologien interagieren durch geeignete offene Standards und definierte Plattformverträge, wo angenommen wird. Status beschreibt Annahmereife, **nicht** Produktverfügbarkeit oder eine Live-Integrationskarte.*

## Offen nach Plan. Komponiert nach Zweck. Durch Beweise gesteuert.

- **Open by design:** Bevorzugen Sie offene APIs und Interoperabilität gegenüber permanenter Abhängigkeit von einem Anbieter oder einer Implementierung.
- **Composed by purpose:** Fügen Sie eine Komponente nur hinzu, wenn sie ein echtes Plattform- oder Benutzerproblem löst.
- **Verwaltet durch Beweise:** Getrennte Vorschläge, vertrauenswürdige Autorisierung, Ausführung und unabhängig überprüfbare Ergebnisse.
- **Voreingestellte Option:** Kundenanwendungen und Infrastrukturintegrationen sollten nicht stillschweigend zu obligatorischen Plattformabhängigkeiten werden.

## Entdecken Sie die Familie

| Fläche | Repräsentative Technologien | Architektonische Absicht |
| --- | --- | --- |
| Infrastruktur | OpenTofu, OpenStack | Deklarative Bereitstellung und optionale IaaS-Anbieter |
| KI & Agenten | OpenCode, Open WebUI, OpenClaw, OpenShell | Entwickler-Workflows, selbstgehostete Schnittstellen und gebundene Agentenlaufzeiten |
| Sicherheit & Identität | OpenIAM, OpenFGA, Open Policy Agent, OpenBao | Föderierte Identität, Autorisierung, Politik und Geheimnisse |
| Speichern & FinOps | OpenStorage (Initiative Rook/Ceph), OpenCost | Optionale Speicher- und Kostensichtbarkeit |
| Apps & Zusammenarbeit | openDesk, OpenProject | Optionale Anwendungen auf Kubernetes |
| Beobachtbarkeit & Flotte | OpenSearch, OpenTelemetrie, Open Cluster Management | Operationelle Evidenz, Telemetrie und Multicluster-Fähigkeiten |

## Vollständige Open Universe Familie

Das kompakte Bild oben stellt das Ökosystem auf einen Blick vor. Für die **full-Technologiefamilie** behalten wir ein lesbares, erweitertes Diagramm und individuelle Beschreibungen jedes aktuell verfolgten Projekts bei.

[**Erweitern Sie alle 23 Open Universe Technologien und ihre Rollen →**](family.md)

![Komplettes Open Universe Technologieradar, gruppiert nach Reifestatus](open-universe-radar.svg)

*Zoom zum Lesen des Vollformatdiagramms; ein textbasiertes, zugängliches Inventar mit individuellen Beschreibungen ist auf der [Familienseite](family.md) verfügbar.*

## Technologieradar

Das Radar unterscheidet zwischen **Implemented**, **Evaluating**, **Planed** und **Watchlist**. *Implemented* kann bedeuten, dass es in einer bestimmten internen Umgebung eingesetzt wird; es bedeutet nicht ** nicht, dass die allgemeine Verfügbarkeit, Produktionsverhärtung oder kommerzielle Unterstützung impliziert.

### Durchgeführt

| Technologie | Aktueller Kontext |
| --- | --- |
| OpenKubes | Kernplattform |
| OpenTofu | Infrastruktur als Code; Konsolidierung im Gange |
| Offene Suche | Bestehende Beobachtungskomponente |
| Offener Code | Integration von Entwickler-Workspace |
| WebUI öffnen | intern auf OK AI verwendet |
| OpenClaw | intern auf OK AI verwendet |

### Bewertung

| Technologie | Vorgeschlagene Rolle |
| --- | --- |
| OpenShell | Laufzeit des isolierten Agenten |
| OpenTelemetrie | Standardisierte Telemetrie und Rückverfolgung |
| Offener Policy Agent (OPA) | Politik-as-Code und Governance |
| OpenCost | Kostenzuweisung und FinOps |
| OpenBao | Verwaltung von geheimen Dokumenten |
| OpenFGA | Feinkörnige Zulassung |
| Offene Clusterverwaltung | Flotten-Orchestrierung und Add-on-Management |
| openDesk | Fakultative Zusammenarbeit |
| Projekt öffnen | Optionale Projektverwaltungsanwendung |
| ÖFFNUNGSMITTEL | Kandidaten für Identitäts- und Zugangsmanagement |

### Geplant

| Technologie | Anwendungsbereich |
| --- | --- |
| OpenStack | Optionale IaaS-Zusammensetzung und CAPO-Integration; siehe ADR-Platform-040, OK-184, OK-106 und OK-108 |
| OpenStorage | Vorgeschlagene Rook/Ceph-basierte Speicherverteilung; Fork/Upstream-Strategie und Operationen sind noch nicht abgeschlossen |

### Merkliste

OpenFeature, HAMi, Karmada, KubeVirt und KubeStellar bleiben zu überwachende Technologien. Ein Watchlist-Eintrag ist **nicht** eine Verpflichtung zur Integration.

## Wie Entscheidungen getroffen werden

Wir bewerten Kandidaten für greifbaren Wert, Architekturverträglichkeit, Sicherheit und Governance, Implementierungs- und Wartungskosten, Projektgesundheit, Lizenzierung und vorgelagerte Nachhaltigkeit. Wir bevorzugen Adapter und Standards gegenüber unnötigen Gabeln.

**Near-term Delivery bleibt auf die OpenKubes CLI, Cluster-Lebenszyklus und `ok up` fokussiert.** Open Universe darf diese Prioritäten nicht entgleisen.

Das Radar wird regelmäßig überprüft; vorgeschlagene Statusänderungen erfordern Nachweise und eine normale architektonische Überprüfung.

## Nehmen Sie an der Unterhaltung teil

Welche Open-Source-Technologie würden Sie der Open Universe Familie hinzufügen?

Entdecken Sie das [OpenKubes Repository](https://github.com/openkubes/openkubes), unsere [Plattformarchitektur](/architecture/) und die [OK AI Übersicht](/ai/).

*OpenKubes ist ein unabhängiges Projekt. Listing-Technologie von Drittanbietern bedeutet keine Unterstützung, Zugehörigkeit oder Produktverfügbarkeit.*
