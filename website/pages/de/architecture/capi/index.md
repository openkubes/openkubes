# OpenKubes CAPI Architektur

> **Management ist austauschbar. Workload-Cluster bleiben bestehen.**

Dies ist die eigenständige Architektur-Serie für OpenKubes CAPI/BYOH Lifecycle Management. Sie hängt nicht von einer früheren plattformspezifischen Architektur-Serie ab.

## Architektur-Blaudruck

Lesen [Managing the Managers: A Resilient CAPI Architecture for OpenKubes](blueprint.md) für die vollständige publikationsorientierte englische Architekturnarrative, Risiken, Lebenszyklusverträge und Implementierungs-Statusgrenzen.

## Akzeptierte Architekturentscheidungen

| ADR | Entscheidung |
| --- | --- |
| [ADR-CAPI-001](decisions/ADR-CAPI-001-management-topologies.md) | Selbst verwaltete und zentralisierte CAPI-Topologien |
| [ADR-CAPI-002](decisions/ADR-CAPI-002-git-source-of-truth.md) | Git als deklarative Quelle der Wahrheit |
| [ADR-CAPI-003](decisions/ADR-CAPI-003-ownership-fencing.md) | Minimaler Eigentums- und Fechtenvertrag |
| [ADR-CAPI-004](decisions/ADR-CAPI-004-disposable-bootstrap.md) | Einweg-VM / Art / CAPI / BYOH Bootstrap |
| [ADR-CAPI-005](decisions/ADR-CAPI-005-git-velero-recovery.md) | Git-erste Konfiguration und Velero-unterstützte Erholung |
| [ADR-CAPI-006](decisions/ADR-CAPI-006-blue-green-handover.md) | Domain-Scope Blue/Green Management Übergabe |
| [ADR-CAPI-007](decisions/ADR-CAPI-007-disaster-recovery.md) | Kalte Katastrophenrückgewinnung und sicheres BYOH-Reattachment |

Alle sieben ADRs wurden als **Architecture-Entscheidungen** auf 2026-11-22 akzeptiert. Akzeptiert ist **nicht** entspricht implementiert, E2E validiert oder produktionsfertig.

## Grenzen der Architektur

- BYOH ist die bevorzugte Referenzimplementierung, keine obligatorische Anbieterkopplung.
- Ein Bootstrap VM Lauftyp, CAPI und BYOH eignet sich für Einweglabore. Hohe Verfügbarkeit ist nicht impliziert.
- Geplante Übergabe verwendet `clusterctl move` für unterstützte CAPI-Objekte, erfordert aber zusätzliches Fechten und Verifikation.
- Ein vollständig verlorenes Managementflugzeug wird durch Kaltumbau, Git, verifizierte Velero-Backups und unabhängige Infrastrukturentdeckung, **nicht** `clusterctl move` zurückgewonnen.
- Git besitzt den gewünschten Zustand. Laufzeitzustand, physische Realität und Management-Behörde haben separate Quellen.
- Workload-Cluster werden nicht durch Managementübergabe blau/grün getauscht.

## Status und Nachweis

Vor der Veröffentlichung oder Produktion Ansprüche, Beweise für jeden Workflow einschließlich getesteter Version Matrizen, Bootstrap und Pivot E2E, BYOH Identitätskontinuität, Old-owner Fechten, Teilbewegung Verhalten, komplette Katastrophe Wiederherstellung und Wiederherstellung Sicherheit. Bestehende Tests für angrenzende Komponenten dürfen nicht als Nachweis für alle diese Eigenschaften vorgelegt werden.

## Veröffentlichungsworkflow

Dieses Verzeichnis ist die maßgebliche ADR-Quelle. Ein öffentlicher Architekturartikel und editierbare SVG-Diagramme können neben ihm gepflegt oder von ihm veröffentlicht werden, müssen aber Architekturziele von implementierten Funktionen unterscheiden.
