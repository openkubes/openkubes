# Lernen Sie von BEAM. Bauen Sie auf OpenKubes.

<p class="ok-editorial-dates"><span>Veröffentlicht: <time datetime="2026-10-29">2026-10-29</time></span> <span class="ok-editorial-dates__separator" aria-hidden="true">·</span> <span>Zuletzt aktualisiert: <time datetime="2026-10-29">2026-10-29</time></span></p>

*Was Erlang/OTP uns über fehlertolerante agentische Operationen beibringen kann*

*OpenKubes Architekturexploration · Oktober 2026*

> **Status: Architekturexploration — keine Ankündigung zur Umsetzung.** Die folgenden Muster sind Vorschläge zur Bewertung. OpenKubes hat sich nicht verpflichtet, Erlang, Elixir oder die BEAM-Laufzeit anzunehmen, und der vorgeschlagene Agent Operation Supervisor ist kein Anspruch auf eine bestehende Produktionskapazität.

## Intelligente Agenten sind nicht automatisch zuverlässige Bediener

KI-Agenten werden besser in der Untersuchung von Fehlern, Interpretation Telemetrie, und schlägt Infrastrukturänderungen. Aber ein guter Vorschlag ist nur der Anfang.

Stellen Sie sich einen Agenten vor, der eine Änderung des Einsatzes vorschlägt. Ein Mensch genehmigt die genaue Änderung, die Richtlinie genehmigt sie und ein vertrauenswürdiger Executor beginnt mit der Arbeit. Dann stürzt der Executor ab. Kubernetes startet seinen Pod neu.

Ist die Änderung passiert? Wurde sie teilweise angewendet? Ist ein Retry Safe? Ist die Autorisierung abgelaufen? Welche Beweise würden einen Operator das Ergebnis überprüfen lassen?

Diese Fragen werden nicht durch ein fähigeres Sprachmodell gelöst. Es handelt sich um Fragen über **Fault Isolation, Überwachung, Autorität und dauerhaften Zustand**.

Hier hat uns ein älteres Ökosystem etwas zu lehren.

** Lernen Sie von BEAM. Bauen Sie auf OpenKubes.**

## Die Idee im Klartext: ein Vorgesetzter für den Arbeiter

Stellen Sie sich OpenKubes als Workshop vor:

- **Der KI-Agent ist der Berater.** Er bemerkt, dass eine Anwendung kämpft und schlägt vor, ihre Speichereinstellungen zu ändern.
- **OpenKubes ist der verantwortliche Manager.** Es überprüft die Regeln, die genaue vorgeschlagene Änderung und ob die erforderliche Genehmigung vorhanden ist.
- **Der Läufer ist der Arbeiter.** Er führt die autorisierte Operation durch.
- **Kubernetes läuft die Werkstattausrüstung.** Es hält Workloads laufen und kann einen abgestürzten Läufer neu starten.

Stellen Sie sich vor, der Läufer stürzt auf halbem Weg durch den Wechsel.

Kubernetes kann den Läufer wieder starten. Großartig! **Aber ein neu gestarteter Arbeiter weiß nicht selbst, ob der vorherige Arbeiter den Job bereits beendet hat.**

Wenn wir blind die Änderung wiederholen, können wir unbeabsichtigte Nebenwirkungen verursachen. Wenn wir davon ausgehen, dass es gelungen ist, können wir die Anwendung in einem gebrochenen Zustand verlassen.

Das ist die fehlende Frage, die wir untersuchen wollen: **Wer überwacht die Operation, nicht nur den Prozess?**

Ein vorgeschlagener *Agent Operation Supervisor* würde wie eine sorgfältige Teamführung handeln:

1. **Überprüfen Sie, was passiert ist.** Schauen Sie sich den dauerhaften Betriebsrekord und den tatsächlichen Zustand der verantwortlichen Kubernetes-Controller an.
2. ** Wiederholen Sie die Arbeit nicht blind.** Wenn die angeforderte Änderung bereits stattgefunden hat, notieren Sie dieses Ergebnis, anstatt es erneut anzuwenden.
3. **Weiter nur, wenn sicher und autorisiert.** Wenn das Ergebnis unklar ist, oder eine erneute Genehmigung erforderlich ist, stoppen Sie und fragen Sie nach einer menschlichen Überprüfung.
4. ** Lassen Sie Beweise.** Nehmen Sie auf, was beobachtet wurde, welche Entscheidung getroffen wurde und warum.

Das bedeutet nicht, dass ein AI-Agent die Erlaubnis erteilt, Korrekturen improvisieren zu dürfen. Der Supervisor, den wir bewerten wollen, ist **deterministisch**: Er folgt expliziten Verträgen, Richtlinien und Verwertungsregeln.

> **In einem Satz:** Wir wollen, dass OpenKubes den KI-initiierten Infrastrukturbetrieb auch dann sicher hält, wenn Arbeiter abstürzen, Netzwerke scheitern oder die Ergebnisse unsicher sind.

Deshalb betrachten wir BEAM: Nicht weil OpenKubes eine neue Programmiersprache braucht, sondern weil das Erlang/OTP-Ökosystem jahrzehntelang gelernt hat, Fehler einzudämmen und Fehlprozesse zu überwachen.

## Warum BEAM?

Die virtuelle Maschine BEAM macht Erlang und Elixier. Erlang/OTP etablierte einen gut entwickelten Ansatz für konkurrenzfähige und belastbare Dienstleistungen, die sich um unabhängig laufende Prozesse, asynchrone Message-Passing und Supervisors, die Kinderprozesse überwachen, zusammensetzen.

OTP-Überwachungsstrategien umfassen `one_for_one`, `one_for_all`, und `rest_for_one`. Sie definieren, welche Prozesse nach einem Ausfall neu gestartet werden. Restart-Intensitätsbegrenzungen verhindern einen endlosen Crash/Restart-Zyklus. Siehe [Offizielle Erlang/OTP-Überwachungsdokumentation](https://www.erlang.org/doc/system/sup_princ.html).

Das sind keine KI-spezifischen Ideen. Genau das ist ihre Anziehungskraft: Infrastrukturbetrieb braucht eine zuverlässige Fehlerbehandlung, ob ein KI-Agent einen Vorschlag initiiert hat oder nicht.

Aber es gibt eine wesentliche Unterscheidung:

> **Die Wiederaufnahme eines Arbeitnehmers ist nicht dasselbe wie die sichere Wiederholung eines Infrastrukturbetriebs.**

Ein BEAM Supervisor kann einen fehlgeschlagenen Prozess neu starten. Ein Kubernetes Pod kann auch neu gestartet werden. Auch kein Neustart allein stellt fest, ob ein entfernter Nebeneffekt aufgetreten ist, ob eine Operation wiederholt werden kann oder ob die ursprüngliche Autorisierung gültig bleibt.

## Wo BEAM Ideen OpenKubes treffen könnten

Der [OpenKubes Agentic Operations Reference Architecture](./agentic-operations-reference-architecture.md) schlägt eine klare Trennung der Verantwortung vor:

**AI denkt. OpenKubes führt aus. Beweise beweisen.**

Agenten interpretieren Informationen und bereiten ** nicht-autoritative Kandidatenvorschläge vor**. Die vertrauenswürdige Plattform validiert und kanonischisiert den beantragten Übergang. Menschliche Überprüfung und unabhängige politische Autorisierung regeln, ob diese genaue Änderung stattfinden kann. Bestehende Controller bleiben die Eigentümer der Sollzustandsabgleich. Beweise werden unabhängig von dem, was der Agent behauptet, bewertet.

Fehlertolerante agentische Operationen sollten diese Grenzen stärken, nicht umgehen.

| BEAM / OTP-Prinzip | Mögliche OpenKubes-Interpretation | Wichtige Einschränkung |
| --- | --- | --- |
| Unabhängige Prozesse | Trennen Sie Mitarbeiter und Agentensitzungen durch Arbeitsbelastung oder Vertrauensgrenze | Go-Goroutinen allein sind **nicht** äquivalent zu isolierten BEAM-Prozessen |
| Nachricht übergeben | Getippte, versionierte Betriebs- und Statusverträge verwenden | Nachrichten erfordern Provenienz-, Validierungs-, Bestell- und Deduplikationsregeln |
| Überwachung von Bäumen | Trennen Sie einen deterministischen Betriebsleiter von Ausführungs-Workern | Neue Entscheidungen müssen externe Nebenwirkungen berücksichtigen |
| Intensität neu starten | Einführung begrenzter Retries, Rückgriff und Eskalation | Einige Operationen dürfen nie blind nachgeforscht werden |
| Störungsbegrenzung | Halten Sie einen ausfallenden Agenten oder Betrieb davon ab, unabhängige Arbeitsräume zu entwürdigen | Die Isolierung muss Identität, Anmeldeinformationen, Kapazität und Mietdauer umfassen. |
| Explizite Rückforderung | Rekonstruieren Sie den Betriebsstatus aus maßgeblichen Beobachtungen | Ein prozess-lokales Postfach oder ein flüchtiger Zustand ist nach einem Absturz nicht ausreichend |

Das nützlichste Lernen ist **nicht**, um OTP wörtlich zu reproduzieren. Es ist, die gleiche Absicht mit den Primitiven auszudrücken, die bereits in unserer Plattform vorhanden sind: Go-Services, langlebige Betriebsaufzeichnungen, Kubernetes APIs, Controller und gebundene Executorverträge.

## Ein Gedankenexperiment: Der Vollstrecker scheitert mitten in der Operation

Betrachten Sie eine hypothetische Operation, um eine von Kubernetes verwaltete Ressource zu aktualisieren.

1. Ein Agent erzeugt einen Kandidaten. Er erhält keine direkte Clustermutationsautorität.
2. Die vertrauenswürdige Plattformlogik löst den genauen semantischen Übergang, stellt ihn zur menschlichen Überprüfung vor und bewertet die Politik.
3. Eine beschränkte, einmalige Genehmigung erlaubt es dem vertrauenswürdigen Vollstrecker, auf den genehmigten Übergang zu reagieren.
4. Der Executor reicht die Änderung ein, stürzt aber ab, bevor er ein Terminalergebnis aufnimmt.
5. Kubernetes startet den Executor neu.

**Was sollte als nächstes passieren?**

Eine naive Implementierung wiederholt sofort Schritt 4. Ein sichereres Design rekonstruiert zunächst, was tatsächlich aus dem autoritativen Zustand und dem fortbestehenden Ausführungsrekord passiert ist.

Der vorgeschlagene **Agent Operation Supervisor** wäre eine *logische*, deterministische Komponente — kein zweiter KI-Agent und nicht unbedingt ein separater Mikroservice.

- die Betriebskennung, die erwartete Überarbeitung, den Berechtigungsumfang und den beobachteten Ressourcenzustand zu korrelieren;
- unterscheiden **nicht begonnen**, **in Bearbeitung**, **angenommen**, **abgeschlossen**, **versagt** und **ausgegangen unbekannt**, anstatt einen Timeout als Nachweis für Misserfolge zu behandeln;
- das Ergebnis mit den bereits bestehenden verantwortlichen Verantwortlichen in Einklang zu bringen und maßgebliche Bemerkungen abzugeben;
- eine Fortsetzung nur dann zulassen, wenn der Betriebsvertrag sie ausdrücklich unterstützt;
- eskalieren mehrdeutige oder nicht wiederholbare Ergebnisse für die menschliche Überprüfung;
- Aufzeichnungen über die Entscheidung, einschließlich der Gründe, warum eine Wiederholung erlaubt, blockiert oder unnötig war.

Ein Neustart darf keine abgelaufene oder verbrauchte Autorisierung wieder abspielen. Wenn die beabsichtigte Aktion eine neue Autorität benötigt, muss die Plattform sie über den vertrauenswürdigen Review- und Policy-Pfad erhalten. Idempotenzschlüssel und Deduplizierung helfen, garantieren aber nicht auf magische Weise genau einmalige Effekte über externe Systeme hinweg.

Es gibt keine Abkürzung um diese Semantik herum.

## Leihen Sie sich die Aufsichtseinstellung, keine neue Laufzeit

Könnte OpenKubes einen Supervisor in Erlang oder Elixir implementieren? Möglicherweise. BEAM kann für Systeme mit einer großen Anzahl von unabhängig überwachten Akteuren und anspruchsvollen Anforderungen an die Übereinstimmung wertvoll sein.

Aber jede zusätzliche Laufzeit führt zu Kosten: Betriebskompetenz, Bereitstellung und Supply-Chain-Management, Beobachtbarkeitsintegration, Sicherheitsüberprüfung, Vertragsübersetzung und eine weitere Produktionsausfalldomäne.

Wir haben bereits eine Go- und Kubernetes-orientierte Architektur. Bevor wir BEAM hinzufügen, sollten wir uns fragen, ob ein schmaler, deterministischer Go-native Prototyp die benötigten Eigenschaften demonstrieren kann.

** Unsere erste Präferenz ist es, OTP-Designprinzipien zu leihen, nicht um bestehende OpenKubes-Komponenten neu zu schreiben.**

Dies steht auch im Einklang mit dem Kernprinzip OpenKubes: **Verträge über Komponenten**. Autorität und Nachweise der Plattform sollten unabhängig von der gewählten Implementierungstechnologie bleiben.

## Was wir vorschlagen zu testen

Nach W-JAX 2026 schlagen wir einen Timeboxed **Architecture Spike** vor – keine Produktverpflichtung.

Das primäre Experiment: Beenden Sie einen Ausführungs-Worker, nachdem eine Mutation eingereicht wurde, starten Sie sie neu und bestimmen Sie, ob es das richtige Ergebnis rekonstruieren kann, ohne Nebenwirkungen zu duplizieren oder Governance zu umgehen.

Ein minimaler Nachweis des Konzepts sollte Folgendes enthalten:

1. **Crash Recovery:** ein unterbrochener Arbeiter kann den Betriebszustand aus dauerhaften, maßgeblichen Informationen rekonstruieren.
2. **Sichere Fortsetzung:** wiederholte Nachrichten oder Worker-Neustarts können keine unbeabsichtigten wiederholten Mutationen verursachen.
3. **Genehmigungsintegrität:** die genehmigte semantische Änderung und Zulassungsbedingungen bleiben verbindlich; Verwertung kann nicht stillschweigend die Autorität erweitern.
4. *Failure Containment:** Retry Budgets und Eskalation verhindern, dass eine einzelne Ausfalloperation nicht miteinander in Verbindung stehende Arbeit destabilisiert.
5. **Evidenz:** das Endergebnis und jede Rückforderungsentscheidung kann unabhängig überprüft werden.

Wir werden diesen Go/Kubernetes-native Ansatz nur dann mit einer optionalen BEAM-basierten Alternative vergleichen, wenn Beweise eine konkrete Lücke zeigen, die BEAM füllen könnte.

Der Spike sollte mit einer dokumentierten **go/no-go Entscheidung** enden, nicht mit einer automatischen Verpflichtung zum Aufbau eines neuen Teilsystems.

## Wer überwacht die AI-Agenten?

Fehlertolerante Ausführung ist nur ein Teil der größeren Frage.

Da Agenten autonomer werden, können sie Probleme diagnostizieren, Spezialagenten koordinieren und Strategien zur Wiederherstellung vorschlagen. Ein Supervisor für *diese Prozesse* ist nützlich, aber er sollte nicht ein unkontrollierter Superagent mit freiem Clusterzugang werden.

Die Trennung gilt immer noch:

- **AI kann begründen und vorschlagen.**
- **Vertrauliche Politik und genehmigte Behörde bestimmen, was zulässig ist.**
- **Deterministische Ausführung und bestehende Controller führen gebundene Änderungen durch.**
- **Unabhängige Beweise belegen, was passiert ist.**

Die Autonomie sollte nur dann zunehmen, wenn die Grenzen verständlich, prüfbar und durchsetzbar bleiben.

## Eine Einladung für alle Gemeinschaften

Diese Exploration wurde zum Teil durch ein Gespräch bei **Sovereign Cloud Days 2026 in Saarbrücken** inspiriert, wo wir mit **Alistair Woodman**, einem Vorstandsmitglied der Erlang Ecosystem Foundation, verbunden waren.

Wir würden einen technischen Austausch zwischen Erlang/Elixir-Praktikern und den Kubernetes-, Plattform-Engineering- und AI-Agenten-Gemeinschaften begrüßen.

Eine Frage für ein gemeinsames Treffen:

> **Können wir Erlang-Grade Fehlertoleranz Denken zu KI-gesteuerten Infrastrukturbetrieb bringen, ohne die BEAM-Laufzeit zu übernehmen?**

Wir denken, dass die Frage zu untersuchen wert ist — offen, pragmatisch und mit Arbeitsausfallszenarien anstatt Architekturdiagramme allein.

** Lernen Sie von BEAM. Bauen Sie auf OpenKubes.**

---

### Literaturhinweise

- [Erlang/OTP — Aufsichtsverhalten](https://www.erlang.org/doc/system/sup_princ.html)
- [Erlang/OTP — Supervisor-Modul](https://www.erlang.org/doc/apps/stdlib/supervisor.html)
- [OpenKubes — Agentische Operationen Referenzarchitektur](./agentic-operations-reference-architecture.md)
- [OpenKubes — Entscheidungen über die öffentliche Architektur](https://github.com/openkubes/openkubes/tree/main/architecture/decisions)
