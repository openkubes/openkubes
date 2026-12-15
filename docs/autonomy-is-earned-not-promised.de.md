# Autonomie wird nicht versprochen, sondern verdient.

*Arash Kaffamanesh · R2.3 · Entwurf zur Website-Integration*

> Die nächste große Vision unserer Branche ist Infrastruktur, die sich mit Hilfe von KI selbst betreibt. Wir teilen diese Vision. Doch Autonomie darf kein Versprechen sein. Sie muss durch nachvollziehbare Entscheidungen, kontrollierte Ausführung und überprüfbare Ergebnisse verdient werden.
>
> Genau dafür entwickeln wir Kubernautic.
>
> **AI Thinks. Infrastructure Executes. Evidence Proves.**

Kubernetes wird nachgesagt, sich selbst zu heilen. Wer Kubernetes betreibt, weiß: Das stimmt nur zum Teil. Nicht die KI verdient sich Vertrauen, sondern jede einzelne Maßnahme verdient sich ihre Ausführungsberechtigung, nachweisbar.

## Self-Healing: ein Versprechen mit Kleingedrucktem

Kubernetes stellt einen deklarierten Zustand wieder her. Stürzt ein Container ab, startet ihn das Kubelet neu, sofern die Restart-Policy dies vorsieht. Fällt ein Node aus, können die betroffenen Pods auf anderen Nodes neu eingeplant werden, sofern Kapazität, Speicherbindungen und Scheduling-Regeln das zulassen. Das ist wertvoll, aber es ist keine Heilung der eigentlichen Ursache.

Kubernetes fragt nicht, warum etwas schiefgeht. Ein Container im CrashLoopBackOff wird mit wachsenden Pausen immer wieder gestartet, ohne dass jemand die Ursache sucht. Eine fehlerhafte Konfiguration kann zuverlässig immer wieder hergestellt werden. Und gefährliche Fehler können unsichtbar bleiben: Das System meldet „gesund“, während Nutzer längst merken, dass etwas nicht stimmt.

Jedes Betriebsteam kennt diese Lücke. Sie wird nachts um drei von Menschen geschlossen, mit Erfahrung, Logs und viel Kontextwissen.

## Autonomie scheitert nicht an der Technik, sondern am Vertrauen

Einen KI-Agenten, der Pods neu startet oder ein Deployment zurückrollt, kann man heute in wenigen Wochen bauen. Die eigentliche Frage ist eine andere: Würden Sie ihn nachts in Ihrer Produktion handeln lassen?

Die Antwort hängt nicht allein davon ab, wie klug das Modell ist. Sie hängt davon ab, ob Sie nachvollziehen können, was es getan hat, warum es das getan hat und ob es geholfen hat. Eine Blackbox, die selbst entscheidet, ist für Unternehmen mit Verantwortung für kritische Systeme keine Option.

Vertrauen ist keine Eigenschaft eines Modells. Vertrauen entsteht durch Nachweis.

## Evidence Proves: Architekturprinzip und Geschäftsmodell

Kubernautic folgt einem Architekturprinzip: **AI Thinks. Infrastructure Executes. Evidence Proves.** Es ist kein bloßer Slogan, sondern legt fest, wer im System was darf. Die folgenden Prinzipien beschreiben unsere Zielarchitektur, nicht durchgängig bereits verfügbare Funktionen.

- **AI Thinks:** Die KI analysiert, bildet Hypothesen und schlägt Maßnahmen vor.
- **Infrastructure Executes:** Ausgeführt wird deterministisch, über definierte, versionierte und freigegebene Runbooks. Die KI improvisiert keine Befehle in Ihrer Produktion.
- **Evidence Proves:** Technische Aussagen werden auf verfügbare Evidence zurückgeführt. Sie wird zum Untersuchungszeitpunkt als nachvollziehbarer Snapshot gesichert und um spätere Beobachtungen ergänzt. Fehlende oder widersprüchliche Belege werden kenntlich gemacht.

Jede Untersuchung soll dabei ausdrücklich Befunde, Hypothesen und verifizierte Ergebnisse trennen, in einer nachvollziehbaren Kette: Finding, Investigation, Reasoning Evidence, Verification, Human Decision. Was nicht belegt ist, wird als unbelegt gekennzeichnet. Was nicht erfasst wurde, etwa ein Log jenseits der Aufbewahrungsfrist, wird nicht nachträglich als vorhanden dargestellt. Unvollständige Evidence wird später auch ein Grund sein, eine Maßnahme nicht auszuführen.

Die Zielarchitektur sieht dafür keine geteilte Plattform vor, sondern eine dedizierte Installation pro Kunde, mit getrennter Evidence-Speicherung und explizit geregelten Zugriffen und Datenflüssen.

Darum ist Evidence Proves für uns mehr als ein Feature. Wir wollen keine „Intelligenz“ verkaufen. Unser Ziel sind überprüfbare Betriebsentscheidungen.

## Aus Fehlern lernen: dort, wo das Wissen heute verloren geht

Wer aus Incidents lernen will, stößt schnell auf ein unbequemes Problem: Viele Incidents sind unzureichend dokumentiert.

Die Praxis kennt jedes Betriebsteam. Bei einem Prio-1-Incident klingelt das Telefon, alle arbeiten am Problem, und niemand legt ein Ticket an. Wenn überhaupt, entsteht es danach, unter Zeitdruck. Ursache und Lösung stehen dann in einer Zeile: „Pod neu gestartet, läuft wieder.“ Was wirklich passiert ist, welche Evidence es gab und welche Schritte geholfen haben, bleibt in Köpfen und Chat-Verläufen.

Ein System, das nur aus solchen Tickets lernen will, lernt wenig. Und es lernt das Falsche, wenn es die dünnen Notizen für die Wahrheit hält.

Kubernautic soll deshalb nicht auf bessere Disziplin beim Dokumentieren setzen, sondern den Menschen diese Arbeit abnehmen. Ziel ist es, bei erkannten Störungen automatisch die verfügbare Evidence zu sichern: Zustand der Ressourcen, Ereignisse, Logs, letzte Änderungen. Während des Incidents soll festgehalten werden, was sich im Cluster verändert, etwa Rollouts, Neustarts und Konfigurationsänderungen. Daraus entsteht ein strukturierter Incident-Entwurf: Symptom, Evidence, beobachtete Maßnahmen, Ursachenhypothese.

Das Team schreibt dann nicht mehr von Grund auf, sondern prüft und korrigiert einen Entwurf, solange die Erinnerung frisch ist. Das soll den Dokumentationsaufwand senken und die Qualität der Nachbereitung verbessern. Vorhandene Tickets in Jira bleiben wertvoll als Startwissen, aber sie sind nicht mehr die einzige Quelle.

Einen Ausgangspunkt dafür gibt es bereits. Der [OpenKubes Knowledge Graph](https://kubernauts.de/en/openkubes/openkubes_knowledge_graph_force_layout.html) macht sichtbar, wie unsere Architektur entstanden ist: welche Entscheidungen wir getroffen haben, warum, und wie Architekturentscheidungen, Komponenten und Engineering-Historie zusammenhängen. Er ist ein Architektur-Gedächtnis, kein validierter Speicher für Betriebswissen, und er gibt KI-Agenten bewusst keine operative Befugnis. Sein Prinzip übernehmen wir: Das Gedächtnis liegt in Git, das Wissen entsteht aus den Beziehungen.

Für den Betrieb soll daraus ein Lernkreislauf werden, in dem bestätigte Incidents mit Symptomen, Ursachen, Evidence, Maßnahmen und Ergebnissen verknüpft sind. Wir planen ihn in acht Schritten:

1. **Erfassen:** Bei einer Störung wird die verfügbare Evidence gesichert, und die Veränderungen im Cluster werden protokolliert.
2. **Entwerfen:** Daraus entsteht ein strukturierter Incident-Entwurf.
3. **Bestätigen:** Ein Mensch prüft und korrigiert den Entwurf. Er bestätigt Ursache und Lösung oder hält ausdrücklich fest, dass die Ursache unbekannt bleibt. Auch das ist Wissen.
4. **Verknüpfen:** Der bestätigte Fall fließt in den Graphen.
5. **Vorschlagen:** Für wiederkehrende Muster schlägt die KI eine Regel vor: wann sie greift, was vorher geprüft wird, welche Maßnahme folgt, wie verifiziert und wie zurückgerollt wird. Die Regel ist versionierter Code.
6. **Mitlaufen (Shadow Mode):** Die Regel greift nicht ein. Bei jedem relevanten Fall hält sie fest, was sie empfohlen hätte, und vergleicht es mit unabhängig bewerteten Fällen und dem Vorgehen des Teams.
7. **Freigeben:** Erst wenn die Freigabekriterien erfüllt sind, gibt ein Mensch die exakte Regelversion für die nächste Stufe frei.
8. **Verifizieren:** Jede Ausführung wird gegen die Service-Ziele geprüft und fließt als neuer Fall zurück. Schlägt eine Verifikation fehl, wird die operative Ausführungsberechtigung der Regel suspendiert.

Der Shadow Mode ist der Kern dieses Kreislaufs, aber er beweist nicht alles. Wir unterscheiden drei Ebenen:

- **Diagnosequalität:** Erkennt die Regel passende Situationen und ihre Ursachen? Das kann der Shadow Mode messen.
- **Empfehlungsqualität:** Wäre die vorgeschlagene Maßnahme zulässig, sinnvoll und risikoarm gewesen? Auch das lässt sich im Shadow Mode bewerten, im Vergleich mit Expertenurteil und tatsächlichem Vorgehen.
- **Wirksamkeit:** Hat eine ausgeführte Maßnahme das Problem gelöst, ohne neuen Schaden anzurichten? Das belegen erst kontrollierte Tests und später freigegebene Ausführungen mit geprüftem Ergebnis.

Eine einzige „Trefferquote“ reicht dafür nicht. Eine Regel, die selten eingreift und dann fast immer richtig liegt, kann trotzdem die meisten relevanten Störungen übersehen. Gemessen werden deshalb auch Fehlalarme, übersehene Fälle und Situationen, in denen eine Maßnahme unzulässig gewesen wäre. Die Empfehlung selbst entsteht nur aus der Evidence, die zum Entscheidungszeitpunkt verfügbar war. Spätere Erkenntnisse dürfen helfen, sie unabhängig zu bewerten, fließen aber nie in die ursprüngliche Empfehlung ein. Und die Fälle, an denen eine Regel entwickelt wurde, taugen nicht zugleich als ihr unabhängiger Nachweis.

So fängt der Shadow Mode auch eine typische Falle ab: Dasselbe Symptom kann verschiedene Ursachen haben. Eine Regel, die bei ähnlich aussehenden, aber anders gelagerten Fällen danebenliegt, steigt nicht auf.

Der Mensch bleibt dabei derjenige, der koordiniert und entscheidet. Die KI übernimmt, was Menschen unter Druck liegen lassen: dokumentieren, verknüpfen, Muster finden, Vorschläge machen, Ergebnisse messen. Das Team bestätigt Ursachen und gibt Lösungen frei.

Dabei gilt ein Grundsatz, der uns wichtig ist: **Wissen kann wachsen, ohne dass operative Befugnisse automatisch wachsen.** Jeder bestätigte Fall kann erweitern, was Kubernautic weiß. Was Kubernautic tun darf, erweitert nur eine ausdrückliche, qualifizierte Freigabe.

## Der Autonomie-Pfad: verdient, nicht versprochen

Kubernautic soll Autonomie nicht pauschal vergeben, sondern für eine konkrete Maßnahme in einem konkreten Kontext. Ein Pod-Neustart in einer Entwicklungsumgebung ist etwas anderes als derselbe Neustart bei einer produktiven, zustandsbehafteten Anwendung. Fehlerklasse, Maßnahme und Ausführungskontext bestimmen gemeinsam die Stufe. Heute arbeitet Kubernautic auf Stufe L0, L1 ist in Entwicklung, L2 bis L4 beschreiben unsere Zielarchitektur.

| Stufe | Fähigkeit | Reifegrad |
| --- | --- | --- |
| L0 | Beobachten: Evidence sammeln, Zustand erklären | Early Access |
| L1 | Empfehlen: Diagnose mit Beleg; Mensch entscheidet | In Entwicklung |
| L2 | Mit Freigabe: Runbook nach Freigabe je Aktion ausführen | Ziel |
| L3 | Selbst handeln: freigegebene Runbooks; Mensch überwacht | Ziel |
| L4 | Parameter anpassen, nur in genehmigten Grenzen | Ziel |

*Autonomie-Pfad · fünf Stufen, vergeben je Fehlerklasse, Maßnahme und Ausführungskontext. Bei fehlgeschlagener Verifikation wird die Ausführung suspendiert.*

Eine Maßnahme steigt erst auf, wenn versionierte Freigabekriterien erfüllt sind:

- belegte Diagnose- und Empfehlungsqualität auf ausreichender, unabhängiger Fallbasis
- definierter Wirkungsradius und explizite Berechtigungsgrenzen
- kontrollierte Tests, auch mit negativen und fehlerhaften Szenarien
- Verifikation der Service-Ziele nach der Ausführung
- Rollback oder nachgewiesen sichere Fehlerbehandlung
- auditierbare Freigabe der exakten Regelversion

Die Freigabe einer Regel erweitert nie automatisch die Kubernetes-RBAC-Rechte oder andere technische Berechtigungen. Schlägt eine Verifikation fehl, wird die operative Ausführungsberechtigung der betroffenen Regel sofort suspendiert. Ihr Wissen bleibt erhalten, sie handelt nur nicht mehr. Eine erneute Freigabe verlangt Ursachenanalyse und Requalifikation.

Ab Stufe 3 arbeitet der Mensch on the loop statt in the loop. Er gibt nicht mehr jede Aktion frei, sondern legt Scopes, Budgets und Grenzen fest, überwacht und kann jederzeit eingreifen. Gerufen wird er bei Neuem, bei großem Wirkungsradius, bei unvollständiger Evidence oder wenn eine Verifikation scheitert. Auf Stufe 4 darf das System qualifizierte Parameter innerhalb dieser genehmigten Grenzen anpassen. Die Grenzen selbst erweitert es nie; das bleibt eine menschliche Entscheidung.

Jede autonome Maßnahme soll einen prüfbaren Audit-Trail hinterlassen: Zustand vorher, Hypothese, gewählte Regelversion, Ausführung, Prüfung gegen die Service-Ziele und gegebenenfalls Rollback. Erfolg heißt dabei nicht nur „gelöst“, sondern sicher gelöst: ohne Verletzung der Service-Ziele und ohne festgestellte unzulässige Nebenwirkungen auf andere Workloads. Daraus entsteht eine Kennzahl, die für Kunden wirklich zählt: der Anteil der Störungen, die ohne Menschen sicher und mit verifiziertem Ergebnis gelöst wurden, und wie er wächst.

## Wo wir heute stehen und was noch vor uns liegt

Kubernautic befindet sich im Early Access. Unsere heutige Basis ist die kontrollierte, lesende Beobachtung realer Kubernetes-Cluster: Workloads, Health-Zustände und verfügbare Evidence werden nachvollziehbar dargestellt. Schreibende Eingriffe in Cluster gehören nicht zum Funktionsumfang des Early Access. Das ist Stufe L0.

In Entwicklung ist die nächste Stufe: evidenzgestützte Diagnosehypothesen und Handlungsempfehlungen (L1). Danach sollen die strukturierte Incident-Dokumentation, der validierte Lernkreislauf und Shadow-Mode-Prüfungen folgen. Die Stufen L2 bis L4 sind Zielarchitektur, keine heute verfügbaren Funktionen. Jede Erweiterung der operativen Befugnisse muss technisch, sicherheitlich und anhand überprüfbarer Ergebnisse qualifiziert werden.

Was wir nicht versprechen: dass ein System alle Fehler selbst ausmerzt. Das kann heute niemand ehrlich zusagen. Neue, unbekannte Störungen werden menschliches Urteil brauchen. Unser Ziel ist, dass dieser Anteil Schritt für Schritt kleiner wird und dass jeder Schritt belegt ist.

Wir starten mit Kubernautic Managed Dedicated: eine eigene, von uns betriebene Installation pro Kunde. Perspektivisch folgt Customer-hosted, also der Betrieb in der Umgebung des Kunden. Wie jede Erweiterung wird auch dieses Modell schrittweise qualifiziert; ein Architekturziel ist nicht dasselbe wie eine bereits unterstützte Produktkonfiguration.

## Autonomie mit Beweis

Die Frage ist nicht mehr, ob Infrastruktur sich irgendwann selbst betreibt. Die Frage ist, ob Sie es beweisen können.

Kubernautic beantwortet sie mit einem einfachen Grundsatz: Nicht die KI verdient sich Vertrauen. Jede konkrete Maßnahme verdient sich eine begrenzte, überprüfbare Ausführungsberechtigung, durch Evidence, Tests und kontrollierte Freigaben. Jeder ausreichend dokumentierte und validierte Incident kann dazu beitragen, künftige Diagnosen und Empfehlungen zu verbessern. Das ist, was wir mit Evidence Proves meinen.

Sie betreiben Kubernetes in einer Umgebung, in der Nachvollziehbarkeit zählt, und wollen diesen Weg mit uns gehen? Dann sprechen Sie mit uns über den [Kubernautic Early Access](https://kubernautic.com/early-access/).

Weiterführend: [OpenKubes Agentic Operations Reference Architecture](https://openkubes.org/agentic-operations-reference-architecture/).
