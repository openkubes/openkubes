# ADR-CAPI-003: Minimaler Management-Eigentums- und Fechtenvertrag

- **Status:** angenommen (Architekturentscheidung; Umsetzung nicht impliziert)
- **Datum:** 2026-11-22
- **Geltungsbereich:** CAPI/BYOH-Lebenszyklusarchitektur von OpenKubes
- *Serie:** Unabhängige ADR-CAPI-Architekturentscheidungen

> Management ist austauschbar. Workload-Cluster bleiben erhalten.

## Kontext
CAPI-Controller, BYOH-Agenten und Provider-Anmeldeinformationen können den ursprünglich erworbenen Management-Cluster überstehen. Ein Schattenmanager oder wiederauferstandener alter Manager könnte Split-Gehirn verursachen.

## Entscheidung
Verwenden Sie bestehende Kubernetes/CAPI, RBAC, Geheimnisse-Infrastruktur, Provider-Berechtigungen und ein externes persistentes Backend. Definieren Sie nur einen **minimalen Provider-neutralen OpenKubes Management Ownership Contract**; erstellen Sie kein alternatives Cluster-Kombalter oder generische verteilte Koordinationsrahmen.

Für eine Managementdomäne kann es **zu den meisten Managern berechtigt sein, effektiven Lebenszyklus zu führen schreibt**. Der Besitz Datensatz enthält unveränderliche Domain- und Eigentümer-IDs, monoton zunehmende Epoche, Operation ID, aktuelle Phase, Beweisreferenzen und erwartete frühere Epoche. Transfer ist abhängig von einem atomaren Vergleich-und-Swap-Betrieb oder gleichwertige Serialisierung.

Ein Besitzregistereintrag ist **nicht**-Beweis des Fechtens. Durchsetzung muss an tatsächlichen Schreibgrenzen implementiert werden, z.B. effektiver Anmeldeschutz, verweigerte Infrastruktur-Anbieter schreibt und blockiert Management API Operationen. Kubernetes Leases koordinieren nur dort, wo alle Autoren sie ehren; sie zapfen keine isolierten Schriftsteller ein.

## Erforderliche Kapazitäten
- Identifizieren Sie den aktuellen Eigentümer und die unwandelbaren betroffenen Cluster/Domain-Identitäten.
- Einfrieren und entwässern destruktive Lebenszyklus-Operationen.
- Erwecke oder mache alte Schreibprivilegien unwirksam.
- Unabhängig überprüfen Quelle Fechten und Ziel schreiben gating.
- Atomisch den autorisierten Epochenübergang aufzeichnen.
- Aktivieren Sie Ziel schreibt nur nach der Validierung; behalten Sie Evidenz und Audit-Geschichte.

## Fehlerbehebung
Wenn ein Zaun nicht nachgewiesen werden kann, scheitert das System. Ein altes Managementflugzeug, das online zurückkehrt, muss nicht mehr schreiben können. Eine veraltete Epoche gewinnt nie wieder Autorität. Eine Periode mit **null** aktiven Eigentümern ist akzeptabel; gleichzeitig aktives Eigentum ist es nicht.

## Alternativen in Erwägung gezogen
- Git-only Eigentum: abgelehnt, weil die Verpflichtung keine Anmeldeinformationen widerrufen.
- Lease-only Eigentum: abgelehnt für partitionierte oder wiederauferstandene Manager.
- Neuer Allzweck-OpenKubes-Versöhner: abgelehnt.

## Validierungsanforderungen
Demonstrieren Sie Altbesitzer-Wiederauferstehung, Netzwerkpartitionen, veralteten Registry-Status, Doppel-Writer-Versuche, abgelaufene/rotierte Anmeldeinformationen, unabhängig verifizierte Leugnung von Schreiben und auditable Recovery Autorisierung. Alle Mechanismen sind Architekturziele, bis durch E2E-Tests bewiesen.

## Veröffentlichungs- und Beweispolitik
Der **Accepted**-Status der Entscheidung ist keine Behauptung, dass seine Workflows implementiert, E2E-validiert oder produktionsbereit sind. Veröffentlichen Sie einen separaten Implementierungsstatus und reproduzierbare Testnachweise; markieren Sie unerprobte Mechanismen als Architekturziele. Dieser ADR ist unabhängig von früheren plattformspezifischen ADR-Serien.
