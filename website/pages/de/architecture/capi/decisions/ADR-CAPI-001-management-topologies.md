# ADR-CAPI-001: Management Topologien: Selbst verwaltet und zentralisiert CAPI

- **Status:** angenommen (Architekturentscheidung; Umsetzung nicht impliziert)
- **Datum:** 2026-11-22
- **Geltungsbereich:** CAPI/BYOH-Lebenszyklusarchitektur von OpenKubes
- *Serie:** Unabhängige ADR-CAPI-Architekturentscheidungen

> Management ist austauschbar. Workload-Cluster bleiben erhalten.

## Kontext
OpenKubes muss kleine unabhängige Installationen und größere Multicluster-Nachlässe unterstützen, ohne die Laufzeit von Workload-Clustern an die Verfügbarkeit ihrer Managementebene zu binden. Cluster API (CAPI) besitzt eine Lebenszyklusabgleichung und keine Anwendungsverfügbarkeit.

## Entscheidung
Unterstützt zwei explizite Management-Topologien:

1. **Selbstverwaltete CAPI:** bootstrap mit einem temporären Management-Cluster installieren kompatible CAPI Komponenten im Ziel-Cluster, dann führen Sie eine separat autorisierte `clusterctl move`. Das resultierende Cluster verwaltet seine eigenen CAPI Ressourcen.
2. **Centralized CAPI:** Eine dedizierte Management-Domäne verwaltet ein deklariertes Inventar von Workload-Clustern. Ein neuer unabhängig vorbereiteter BYOH-Management-Cluster kann schließlich den aktiven Domänenbesitzer unter ADR-CAPI-006 ersetzen.

Beide verwenden Kubernetes- und CAPI-Verträge, ohne dass eine spezifische Kubernetes-Distribution erforderlich ist. BYOH ist die Referenzimplementierung von OpenKubes für Managementinfrastrukturen.

Eine planerische Heuristik von etwa zehn Clustern ist ** nicht** eine Kapazitäts- oder Supportgrenze; operative Kritikalität, Ausfalldomänen und Providerkompatibilität bestimmen die Wahl.

## Invarianten
- Workload Kubernetes arbeitet weiterhin während der Management-Plane-Unverfügbarkeit, vorbehaltlich seiner eigenen Infrastruktur Gesundheit.
- Keine implizite Cluster-Reprovisionierung, weil ein Manager verloren geht.
- Genau ein autorisierter Lifecycle Management-Besitzer pro Domain (siehe ADR-CAPI-003).
- Selbstverwaltete Cluster können externe Rettung benötigen, wenn ihr Kubernetes API oder etcd nicht verfügbar ist.

## Handelshemmnisse
Selbst verwaltetes CAPI isoliert Fehler und Versionsänderungen pro Cluster, wiederholt aber Controller-Operationen und erschwert die Selbstrecovery. Zentrale Verwaltung zentralisiert Politik, Inventar und Upgrades, schafft aber eine gemeinsame Lifecycle Failure Domain, die Fechten, Backup und Disaster Recovery erfordert.

## Alternativen in Erwägung gezogen
- Eine universelle Management-Topologie: abgelehnt, weil Fehlerbereiche und operative Skala unterscheiden sich.
- Workload-Cluster vollständig abhängig von einem permanenten Manager: abgelehnt.

## Validierungsanforderungen
Demonstrieren Sie Bootstrap und Pivot, die Controller-Eigentümer jeder Topologie, unabhängige Workload-Operation beim Stoppen der Verwaltung und kompatible Provider-Version Matrizen. Rekord Commits, Versionen und E2E Beweise vor der Bestätigung der Produktionsbereitschaft.

## Veröffentlichungs- und Beweispolitik
Der **Accepted**-Status der Entscheidung ist keine Behauptung, dass seine Workflows implementiert, E2E-validiert oder produktionsbereit sind. Veröffentlichen Sie einen separaten Implementierungsstatus und reproduzierbare Testnachweise; markieren Sie unerprobte Mechanismen als Architekturziele. Dieser ADR ist unabhängig von früheren plattformspezifischen ADR-Serien.
