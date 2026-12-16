# Über Human-in-the-Loop hinaus: Richtliniengebundene Autonomie im Kubernetes-Betrieb

*Wie menschliche Überprüfung und Überwachung unabhängig autorisierten, wiederherstellbaren Kubernetes-Operationen passen.*

*OpenKubes Forschungspapier 001 · Überprüfte Forschung**

> Sicher durch Vertrag. Verifiziert durch Beweise. Entwickelt für die Wiederherstellung.<br>
> Menschen regieren. Richtlinien beschränken. Maschinen ausführen. Beweise bestätigen.

## Warum Agentenvertrauen nicht operative Autorität sein kann

Ein KI-Agent beobachtet einen Kubernetes-Knoten in `NotReady`, korreliert Ereignisse und schlägt eine Sanierung vor. Sollte er automatisch ausgeführt werden? Die Antwort hängt nicht vom Vertrauen ab, sondern von **wer genehmigt welche genaue Operation, in welchem Zustand, mit welcher Durchsetzung und unabhängig geprüften Ergebnis**. Eine sichere Reaktion in einem isolierten Namensraum kann während eines Upgrades, einer Managementübergabe oder eines Kapazitätsnotfalls destruktiv sein.

OpenKubes' akzeptiert **ADR-Platform-000** legt Sicherheitsgrundsätze für den Lebenszyklus fest, nicht Produktionszertifizierungen. Seine geringsten Privilegien, unabhängige Mutations-Behörde, monotone Revokation, Fechten und Beweisanforderungen schränken jedes zukünftige Agentic Operations Design ein.

## Zwei Aufsichtsmuster; eine unabhängig durchgesetzte Grenze

**Human-in-the-Loop (HITL)** beschreibt die konkrete Beteiligung des Menschen an einer Entscheidung. Im derzeit vorgeschlagenen, von OpenKubes ausgehenden Mutationspfad** genehmigt ein geschützter Mensch den *exakt überprüften kanonischen Übergang*, bevor die Policy Authority ihn genehmigen kann (ADR-035). **Human-on-the-Loop (HOTL)** beschreibt die menschliche Steuerung einer vordefinierten Betriebsklasse, kontinuierliche Überwachung und Intervention. **Policy-Bounded Autonomy** ist die technische Eigenschaft, dass Identität, Umfang, Voraussetzungen, Budget und Autoritätsgrenzen unabhängig vom Agenten durchgesetzt werden.

Ein UI `requireApproval` Switch, Prompt, Sandbox, MCP/CMCP Adapter oder Modellausgang ist ** nicht** die maßgebliche Genehmigungs- oder Ausführungsgrenze. Eine gehostete Sandbox kann die Berechnung isolieren, aber sie kann das Recht zur Mutation der Plattform nicht gewähren. Core OpenKubes muss ohne Agenten arbeiten.

[![OpenKubes policy-bounded Autorisierung Architektur — vorgeschlagene Verantwortlichkeiten und zukünftige HOTL Forschung](policy-bounded-autonomy.svg)](policy-bounded-autonomy.svg)

*Konzeptuelle Architektur, kein implementiertes Systemdiagramm. Solider HITL-Fluss stellt das aktuell vorgeschlagene ADR-035-Design dar; der gestrichelte Standing-Mandat-Zweig bleibt nur Forschung. Wählen Sie das Diagramm aus, um es in einem Overlay zu vergrößern, ohne diese Seite zu verlassen (auf GitHub öffnet sich normalerweise das originale SVG).*

## Der derzeit vorgeschlagene Ausführungsvertrag

1. **Untrusted agent or client:** liest explizit scoped, Redacted Diagnostika und reicht eine Anfrage nur für Kandidaten ein. Agentengesteuerte Anmerkungen, Ereignisse oder Kandidatenobjekte dürfen nicht leise zu vertrauenswürdigen Auslösern für privilegierte Controller werden.
2. **Vertrauensaufnahme und Provenienz:** ein vertrauenswürdiger Service authentifiziert den ursprünglichen Anrufer und Mieter, bestätigt die Herkunft außerhalb von agentenbeschreibbaren Feldern und isoliert Kandidatenlager von maßgeblichen Git-Refs und Controller-gewachten Ressourcen.
3. **Kanonicalisierung und Planung:** Ein vertrauenswürdiger, versionsgepinnter Kanonicalizer lehnt mehrdeutige Eingaben, doppelte Tasten, parser-abhängige Darstellungen und nicht unterstützte Schemas ab. Er bestimmt den semantischen Übergang vom maßgeblichen Vorgänger und produziert ein unveränderliches, menschlich-sichtbares Review-Artefakt, das effektive Defaults und materielle Abhängigkeiten widerspiegelt.
4. **Geschützte menschliche Überprüfung (aktueller Pfad):** Genehmigung bindet die Rezensenten-Identität; unveränderlich gemachtes Rezensenten-Artefakt und seine Verdauung; Renderer- und Kanonicalisationsprofilversionen; genaue kanonische Anforderung verdauen, Vorgänger- und angeforderte Revision; und vertrauenswürdige Übergangsidentität. Jede Änderung nach der Rezensenten-Änderung ungültigt die Zulassung. Ein undurchsichtiger Verdau von selbst ist keine sinnvolle Überprüfung.
5. **Unabhängige Policy Authority:** überprüft die geschützten Genehmigungs- und Richtlinienbedingungen, gibt dann eine geschützte Single-Use-Autorisierung heraus, die an den genauen Übergang, Publikum, Gültigkeitsintervall und zulässige Nutzungsanzahl gebunden ist.
6. **Bunded Contract Executor:** überprüft unabhängig die Erteilung, vertrauenswürdige Anfrage verdauen und Zielidentität. Sie fordert dauerhaft die Single-Use-Genehmigung vor jedem möglichen Schreiben, wendet typisierten Betrieb und Feldbeschränkungen an und erzwungen die geprüfte Autorisierung an der Mutationsgrenze. Sie muss **approve A / execute B** auch wenn der Anrufer privilegiert ist ablehnen.
7. **Autoritätsprofil:** akzeptiert bedingt die exakt gewünschte Revision durch einen **atomaren Vergleich-und-Swap des maßgeblichen Annahmerekordes**. Dies macht **nicht** den gesamten Anspruch → Prüfung → Abnahmepipeline atomar. Der Annahmerekord bindet den Übergang und die Autorisierung. `INDETERMINATE` erfordert eine dauerhafte Inspektion und begrenzte Auflösung, nicht blinde Erteilung Wiederholung.
8. **Controller und Evidenz:** CAPI/BYOH, Enablement und GitOps Controller versöhnen den akzeptierten Zustand. Getrennte unabhängige Quellen erfassen Politikentscheidungen, Erteilungsanspruch, Autoritätsakzeptanz, historisches Übergangsergebnis und dynamische Gesundheit. **Acceptance -Execution success ® convergence.**

### Die tatsächliche Identitäts- und Zulassungsgrenze

Frühere Kagent-Experimente fanden heraus, dass Kubernetes-Toolaufrufe als **tool-server ServiceAccount** ausgeführt wurden, nicht notwendigerweise die Agent-Pod-Identität. Gemeinsames Tool-Server-Privileg ist ein potentieller *verwirrter Stellvertreter*. Ein zukünftiges Design muss sicherstellen, dass ein Agent, Werkzeugadapter oder agent-beschreibbarer Trigger keine Mutationsschnittstellen außerhalb des vertrauenswürdigen Zulassungs-/Ausführungspfades erreichen kann. Die Ausführung muss an den autorisierten Betrieb und seinen ursprünglichen Auftraggeber gebunden sein; dies erfordert nicht unbedingt einen neuen Kubernetes-Serviceaccount pro Operation**, sondern eine nachweislich gleichwertige Isolation auf jeder exponierten Strecke. Tests müssen beweisen, dass Agent A die Autorität von Agent B nicht ausüben kann und dass ein nicht vertrauenswürdiger Agent den Kanonizer über direkten Kubernetes, Git, Provider oder anderen Toolzugriff nicht umgehen kann.

Die Zulassungsermächtigung sieht die **tatsächliche Kubernetes-Eingabe-Identität**, typischerweise eine Executorservice-Identität; sie erhält nicht automatisch das ursprüngliche Mandat. Eine geschützte Erteilungs-/Kontextbindung und ein vertrauenswürdiger, unabhängig testbarer Durchsetzungspunkt sind erforderlich. Zu den Kandidatenentwürfen gehören scoped executor identities, ein verifiziertes Berechtigungsgateway und sorgfältig eingeschränkte Impersonierung; **Kubernetes-Impersonation ist keine übergeordnete Anforderung und ein Claim in einem Header ist kein Beweis**. Typierte Festfeld-APIs und unabhängige Objekt-Level/Admission-Validierung müssen verbotene Änderungen wie Pod-Template `serviceAccountName`, Image, Command, Secret Mounts oder privilegierte Containerfelder ablehnen. Stellen Sie sicher, dass der effektive Aufnahmepfad ausfällt und unabhängig überwacht wird.

## Vier Kandidaten-Betriebsmodelle, kein Fortschritt

| Modell | Entscheidungsmodus | Normativer Status |
| --- | --- | --- |
| **A: genaues HITL** | Geschützte menschliche Überprüfung jedes Wirkstoff-Ursprungs kanonischen Übergang | Aktueller vorgeschlagener ADR-035 Pfad |
| *B: asynchrones HITL** | Dauerhafte Warteschlange; gleiche exakte menschliche Zulassung vor Genehmigung | Forschung: Persistenz / Latenz / Erholung ungestört |
| *C: Richtliniengebundenes HOTL** | Ein vom Menschen genehmigtes Scope-Mandat kann die Förderfähigkeit für Einzelzuschüsse für den einmaligen Einsatz festlegen. | **Zukünftige Hypothese; erfordert einen neuen akzeptierten normativen ADR und Sollzustandsabgleich mit ADR-035/042** |
| **D: deterministische Plattform-Automatisierung** | Ein vertrauenswürdiger Controller reagiert auf unabhängig festgelegte Beobachtungen im Rahmen seiner eigenen genehmigten Richtlinie, nicht über eine von einem Agenten stammende Abkürzung | Distinkte Alternative, die einen eigenen gebundenen Trigger- und Sicherheitsvertrag erfordert |

## Vorgeschlagene zukünftige HOTL: Mandate sind nicht Agent RBAC

Ein **Standing Policy Mandat** könnte eine vom Menschen genehmigte, widerrufbare *Eligibility Hüllkurve* beschreiben: Betriebsklasse, unveränderlicher Mieter/Ressourcen-Scope, versionierte Richtlinie, TTL, erlaubte Felder, Bedingungen, Eigentümer, Risiko-/Konkurrenzbudget und Stop-Regeln. Es ist **nicht** eine langlebige Mutationsberechtigung oder permanente RBAC-Zugabe zu einem Agenten. Ein **Single-Use Transition Grant** ist eine eindeutige, eng gebundene Ausführungsberechtigung für einen kanonischen Übergang. Die Ausgabe- und Annahmewege dürfen nicht zulassen, dass ein erteiltes Mandat im Gegensatz zur angegebenen Rassensemantik überdauert wird.

Der künftige ADR muss ** definieren, welche Sicherheitsmerkmale bei verbindlicher Annahme überprüft werden, und eine Linearisierungsanordnung** für Widerruf, Ablauf, Eigentümer-Fechtung, Budgetreservierung und gewünschten Zustand Commit. Nur die Überprüfung des Mandats Gültigkeit vor einer separaten CAS ist anfällig für Zeit-of-Check/Time-of-Use Rennen. Wenn ein ausgewähltes Git-backed oder API-Backed Authority Profile **cannot** Durchsetzung der Bestellgarantie, es muss **nicht Anspruch** zuverlässige Pre-Acceptance Widerruf und darf nicht aktivieren, dass HOTL Modus.

Risiko- und Concurrency-Budgets erfordern **atomare Reservation gegen andere Anwärter innerhalb der jeweiligen Budget-Domäne**, eine explizite Gebühren-/Kommit-/Release-Regel und eine dauerhafte Abgleichung unsicherer Arbeit. Zwei einzelne gültige Zuschüsse können nicht beide einen einzigen verbleibenden Zeitnischen verbrauchen. Timeouts dürfen kein Budget freisetzen, während Effekte noch im Flug sind. Eine einzige globale gemeinsame Transaktion ist eine mögliche Implementierung, **nicht** eine Annahme bestehender ADR-034-Profile.

### Stop, unbestimmte Ergebnisse und die Lebendigkeit Trade-off

Stop hat unterschiedliche Bedeutungen: (a) Einstellung der Aufnahme, (b) Verweigerung neuer Zuschüsse, (c) nicht akzeptierte Operationen an einem nachgewiesenen Punkt zu zäunen, (d) Aussetzung kontrollierbarer Ausführungsschritte und (e) Einleitung einer separat genehmigten Wiedereinziehung, wenn der gewünschte Zustand bereits angenommen ist. Ein Stop UI kann nur bestätigen, was seine Durchsetzung und Beweise beweisen. Eine akzeptierte Kubernetes-Revision kann nicht rückwirkend 'unakzeptiert' werden, und Aussöhnung kann grundsätzlich nicht sofort aufgehoben werden.

Eine neue Entscheidung der Policy Authority über jede **agent-originated** Mutation schafft eine bewusste Abhängigkeit von der Verfügbarkeit: Wenn die Policy Authority oder Widerrufsquelle nicht verfügbar ist, muss die neue agent-driven Authority ausfallen. Routinemäßige operative Lebendigkeit kann unter ausgewählten Umständen durch **unabhängige vorautorisierte deterministische Controller (Modell D)** erhalten bleiben, aber nur, wenn ihre Beobachtungen, Politik und Umfang während des Ausfalls vertrauenswürdig bleiben. Modell D ist kein allgemeiner Bypass oder ein Anspruch auf Immunität gegen Ausfälle.

## Drei Berechtigungsrennen, die Sicherheit bestimmen

Eine zukünftige HOTL-Implementierung muss eine defensible * Autoritative Order* definieren, nicht nur ein kurzes Intervall zwischen der Politikevaluierung und der Annahme von Kubernetes. Betrachten Sie einen Betreiber, der ein Mandat zurückruft, während eine zuvor erteilte Einzelgenehmigung verwendet wird:

| Event-Bestellung | Korrekte Auslegung | Was das System behaupten kann |
| --- | --- | --- |
| **Revolution gewinnt vor der Annahme** | Das ausgewählte Autoritätsprofil muss jede spätere Annahme verweigern, die von dieser widerrufenen Behörde erfasst wird, ** wenn** es einen strengen Widerruf vor der Annahme geltend macht. | `FENCED_PRE_ACCEPTANCE` erst nach der eigentlichen Schreibgrenze eingezäunt und unabhängig geprüft. |
| **Acceptance gewinnt vor Widerruf** | Die akzeptierte gewünschte Revision bleibt maßgeblich; Widerruf verhindert neue Autorisierung, macht aber die vorherige Annahme nicht rückgängig oder storniert Sollzustandsabgleich. | `ACCEPTED_BEFORE_REVOKE`; Wiederherstellung erfordert einen separat autorisierten Übergang. |
| **Der Ausschuss oder die Reaktion ist unbestimmt** | Untersuchen Sie die vollständige unveränderliche Akzeptanz Identität und autoritative Store. Nicht wiederholen Sie einen verbrauchten Zuschuss für einen anderen Übergang, Freigabe Budget vorzeitig oder schließen Ausfall aus einem Timeout. | `INDETERMINATE` / `RECOVERY_REQUIRED`, bis die Beweise das Ergebnis auflösen. |

Der entscheidende Vorbehalt ist, dass **der gewählte Serialisierungsmechanismus noch nicht ausgewählt oder validiert wird**. ADR-034 bietet bedingte Berechtigungsakzeptanz und Übergangskonzepte für einzelne Anwendungen, aber ein CAS im gewünschten Zustand allein überprüft nicht atomar unabhängig gespeicherten Mandat Widerruf, Eigentümer-Epoche oder gemeinsame Risikobudgets. Ein zukünftiges Protokoll muss diese Eigenschaften unter Crash-, Concurrency-, Restaurations- und alternative Schreibbedingungen nachweisen, bevor der HOTL-Pfad aktiviert wird.

### Git-backed und Kubernetes-API-backed Authority sind nicht austauschbare Implementierungen

Eine geschützte Git ref kann bedingt aktualisiert werden, aber ein Ref CAS kann nicht allein durch eine Bestellung gegen Widerruf in einem unabhängigen Sicherheitssystem schreiben. Eine Kubernetes API `resourceVersion` Vorbedingung schützt ebenfalls ein bestimmtes Objekt-Update, keine Cross-Resource-Sicherheitstransaktion. Beide Profile benötigen unabhängig testbare Schutzvorkehrungen gegen Umgehung des akzeptierten Schreibwegs, Stillstand und unsichere Wiederherstellung. Ebenso wenig sollte starke Widerrufssemantik geltend gemacht werden, bis ein maßgeblicher Bestell- und Fechtpunkt für dieses Profil nachgewiesen ist.

Wenn Richtlinien oder aktuelle Sicherheitsdaten nicht verfügbar sind, muss die neue **agent-originated**-Behörde ausfallen. Diese Sicherheitsentscheidung hat eine Verfügbarkeitskosten. Unabhängig autorisierte deterministische Controller können begrenzte Operationen nur dann in einem degradierten Modus beibehalten, wenn ihre eigene Auslösung, Politik, Identität und Fechtung gültig bleiben; sie sind kein allgemeiner Fallback für durch Agenten generierte Anfragen.

## Sechs konkrete Kubernetes-Szenarien

### 1. Routineaufwandsanierung — isolierte Sicherheits-Lab-Hypothese

Ein isoliertes Kagent-Labor schlägt eine periodische Diagnose und eine eng angelegte Pod/Deployment-Reparatur in einer Art Namensraum vor. HOTL ist die überwachte Demonstration des **Experiments**, keine akzeptierte Produktionsausnahme. Die Zielaktion muss feste editierbare Felder, unabhängige Zulassungsprüfungen, eine identitätsgebundene Entscheidung und einen durchsetzbaren Stopp haben. Es kann eine separate, explizit genehmigte *inverse Transition* geben; das bedeutet nicht **** eine billige Aufhebung von Ausweisungen, Rollout-Effekten oder Datenänderungen. Negative Tests umfassen Cross-Namespace-Schreiben, Cross-Agent-Identitäten, direkte Toolserver-API Bypass, geheimer Zugriff, illegale Pod-Template-Felder, widerrufene Bewilligungen und abgestandene Genehmigungen.

### 2. BYOH an Ort und Stelle — genaues HITL

Der Mensch überprüft einen bestimmten Cluster/Machine/Host-Set, Versionsübergang, Ausführungsartefakte, beabsichtigtes Lebenszyklusprofil und Bereitschafts-/Wiederherstellungsvoraussetzungen. Die Ausführung muss mit dem überprüften Artefakt und den geschützten MachineDeployment/MachineSet/Host-Identitäten übereinstimmen; ein abgelehntes oder fehlgeschlagenes Upgrade an Ort und Stelle **muss keinen unbefugten Ersatzfallback** auslösen. No-Replacement Protection bleibt dabei. Recovery oder Austausch erfordert eine eigene autorisierte Überführung und unabhängige Host-Release/Sanitisierungsnachweis. Relevante real-BYOH geschützte E2E-Ergebnisse sind **nicht nachgewiesen** durch den veröffentlichten begrenzten DEV-Spike.

### 3. Austausch einer Machine — gesonderte Behörde

Ersatz ist kein Upgrade-Nebeneffekt. Eine eindeutige geschützte Entscheidung nennt die alte Maschine und Host, erlaubte Ersatzziel, Verfügbarkeitsbeschränkungen, Anbietereffekte und erforderliche unabhängige Host-Reset/Raassignment-Prüfungen. Negative Testversuche CREATE/DELETE mit einem Upgrade-Zuschuss oder dem selbsterklärten sauberen Zustand eines Hosts; beide müssen ohne die eindeutige Ersatzberechtigung verweigert werden.

### 4. Management-Plane-Übergabe — Eigentum vor Aktivierung

Eine von Menschen autorisierte Übergabe muss den vorherigen Besitzer an **alle relevanten Schreibgrenzen** einzäunen: Workload APIs, BYOH Host Aktionen und Provider Schnittstellen. Nur das Herunterfahren alter Controller ist nicht ausreichend gegen einen getrennten/rückkehrenden Eigentümer. Negative Tests verbinden den alten Eigentümer wieder und Versuche schreiben. Ein Zielbesitzer bleibt unter Quarantäne, wo effektive Fechten unüberprüfbar ist; integrierter grenzüberschreitender Nachweis ist noch offen.

### 5. Katastrophenerholung — aktuelle Autorität überlebt alte Schnappschüsse

Wiederherstellen Sie eine Sicherung, die dem Widerruf und der Erteilung des Verbrauchs vorausgeht. Vor dem normalen Zugriff und der Aussöhnung, stellen Sie aktuelle Sicherheit Tatsachen ** unabhängig von der Snapshot des wiederhergestellten Clusters** oder unabhängig ungültig betroffenen Behörde. Widerruf, pensionierte Identitäten, verbrauchte Zuschüsse und Eigentumsepochen dürfen nicht zurückrollen. Relevante Aufzeichnungen und manipulationssichere Beweise erfordern eine entsprechend unabhängige Wiederherstellung/Kompromiss Domain; ihr exaktes Speicherdesign ist ungelöst. Unabhängig erkennen abwesende oder erniedrigte Durchsetzung, nicht nur fehlende Leugnungen. Wenn Frische/Fechtung nicht nachgewiesen werden kann, Quarantäne und folgen autorisierten Verwertungsverfahren.

### 6. Clusterzerstörung — genaue menschliche Überprüfung und unabhängiger Abwesenheitsnachweis

`DeleteCluster` erfordert eine geschützte Genehmigung des genauen Ziel- und Retentions-/Providerbereichs. Atomische Akzeptanz von `DESIRED_ABSENT` macht Abwesenheit *wünscht*; nur Bereinigungsprüfung stellt `CONFIRMED_ABSENT` fest. Finalizer-Fortschritt, Anmeldeinformationen, externe Ressourcen und Terminalnachweise überleben die Entfernung des Top-Level-Objekts. Ein erfolgreiches API-Antwort oder fehlendes Kubernetes-Objekt ist kein Beweis für Infrastrukturzerstörung.

## Beweis und Reife: was bewiesen ist, und was nicht

Das Kagent Art Security-Lab PoC ist **im Fortschritt**. Ergebnisse aus früheren Toolserver-Experimenten führen negative Tests, können aber nicht als neuer Beweis dienen. Der Status eines Labortests ist **PASS / FAIL / NOT PROVEN** gegen genaue Komponentenversionen, Identitäten und Artefakte; ein Labor PASS genehmigt niemals die Produktion HOTL. Verwandte Architekturforschung untersucht Risikoakzeptanz, asynchrone Zulassung, begrenzter Stand der Mandate und deterministische Automatisierung. ADR-030s beschränkte DEV-Profilnachweis stellt keine allgemeine BYOH Upgrade, Recovery oder HOTL E2E Garantien her.

Für einen Antrag auf Herstellung eines Deployment-Profils ist **Erfordernis → Durchsetzungspunkt → positive/negative Tests → versionsgebundene Nachweise → Scoped-Zulassung** erforderlich. Eine Politik, die ohne unabhängige Erkennung stillschweigend deaktiviert werden kann, erfüllt nicht die Anforderungen von ADR-000. Unbeprüfte Ansprüche bleiben NICHT PROVEN, nicht angenommen PASS.

## Veröffentlichungsgrenze und nächste Forschung

Das diesem Entwurf beigefügte Diagramm zeigt **logische Verantwortlichkeiten**, nicht eine implementierte Servicetopologie. Der zukünftige HOTL-Pfad wird bewusst gestrichelt und etikettiert **NUR ERFORDERLICH - NEUE ADR-ANFORDERUNGEN**. Ein konformes Design benötigt noch ein explizites Authority Profile Protokoll für gleichzeitige Budgetreservierungen, Widerrufsbestellung bei Annahme, identitätsgebundene Zulassung und restaurieren-unabhängige Sicherheit Fakten. Die bestehenden ADR-035/042 Anforderungen müssen durch eine akzeptierte normative Änderung ** vor** Agent-originierte HOTL Mutationen zu einer zugelassenen Plattformoption zusammengeführt werden.

**Das Ziel ist nicht die maximale Autonomie; es ist die höchstmögliche sichere Übertragung von explizit genehmigter operativer Verantwortung.**

Diese Veröffentlichung erklärt eine vorgeschlagene Architektur und ihre ausdrücklichen Nachweispflichten. Sie gibt nicht** eine laufende Mandatsgenehmigung, die Produktion HOTL, einen ausgewählten Autorisierungsspeicher oder eine erfolgreiche End-to-End-Widerrufs-/Restore-Durchsetzung bekannt.

> Menschen regieren. Richtlinien beschränken. Maschinen ausführen. Beweise bestätigen.

### Bezugnahmen und Grenzen

- [Security Erste Einführung](https://openkubes.org/architecture/security-first/) und [akzeptiert ADR-Platform-000](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-000-security-first.md) – architektonische Prinzipien, nicht Deployment-Zertifizierung.
- [ADR-Platform-030](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-030-control-plane-execution-model.md), [031X](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-031-ok-mgmt-disaster-recovery.md), [034](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-034-ok-up.md), [035](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-035-hybrid-intent-and-control-plane-execution.md), [042](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-042-openshell-hosted-external-agentic-operations.md) — vorgeschlagene Ausführungs-/Agenten-/Wiedereinziehungsverträge, sofern sie nicht später einzeln angenommen werden.
- In Verbindung stehende interne Architekturforschung und ein isoliertes Kagent Security Labor sind im Gange; weder genehmigt Produktionsautonomie. Öffentliche Erkenntnisse werden hier verknüpft werden, wenn verfügbar.

*Forschungsumfang: Dieses Papier beansprucht keine betriebliche Produktionszertifizierung oder eine abgeschlossene HOTL E2E-Validierung.*
