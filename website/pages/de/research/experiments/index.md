# Experimente & Beweise

** Forschung ist keine Zertifizierung.** Dieser Bereich verbindet OpenKubes-Architekturhypothesen mit reproduzierbaren Laborverfahren, expliziten Negativtests, scoped Ergebnissen und ungelösten Befunden. Ein Agent, der sagt *done* ist ein Anspruch; ein unabhängig geprüftes Ergebnis ist ein stärkerer Beweis – und sogar dieses Ergebnis gilt nur für den getesteten Umfang.

## Versuchsregister

| Versuch | Status | Umfang und Beweisgrenze | Hier anfangen |
| --- | --- | --- | --- |
| KI-Tinker Düsseldorf — Kubernetes HITL-Rückgewinnung | Historische Demo vor Ort; dokumentierte Validierung | Exaktes, vom Menschen genehmigtes Projekt, Einweg-`kind-wjax-demo`, separater HITL Prüfer. Historisches Runbook zeichnet eine erfolgreiche Demo auf; Beweise bestätigen den Produktionsbetrieb nicht. | [HITL](../../tutorials/hitl-hotl-agentic-recovery.md#1-experiment-a-human-in-the-loop-hitl) reproduzieren |
| KI Tinkerers Düsseldorf — begrenzte HOTL-Rückgewinnung | Experimentelle Umsetzung; nur lokale Validierung | Explizites Opt-in, One-Shot-Replikatewiederherstellung, lokales nicht signiertes JSONL und Rücklese des gleichen Prozesses — **keine unabhängige HOTL-Verifikation**. | [Reproduziere HOTL](../../tutorials/hitl-hotl-agentic-recovery.md#2-experiment-b-human-on-the-loop-hotl) |
| kagent HITL/HOTL Sicherheitslabor | Laufende/annehmbare Kriterien werden untersucht | Vorgeschlagene geschützte Zulassungen, Identitätsgrenzen, Widerruf und negative Sicherheitstests. **Hier werden keine abgeschlossenen Kagent-Laborergebnisse bestätigt.** | [Sicherheit und Vertrauen](../security/index.md) |
| Risikobasierte Autonomie & Asynchrone Zulassung | Architekturforschung; nicht validierte operative Behörde | Ständige Mandate, Einzelnutzungszuschüsse, Rassen, Widerrufsbestellung, Fehlerbehandlung und wiederherstellensichere Behörde sind Forschungsfragen, nicht eingesetzte Fähigkeiten. | [Forschungspapier 001](../security/hitl-hotl-policy-bounded-autonomy.md) |

## Fallstudie — KI denkt. OpenKubes führt aus. Beweise beweisen.

Das [AI Tinkerers Düsseldorf HITL/HOTL Tutorial](../../tutorials/hitl-hotl-agentic-recovery.md) dokumentiert zwei absichtlich unterschiedliche Authority-Modelle mit der **gleichen** Einweg lokalen Kubernetes Bereitstellung:

- **HITL:** ein LLM schlägt `nginx` mit zwei Repliken vor; eine Richtlinie überprüft das Ziel; eine Person genehmigt den *exakten* Vorschlag; ein Executor führt die Operation aus; eine separate Prüfstelle prüft Autorisierungs-/Executionsbeweise und beobachtete Bereitschaft.
- **HOTL:** ein Operator startet explizit einen Vordergrund-Supervisor; er beobachtet eine stabile `0/0` Drift, fordert den eng erwarteten LLM-Vorschlag auf, wendet deterministische Ziel- und Ressourcenkonditionen an, zeichnet dann eine nicht signierte lokale Ereignissequenz auf und liest den Kubernetes-Status zurück.

Beide sind pädagogische **lokale Experimente**, nicht allgemeine Produktion SRE Agenten. Die LLM erhält nie den Kubernetes Executor kubeconfig.

### Umfang und Rückverfolgbarkeit

| Feld | Dokumentierter Demo-Bereich |
| --- | --- |
| Ereignis | KI Tinkerers Düsseldorf, 25 November 2026 |
| Quellarchiv | [openkubes/ok-Konsole](https://github.com/openkubes/ok-console) |
| Historischer Momentaufnahme | [`ai-tinkerers-duesseldorf-2026`](https://github.com/openkubes/ok-console/tree/ai-tinkerers-duesseldorf-2026) |
| Integrierte Umsetzung | [HITL/HOTL Vorführung PR #184](https://github.com/openkubes/ok-console/pull/184); [UI Links PR #185](https://github.com/openkubes/ok-console/pull/185) |
| Laborprofil | macOS, Colima, Art Kubernetes v1.37.0 und lokales Ollama (`llama3.2:latest`) im historischen Konferenzlaufbuch |
| Gebundene Ressourcen | Kontext `kind-wjax-demo`, Namespace `wjax-demo`, Bereitstellung `wjax-nginx`; erwartetes Bild `nginx:1.27.5-alpine` |
| Kontrollierter Übergang | Bewusst gesetzt `spec.replicas` auf 0; restaurieren Sie genau 2 Repliken |
| Quelle der beobachteten historischen Ergebnisse | [Archiviertes Demo-Runbook](https://github.com/openkubes/ok-console/blob/main/demos/ai-thinkers/RUNBOOK.md) — historischer Bericht, kein neuer unabhängiger Wiederlauf |

### Gemeldete Ergebnisse und ihre Grenzen

Das historische Demo-Runbook berichtet **zwei HOTL E2E passiert**, eine Fehlfunktionsverweigerung, **2/2 Bereitschaft** nach der Genesung und gesunde lokale Diagnose. Das sind **gemeldete historische Laborergebnisse**, nicht ein neu wiederholter E2E Lauf bei jeder nachfolgenden Commit. Die originalen sechs HOTL Unit Tests des Runbooks beziehen sich auf seine frühere gefrorene Version; die später zusammengeführte Implementierung enthält weitere Sicherheitshärten und zusätzliche Tests. Vermeiden Sie die Interpretation der historischen Testzahlen als aktuelle CI Abdeckung.

Für eine unabhängige Bewertung sollten diese Nachweisarten getrennt sein:

| Signal | Was es unterstützt | Was sie nicht festsetzt |
| --- | --- | --- |
| Antwort der LLM | Was das Modell vorgeschlagen hat | Genehmigung, Ausführung oder Wiedereinziehung |
| HITL-Zulassungs- und Ausführungsereignisse | Dass ein bestimmter Vorschlag angenommen wurde und eine Hinrichtung in dieser Sitzung aufgezeichnet wurde | Eine Live-Workload ist derzeit gesund ohne eine neue Beobachtung |
| HITL separate Prüfstelle | Sitzungsspezifische Prüfungen der Genehmigung, Ausführung und Kubernetes-Zulassung im Laborverfahren | Produktionsfähige, manipulationssichere oder allgemein übertragbare Beweise |
| HOTL JSONL Timeline und Supervisor Rücklese | Der Vorgesetzte zeichnete einen Versuch auf und beobachtete den gewünschten Lokalstaat | Unabhängige Bescheinigung, unterzeichnete Beweise, irreversible Aktion Widerruf oder Produktion HOTL Sicherheit |
| `kubectl` Beobachtung | Kubernetes' berichtet aktueller Deployment/Pod-Zustand zur Beobachtungszeit | Warum sich der Staat verändert hat, wer ihn autorisiert hat oder ob er später gesund bleibt |

Eine Arbeitsbelastung bei `0/0` nach der Skalierung auf Null ist nicht automatisch ein Kubernetes-Fehler. Das *experiment* definiert bewusst zwei Repliken als den erwarteten Zustand und führt kontrollierte Drift ein.

### Reproduzierbarkeit und negative Prüfungen

Verwenden Sie das [step-by-step Tutorial](../../tutorials/hitl-hotl-agentic-recovery.md) mit einem **bereits konfigurierten Einweg-W-JAX-Labor**. Überprüfen Sie den Kontext und Namespace vor Mutationen, führen Sie HITL und HOTL **sequentiell** statt im Wettbewerb aus und verwenden Sie niemals einen gemeinsamen oder Produktionscluster.

Die dokumentierten negativen Grenzen umfassen: Production-Target-Proposal Denial für HITL, fehlende explizite HOTL-Einwilligung, exaktes Kandidaten-Matching, angepinntes lokales Ziel, Concurrency/UID/ResourceVersionsvoraussetzungen und ausfallgeschlossenes Verhalten. Negative Fallprüfungen ersetzen keine unabhängige Red-Team-Bewertung.

### Offene Ergebnisse vor einem Produktionsantrag

- HOTL fehlt separat autorisierte und unabhängig bestätigte Ausführungsnachweise.
- Hier wurden keine produktionsabhängigen, widerrufbaren unterzeichneten Zuschüsse, dauerhaften Genehmigungs- oder Autonomiebudgets validiert.
- Betriebssicherungen wie Wartungsunterdrückung, robuste Retries, Multi-Operator-Koordination, engere Produktion RBAC und komplette Failover/Rollback bleiben außer Reichweite.
- Auf dieser Seite wurde eine neu konfigurierte, vollständig reproduzierbare Cross-Plattform E2E-Übung mit neuen Evidenz-Artefakten für die zusammengeführte Revision gemeldet **nicht**.

## Sonstige aktive Forschung

### kagent HITL/HOTL Sicherheitslabor

**Im Gange.** Untersucht Identitäts- und Autoritätstrennung, geschützte Ingress-Zulassungen, begrenzter Sanierung und Stop/Revokationsmechanismen auf einem isolierten Art Cluster. Diese Arbeit darf nicht mit dem separat implementierten KI Tinkerers Ollama/HOTL Local Supervisor zusammengeführt werden.

### Risikobasierte Autonomie & Asynchrone Zulassung

**Im Gange.** Erkundet stehende Mandate, geschützte menschliche Überprüfung, Übergangszuschüsse für einzelne Anwendungen, Zulassungsrennen, Persistenz und wiederherstellensichere Widerrufssemantik. [Research Paper 001](../security/hitl-hotl-policy-bounded-autonomy.md) ist eine Architekturuntersuchung, nicht der Nachweis, dass ein Produktions-HOTL Controller existiert.

## Prüfliste für die Veröffentlichung von Beweisen

Jedes zukünftige Experiment sollte einen rückverfolgbaren Datensatz veröffentlichen, der ausdrücklich besagt:

1. **Frage und erwartetes Verhalten:** einschließlich, wie ein Leugnen oder Scheitern aussehen sollte.
2. **Exakter Umfang:** Repository Commit, Image Digests, OS, Cluster-Topologie, Versionen, Modell, Namespace und Autorisierungsgrenze.
3. **Verfahren und Eingaben:** reproduzierbare Befehle, Testfälle und explizite Operatoraktionen.
4. ** Beobachtete Ergebnisse:** Pass/Fail/nicht nachgewiesen pro Test, frische Zeitstempel und eventuelle Abweichungen.
5. **Artefakte:** Redacted Logs, Evidence Hashes, unabhängige Verifikationsergebnisse und Links zu unveränderlichen Revisionsreferenzen, soweit verfügbar.
6. **Herausragende Risiken:** Einschränkungen, Gültigkeitsdauer, negative Tests nicht ausgeführt und Follow-up Besitzer.

Veröffentlichen Sie niemals kubeconfigs, API-Token, persönliche Kennungen oder rohe Geheimnisse als Beweis.

**Research-to-implementation Grenze:** Labornachweise können Architekturprüfungen und ADRs informieren; es genehmigt nicht unabhängig eine Produktion Implementierung, übertragen Agenten Autorität oder beweisen kontinuierliche Korrektheit.

[Zurück zu Forschung](../index.md) · [Hands-on HITL/HOTL Tutorial](../../tutorials/hitl-hotl-agentic-recovery.md)
