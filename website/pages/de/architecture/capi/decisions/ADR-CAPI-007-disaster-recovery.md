# ADR-CAPI-007: Kältemanagement-Katastrophenrückgewinnung und sicheres BYOH-Reattachment

- **Status:** angenommen (Architekturentscheidung; Umsetzung nicht impliziert)
- **Datum:** 2026-11-22
- **Geltungsbereich:** CAPI/BYOH-Lebenszyklusarchitektur von OpenKubes
- *Serie:** Unabhängige ADR-CAPI-Architekturentscheidungen

> Management ist austauschbar. Workload-Cluster bleiben erhalten.

## Kontext
Ein vollständiger Verlust eines aktiven Managements Kubernetes API verhindert normale `clusterctl move`. Workload-Cluster können weiterhin laufen, aber CAPI-gesteuerte Skalierung, Sanierung und Upgrades können nicht verfügbar sein. Ein veraltetes Managementstatussicherung kann mit aktuellen Maschinen und BYOH-Hosts kollidieren.

## Entscheidung
Adopt **operator-autorized cold recovery**, nicht automatischer Management Failover. Bauen Sie eine kompatible Managementumgebung aus der versionierten Git/IaC-Konfiguration neu; verwenden Sie extern gespeicherte Velero-Backups, um den erforderlichen Betriebszustand wiederherzustellen.

Nie automatisch neu erstellen, aktualisieren oder zerstören verwaltete Workload-Infrastruktur als Folge von Management-Verlust.

## Erforderliche Phasen
1. Erkennen Sie den Vorfall, erfassen Sie die betroffene Domäne und blockieren Sie neue Lebenszyklus-Mutationen.
2. Beweisen Sie, dass der frühere Eigentümer keine effektiven Schreibarbeiten ausführen kann; bloße Unerreichbarkeit ist unzureichend.
3. Bauen Sie isolierte neue Management Bootstrap neu und installieren Sie kompatible Kubernetes/CAPI/Provider Versionen.
4. Wiederherstellen Sie Daten und Anmeldeinformationen in ein Ziel, dessen Infrastruktur Schreibzugriff blockiert bleibt.
5. Vergleichen Sie gespeicherte Cluster/Maschine/Anbieter-IDs und Host-Registrierungen mit Live-Infrastruktur; lösen Sie veraltete oder verwaiste Objekte.
6. Genehmigen Sie eine neue Eigentümer-Epoche in einem unabhängigen, atomaren Rekord erst nach der Wiederherstellung Tor gelingt.
7. Ermöglichen Sie Zielverwaltung schreibt, überprüfen sichere Sollzustandsabgleich und bewahren Vorfall Beweise.

## Erforderliche Konsistenzprüfungen
- Immutierbare Cluster/Machine/Host-Identitäten und Provider-IDs.
- Fehlende oder neu erstellte Infrastruktur seit dem Backup.
- In-progress-Control Plane oder Worker-Upgrades.
- Geheime/Agenten-Beglaubigung Gültigkeit und Rotation.
- Neue Management API Zertifikat / Vertrauen Beziehung und Agent-Wiederverbindung.
- CRD gespeicherte Versionen, Conversion-Kompatibilität und Eigentum Metadaten.

## Sicherheitsbedingungen
Restaurierte Objekte haben **keine automatische Autorität** über vorhandene Infrastruktur. Ein auferstehender alter Manager muss eingezäunt bleiben, auch während Netzwerkpartitionen. Ein fehlgeschlagener Restaurator oder nicht verfügbarer Objektspeicher muss die Prozedur sicher stoppen.

## Handelshemmnisse
Kalte Rückgewinnung kann länger dauern als automatisches Failover und erfordert eine externe Fechtfähigkeit und Betriebsgenehmigungen. Sie begrenzt das unbeabsichtigte Split-Hirn- und zerstörerische Verwertungsverhalten erheblich.

## Validierungsanforderungen
Totaler Managementverlust, Git/IaC-Wiederaufbau, verifizierte Velero-Restaurierung, veraltetes Backup, partielle Wiederherstellung, Objekt-Speicherausfälle, unerwartete Alt-Blau-Rückgabe und sicheres BYOH-Zertifikat/Identitäts-Reattachment. Produktionslesbarkeit muss durch konkrete reproduzierbare Nachweise unterstützt werden.

## Statusgrenze
Akzeptiertes Architekturziel; komplettes E2E-sicheres Reattachment unterliegt weiterhin der Implementierung und Validierung.

## Veröffentlichungs- und Beweispolitik
Der **Accepted**-Status der Entscheidung ist keine Behauptung, dass seine Workflows implementiert, E2E-validiert oder produktionsbereit sind. Veröffentlichen Sie einen separaten Implementierungsstatus und reproduzierbare Testnachweise; markieren Sie unerprobte Mechanismen als Architekturziele. Dieser ADR ist unabhängig von früheren plattformspezifischen ADR-Serien.
