# ADR-CAPI-004: Einweg-VM Bootstrap mit Art, CAPI und BYOH

- **Status:** angenommen (Architekturentscheidung; Umsetzung nicht impliziert)
- **Datum:** 2026-11-22
- **Geltungsbereich:** CAPI/BYOH-Lebenszyklusarchitektur von OpenKubes
- *Serie:** Unabhängige ADR-CAPI-Architekturentscheidungen

> Management ist austauschbar. Workload-Cluster bleiben erhalten.

## Kontext
Die erste permanente CAPI-Managementdomäne existiert noch nicht, und OpenKubes sollte keine vorbestehende Bare-Metal-Kubernetes-Infrastruktur annehmen.

## Entscheidung
Verwenden Sie eine leichte Bootstrap-Umgebung: eine provisionierte VM-Laufart, Cluster API und der BYOH-Provider. Diese Umgebung kann ein unabhängig verwaltetes BYOH Kubernetes-Managementcluster bereitstellen oder vorbereiten. Im selbstgesteuerten Modus verschiebt ein kontrollierter Pivot unterstützte CAPI-Objekte in den Zielcluster; im zentralen Modus bleibt das Managementeigentum bis zur separaten autorisierten Übergabe in einer explizit ausgewiesenen Domäne.

Das Referenzlabor kann einen Ubuntu VM, WireGuard, HAProxy und isolierten OpenTofu-Zustand verwenden. Dies sind **Referenz-Deploymentdetails**, keine zwingenden Merkmale der Provider-neutralen Architektur. Ein verfügbarer Labor-Workload Stack darf nicht mit dem dauerhaften Lebenszyklus von Produktionsworkload Clustern verwechselt werden.

## Invarianten
- Bootstrap, Pivot, Schattenübergabe und Disaster Recovery sind separate Verfahren.
- Keine automatische `clusterctl move` als Nebeneffekt der Infrastrukturbereitstellung.
- Management-Stacks zerstören darf nicht kaskadieren in Workload-Stacks zerstören.
- Speichern Sie OpenTofu-Staaten getrennt; schützen Sie destruktive Operationen mit Umfang, Drift und genehmigten Plan Kontrollen.
- Der BYOH-Anbieter selbst bleibt cloudneutral.

## Handelshemmnisse
Eine einzelne VM plus Art ist wirtschaftlich und reproduzierbar, ist aber kein hoch verfügbarer Produktionsmanagement-Service. Operative Wiederherstellung und Fernzugriff erfordern explizite Tests.

## Validierungsanforderungen
Offline-Stack-Isolierungs- und Zerstörsicherheitstests; Live-Netzwerk- und Node-IP-Verifikation erst nach separater Genehmigung; Bootstrap Reproduzierbarkeit; ein unabhängig gesteuerter Pivot E2E-Test; kein Anspruch auf automatische Produktionsausfall.

## Veröffentlichungs- und Beweispolitik
Der **Accepted**-Status der Entscheidung ist keine Behauptung, dass seine Workflows implementiert, E2E-validiert oder produktionsbereit sind. Veröffentlichen Sie einen separaten Implementierungsstatus und reproduzierbare Testnachweise; markieren Sie unerprobte Mechanismen als Architekturziele. Dieser ADR ist unabhängig von früheren plattformspezifischen ADR-Serien.
