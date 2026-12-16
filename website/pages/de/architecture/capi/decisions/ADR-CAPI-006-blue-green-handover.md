# ADR-CAPI-006: Domain-Scoped Blue/Green BYOH Management Übergabe

- **Status:** angenommen (Architekturentscheidung; Umsetzung nicht impliziert)
- **Datum:** 2026-11-22
- **Geltungsbereich:** CAPI/BYOH-Lebenszyklusarchitektur von OpenKubes
- *Serie:** Unabhängige ADR-CAPI-Architekturentscheidungen

> Management ist austauschbar. Workload-Cluster bleiben erhalten.

## Kontext
Zentralisiertes CAPI-Management muss sich unabhängig von Workload-Clustern entwickeln. Das Ersetzen des Managers ist nicht dasselbe wie das Upgrade oder die Migration der Workload-Kubernetes-Cluster.

## Entscheidung
Adopt **Variant A: eine kontrollierte, domänenskopierte Übergabe** vom aktiven BYOH-Management Blue bis hin zur eigenständig vorbereiteten BYOH-Management Green. Die CAPI-Lebenszyklus-Eigenschaft der gesamten Domäne ändert sich als eine **logische Autorisierungsentscheidung**. Workload-Cluster, Knoten und Kubernetes-Versionen bleiben erhalten.

Verwenden Sie `clusterctl move` nur für die unterstützten CAPI-Ressourcen; es ist **nicht** eine atomare Transaktion und nicht das gesamte Übergabeprotokoll. Progressive Pro-Workload-Cluster-Transfers sind außer Reichweite für v1.

## Übergabevertrag
1. Bereiten Sie Green mit kompatiblen CAPI Core, Bootstrap, Control-Plane und Infrastrukturanbieter vor.
2. Bewerten Sie Kubernetes, Providerverträge, CRDs/Conversion und alle domänengesteuerten Workload-Versionskompatibilitäten.
3. Beenden Sie aktive Upgrades, Ersetzungen, Sanierungen und zerstörerische Operationen.
4. Tor Ziel schreibt und unabhängig Zaun Quelle schreibt; verweigern Übertragung, wenn Fechten ist unerprobt.
5. Führen Sie ein inventarisiertes, kontrolliertes CAPI-Objekt move aus; handhaben Sie globale/gemeinsame Objekte und Geheimnisse explizit.
6. Vergleichen Sie Zielobjekte, vorhandene BYOH Host-Identitäten, Maschinenbindungen und Live-Infrastruktur.
7. Autorisieren Sie eine neue Eigentümer-Epoche für die **whole domain**; nur dann erlauben Green, effektive schreibt auszuführen.
8. Retire Blue nach aufgezeichneten Beweisen und Schließung.

Da `clusterctl move` migrierte Ressourcen ausschalten und Zielabgleich ermöglichen kann, muss **das Ziel eine unabhängig wirksame Schreibbarriere während des gesamten Zuges** haben, nicht nur eine beratende Pausenflagge.

## Fehler- und Rückschlagregeln
- Fehlerhafte Vorbereitung oder Kompatibilität: Blau bleibt aktiv; Grün sicher verwerfen.
- Fehlerhaftes Fechten: nicht bewegen.
- Partielle Bewegung: Verhindern Sie effektives Schreiben von beiden Seiten; inspizieren Sie fortbestehenden Zustand und erholen Sie sich explizit.
- Nach Grün-Aktivierung: **keine automatische Rollback**. Eine Rückkehr nach Blau würde eine neue autorisierte Migration erfordern.
- Der Begriff 'atomisch' bezieht sich auf die Domain-Eigenschaftsberechtigung, nicht auf die atomare Kubernetes Objektmigration.

## BYOH Sicherheit
Stabile Host-IDs und Cluster/Maschinenbindungen müssen intakt bleiben. Beglaubigte Migration, API Vertrauen, Agent-Reconnection und In-Flight-Upgrade-Status erfordern dedizierte E2E-Beweise. Bestehende offene BYOH-Sicherheitsbefunde sind nicht implizit geschlossen.

## Validierungsanforderungen
Normale Übergabe, teilweise Bewegung, fehlgeschlagene Kompatibilität, veralteter Blue-Neustart, Netzwerkpartition, BYOH-Identitätskontinuität, keine Workload-Reprovision und null effektive gleichzeitige Management-Autoren.

## Statusgrenze
Akzeptierte Architektur, **nicht** eine implementierte oder produktionsvalidierte Blau/Grün-Funktion.

## Veröffentlichungs- und Beweispolitik
Der **Accepted**-Status der Entscheidung ist keine Behauptung, dass seine Workflows implementiert, E2E-validiert oder produktionsbereit sind. Veröffentlichen Sie einen separaten Implementierungsstatus und reproduzierbare Testnachweise; markieren Sie unerprobte Mechanismen als Architekturziele. Dieser ADR ist unabhängig von früheren plattformspezifischen ADR-Serien.
