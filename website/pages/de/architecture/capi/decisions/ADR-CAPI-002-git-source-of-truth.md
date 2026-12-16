# ADR-CAPI-002: Git als deklarative Quelle der Wahrheit

- **Status:** angenommen (Architekturentscheidung; Umsetzung nicht impliziert)
- **Datum:** 2026-11-22
- **Geltungsbereich:** CAPI/BYOH-Lebenszyklusarchitektur von OpenKubes
- *Serie:** Unabhängige ADR-CAPI-Architekturentscheidungen

> Management ist austauschbar. Workload-Cluster bleiben erhalten.

## Kontext
Operatoren können Cluster über den `ok` CLI oder GitOps erstellen. Imperative Operationen können sonst keine überprüfte und wiederherstellbare gewünschte Konfiguration hinterlassen.

## Entscheidung
Git ist die maßgebliche versionierte Quelle für **gewünschte Clusterkonfiguration**, einschließlich deklarierter Versionen, Topologie, Verweise auf Providerkonfiguration und Management-Domain-Intention. Dies macht Git nicht zur Datenbank des beobachteten CAPI-Laufzeitzustands.

Der `ok up -f cluster.yaml`-Workflow kann verfügbar bleiben, sofern die effektive Konfiguration und Provenienz erfasst und in Git versöhnt werden kann. Eine clusterseitige ConfigMap oder Secret kann eine Recovery-Kopie enthalten, kann aber keine Commit-Git-Definition ersetzen.

Besondere Behörden:
- **Sollzustand:** Git.
- * Beobachtete und Lebenszyklus-Laufzeitzustand:** Kubernetes/CAPI APIs.
- **Infrastructure Reality:** tatsächliche Cloud-, Bare-Metal- und BYOH-Ressourcen.
- **Verwaltungsbehörde:** eine unabhängig fortbestehende Eigentumsbilanz plus vollstreckbarem Fechten (ADR-CAPI-003).

## Sicherheit und Betriebsbeschränkungen
- Übertragen Sie niemals Klartext-Token, private Schlüssel oder sensible Zustandsdateien.
- Git Commits gewähren keine operative Behörde und können nicht selbst einen zweiten Versöhnler aktivieren.
- Nehmen Sie die angewandte Git-Revision, Schauspieler/Initiator, Cluster unveränderliche Identität und Beweise Referenzen auf.
- Drift zwischen Git und beobachtetem Zustand muss vor destruktiver Wirkung aufgedeckt werden.
- Deklarative Objekte bei der Wiederherstellung von Katastrophen nicht blind wieder anwenden; die Restaurierung wird durch ADR-CAPI-007 abgeschlossen.

## Handelshemmnisse
Git bietet Überprüfung, Audit und Reproduzierbarkeit an, kann aber nicht generierte CAPI-Identitäten, Laufzeitstatus, Eigentumsautorität oder Geheimnisse selbst rekonstruieren.

## Validierungsanforderungen
Erstellen Sie über CLI ohne anfängliche Git Commit, erholen Sie die effektive Deklaration, erkennen Divergenz und verhindern unautorisierte Aussöhnung während eines Git-First-Management-Wiederaufbaus.

## Veröffentlichungs- und Beweispolitik
Der **Accepted**-Status der Entscheidung ist keine Behauptung, dass seine Workflows implementiert, E2E-validiert oder produktionsbereit sind. Veröffentlichen Sie einen separaten Implementierungsstatus und reproduzierbare Testnachweise; markieren Sie unerprobte Mechanismen als Architekturziele. Dieser ADR ist unabhängig von früheren plattformspezifischen ADR-Serien.
