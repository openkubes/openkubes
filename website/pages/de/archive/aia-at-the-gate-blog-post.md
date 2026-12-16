# Aia am Tor: KI schlägt vor, Menschen halten den Schlüssel

*Wie OpenKubes ein sicheres agentisches Cluster-Lebenszyklusmanagement entwickelt*

Von Arash Kaffamanesh.

> *TL;DR:** OpenKubes schlägt eine vom Menschen genehmigte Architektur vor, in der KI
> diagnostizieren und Entwurfen von Änderungen des Clusterlebenszyklus, können aber nicht genehmigen, akzeptieren, ausführen,
> ADR-035 ist öffentlich und bleibt `Proposed`; Implementierung und
> Annahmebeweise müssen noch folgen.

---

<!--
Heldenbild: Aia am Tor mit ihrem Rucksack voller Pläne, den Sensorbegleitern,
und dem Menschen, der den Schlüssel hält.

Vorschlag für einen neuen Text:
Aia präsentiert einen Brückenplan neben vier Sensorbegleitern, während ein menschlicher Bauherr hält
der Schlüssel zu einem kunstvollen Tor, das zur echten Brücke führt.

Vorgeschlagene Überschrift:
Aia bringt Ideen, Sensoren bringen Beweise, ein Mensch hält den Schlüssel zur wirklichen Veränderung.
-->

Aia kommt mit einem lila Rucksack, der viel zu voll ist.

Im Inneren sind Pläne, Beobachtungen, mögliche Verbesserungen, und wahrscheinlich mehrere Ideen niemand
sie liest schnell, vergleicht Hinweise, bemerkt, wenn ein Pfad nicht mehr passt
das Buch der Verheißungen, und es zeichnet ein besseres.

Dann erreicht sie das Tor.

Dahinter kann ein Vorschlag zu einer echten Veränderung werden. Ein Cluster kann erstellt, aktualisiert oder
gelöscht. Infrastruktur kann sich bewegen. Maschinen können verschwinden.
Teil eines Gesprächs; sie werden Teil der Welt.

Aia sucht den Schlüssel, der menschliche Baumeister hält ihn.

Dies ist nicht, weil der Bauherr Aia misstraut. Es ist, weil Vertrauen funktioniert am besten, wenn jeder
Teilnehmer hat eine klare Verantwortung. Aia hilft beim Denken. Sensoren prüfen Fakten.
Verträge definieren die Versprechungen. Menschen tragen Verantwortung für Folgeentscheidungen.

Diese Szene aus dem [Oki Universe](https://oki.openkubes.org/#start) ist die meiste
nützliche Erklärung, wie wir wollen, dass KI an der OpenKubes-Control Plane teilnimmt.

Es ist auch die Geschichte hinter unserer neuen Architekturentscheidung,
[ADR-Platform-035](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-035-hybrid-intent-and-control-plane-execution.md).

## Die Frage, die uns zum Tor geschickt hat

Unsere Ausgangsfrage klang einfach:

> Könnte ein AI-Agent den benutzerdefinierten Läufer ersetzen, der die Bereitstellung und Verwaltung von OpenKubes unterstützt
> Arbeits-Cluster?

Der Läufer enthält deterministische Go- und Python-Logik.
legt Änderungen des Lebenszyklus vor, beobachtet Cluster API und zugehörige Controller und Aufzeichnungen
Evidenz. Ein Agent kann über einen größeren Kontext nachdenken, Fehler erklären und natürlich übersetzen
Sprache in Konfiguration. Warum beides beibehalten?

Denn das ist nicht wirklich eine Wahl zwischen zwei Komponenten.

Der Läufer selbst ist austauschbar. Es ist eine Umsetzung eines tieferen architektonischen
Rolle: der **Contract Executor**. Die Sicherheit, die wir bewahren müssen, ist keine spezifische
Container, Sprache oder API. Es ist die Grenze zwischen Argumentation über eine Änderung und
diese Änderung maßgeblich zu akzeptieren und auszuführen.

Sobald wir das Problem so gerahmt haben, wurde die Antwort klar:

> Der Agent kann helfen, Absicht zu schaffen. Es darf nicht die Autorität, Vollstrecker, oder
> Nur weil es Werkzeuge nennen kann, versöhnen.

## Aia ist ein Autor, keine Behörde

Im Oki-Universum reihen sich die Metaphern bereits mit der Architektur zusammen.

Aia und ihr Rucksack repräsentieren die nicht vertrauenswürdige Autorenschicht und ihre Kandidatenvorschläge.
Das Book of Promises stellt versionierte OpenKubes-Kontrakte dar.
Nur Lese-Diagnose und Beweise. Die Überprüfung des Plans zusammen stellt deterministisch
kanonicalization und eine menschenlesbare semantische Überprüfung. Der Bauherr, der den Schlüssel hält, ist die
authentifizierte Human Approver. Das Gate repräsentiert die Politik, Autorität und Vertrag
Executor Grenze. Jenseits des Tors, Controller versöhnen den akzeptierten Zustand über die
Inseln.

Das daraus resultierende Prinzip ist einfach genug, um sich zu erinnern:

> **Aia hilft uns zu denken. Menschen genehmigen. Richtlinien erlauben. Executoren einreichen. Controller
> in Einklang stehen.**

Die Umsetzung hinter diesem Satz ist bewusst weniger magisch.

## Vom Kandidaten zum echten Clusterwechsel

Ein Vorschlag für einen lebenszyklusfähigen Wirkstoff folgt dem gleichen Modell der Kontrollebene wie jeder andere
Anfrage. Es erhält keine privilegierte Abkürzung.

```text
User and Aia
    -> untrusted candidate input
    -> server-attested proposal provenance
    -> deterministic canonicalization and transition planning
    -> authenticated human review of the exact semantic change
    -> policy authorization bound to that exact transition
    -> Executor verification and single-use authorization claim
    -> atomic compare-and-swap acceptance by the Authority Profile
    -> asynchronous reconciliation by GitOps and lifecycle controllers
    -> generation-correlated Conditions and durable evidence
```

Jeder Pfeil ist wichtig.

Die Bewerberverzeichnisse, die den Vorschlag mithilfe von Server-getesteten erstellt haben
Workload-Identität. Ein Agent kann seine eigene Arbeit nicht einfach als Mensch-Autoren kennzeichnen.

Der Canonicalizer wandelt flexible Autoreneingaben in eine deterministische Darstellung um.
Es lehnt Duplikate Schlüssel, doppeldeutige Felder, nicht unterstützte Schema-Versionen und
parser-abhängige Interpretationen. Semantisch identische Eingaben müssen identische
kanonischen Bytes und dem gleichen Verdauen.

Der Mensch überprüft die effektive Änderung, einschließlich der Standardwerte, anstatt eine
Undurchsichtiger Hash. Das menschlich-sichtbare Rezensenten-Artefakt stammt aus dem genauen kanonischen
Vorgänger und angeforderte Revision. Seine Digest, Renderer-Version, Canonicalization Profil,
und bitte verdauen bleiben gebunden.

Die politische Behörde prüft, ob die geschützte Genehmigung und eine Entscheidung über einen einzigen Verwendungszweck für
ein exakter Übergang. Der Vertragsvollstrecker überprüft und behauptet dauerhaft, dass
erst dann darf das ausgewählte Autoritätsprofil atomar die neue
die gewünschte Revision.

Die Akzeptanz ändert die Autorität. Sie beweist keine Konvergenz.

Cluster API, Infrastrukturanbieter, Cluster Enablement, GitOps und andere Verantwortliche
Steuerungen versöhnen sich noch asynchron. Ihre Revision- und Generation-korreliert
Die Bedingungen bestimmen, ob der gewünschte Zustand realisiert wurde. Eine LLM-Antwort und eine
erfolgreichen Läufer-Ausstiegscode nicht.

## Menschliche Zulassung muss mehr bedeuten als das Anklicken

Die Digest-Bindung löst nur einen Teil des Problems. Eine Person kann eine
Verdauen sie nicht verstehen.

Die Sicherheits-Eigenschaft, die wir brauchen, wird oft **WYSIWYS: Was Sie sehen ist, was Sie unterzeichnen**.
Die semantische Änderung, die dem Rezensenten gezeigt wird, die kanonische Darstellung, die zur Berechnung verwendet wird
das Ersuchen verdauen, und die später vorgelegte Revision zur Annahme muss bestehen bleiben
Untrennbar korreliert.

Ändert sich der Vorschlag nach Überprüfung, wird die Genehmigung ungültig.
Der Vorschlag muss noch einmal überprüft werden, wenn sich das Mensch-sichtbare Artefakt ändert.
Änderungen, seine geschützte verbindliche Änderungen auch. Ein späterer Einsatz des Renderers nicht
die Geschichte umschreiben; das unveränderliche versionierte review artifact bleibt der Beweis für, was die
Personen, die tatsächlich zugelassen sind.

Das klingt vielleicht streng für die Erstellung eines Kubernetes Clusters. Es ist genau so streng wie wir
wollen, dass es zum Löschen eines ist.

## Warum der Agent nie den Vollvollstrecker API sieht

Ein verlockendes Design ist es, den gesamten mutierenden API durch MCP freizulegen und sich auf RBAC zu verlassen.
gefährliche Anrufe verweigern.

Wir haben diesen Entwurf abgelehnt.

Ein Autorisierungsfehler, verwirrt-deputierter Pfad oder versehentlich erweiterte Rolle würde sich drehen
ein beworbenes Werkzeug in eine echte Mutationsfähigkeit. Stattdessen, die Agent-zugewandte MCP Oberfläche
wird aus zwei absichtlich engen Verträgen konstruiert:

- den bestehenden Vertrag über Read-Only-Plattformdiagnostik und
- einen gesonderten, nicht autoritären Kandidatenantragsvertrag.

Es wird nicht durch die Einnahme eines leistungsstarken Executor API und subtrahierende Methoden hergestellt, bis es
Mutating Executor und Autorität Operationen leben hinter separaten Identität,
Autorisierung, und Netzwerkgrenzen. Sie erscheinen nicht in der Agent-zugewandten Werkzeug
Oberfläche überhaupt.

Prompts und Werkzeugbeschreibungen bleiben hilfreiches Interaktionsmaterial. Sie sind nie
Validierungslogik, Politik, Provenienz, Autorisierung oder Bereitschaftsbeweise.

## Prompt Injektion nicht am Tor verschwinden

Nur lesen ist nicht dasselbe wie harmlos.

Vergiftete Dokumentation, Protokolle, Diagnose-Output oder Retrieval Kontext kann Einfluss auf die
Ein Agent kann einen syntaktisch gültigen, aber unerwünschten Kandidaten schaffen.
Es kann Überprüfungskapazität verbrauchen. Es kann Informationen, die seiner gelesenen Identität zur Verfügung stehen, aussetzen.
Und ein menschlicher Gutachter kann immer noch dazu getäuscht werden, einen manipulierten Vorschlag zu billigen.

Die menschliche Anerkennung schränkt dieses Risiko ein; sie beseitigt es nicht.

Deshalb erfordert das Design auch am wenigsten privilegierte Leseidentitäten, server-getestet
Provenienz, Quoten, Steuersätze, Prüfprotokolle, deterministische Kanonikalisierung, explizit
semantische Überprüfung und eine politische Entscheidung gebunden an den genauen Übergang. Das Tor ist ein System
von unabhängigen Steuerungen, nicht ein zeremonieller Knopf.

## Was heute existiert — und was noch ein Ziel ist

Wir wollen über die aktuelle Realität präzise sein.

OpenKubes hat in der OK-14/OK-92 bereits die Read-Only-Diagnosefundament validiert
Nachweis des Konzepts: Agenten Zugriff Plattform Zustand durch Umfang Verträge und dediziert
Workload-Identitäten, während schreibt und Secrets verweigert werden. Diese Grenze ist in dokumentiert
ADR-015 und ADR-021. OpenClaw bleibt ein optionaler breiter Assistent, während Kagent der
erste Diagnoseimplementierung hinter dem OpenKubes-eigenen Vertrag.
Candidate-to-acceptance-Lebenszykluspfad durch ADR-035 definiert bleibt Zielarchitektur und
Es bedarf immer noch der Annahmebeweise.

ADR-Platform-035 ist der nächste architektonische Schritt. Es wurde in die Öffentlichkeit zusammengeführt
Repository mit **Status: Vorgeschlagen**. Zusammenführen des Dokuments bedeutet, dass das Design verfügbar ist
für die Überprüfung und Umsetzung; es bedeutet nicht den endgültigen Kandidatenvorschlag;
Genehmigung, Autorität und Executor Pfad existiert bereits oder hat Übereinstimmung bestanden.

Bevor der ADR auf `Accepted` umsteigen kann, erfordert OpenKubes überprüfte Beweise für vierzehn
Kriterien. Sie umfassen Provenienz und Identitätsisolation, GitOps-Abstimmungsisolation,
Menschen-Genehmigung Durchsetzung, Verdauung und Übergang Sperren, stale-write Ablehnung, Wiederholung
und Crash-Recovery, MCP Angriffsoberflächenverifizierung, Zustandsgenauigkeit, WYSIWYS
review, kanonische Form Korrelation, parser-differential Widerstand und Renderer Bindung.

Diese Unterscheidung ist wichtig. Wir veröffentlichen eine Architektur und eine Beweisleiste, nicht
Ankündigung eines autonomen Produktionsmerkmals.

## Warum wir veröffentlichen, bevor wir bauen

Agentisches Infrastrukturmanagement bewegt sich schnell. Die einfachen Demonstrationen sind
beeindruckend: geben Sie einem Modell Cluster-Admin, fragen Sie es etwas zu beheben, und beobachten Sie das Terminal.

Die härteren Fragen beginnen nach der Demo:

- Wem gehört der gewünschte Zustand?
- Was genau hat der Mensch zugesagt?
- Kann das Modell die dem Gutachter gezeigten Beweise ändern?
- Was passiert nach einem abgestandenen Plan oder einer verlorenen Antwort?
- Kann ein Bewerberzweig jemals versehentlich versöhnt werden?
- Wie beweisen wir, dass eine MCP-Oberfläche keinen Mutationspfad enthält?
- Welcher Staat bleibt maßgeblich, nachdem der Vollstrecker abstürzt?

Wir würden diese Fragen jetzt lieber aufdecken, als sie hinter einer scheinbar nahtlosen
Chat-Schnittstelle.

Die Implementierungsarbeiten werden unter OpenKubes Epic `OK-149` verfolgt. Wir sind bewusst
beginnend mit diesem Artikel und Community-Diskussion. Feedback, das einen Vertrag ändert
wird zurück durch den ADR-Prozess gehen. Öffentliches Feedback ist Design-Input; es tut nicht still
werden Plattform Autorität entweder.

## Wir möchten Ihr Feedback

Wenn Sie Kubernetes-Plattformen betreiben, Agenten-Frameworks erstellen, Design-Autorisierung
Systeme oder die Arbeit an GitOps Steuerungsebenen, würden wir vor allem Ihre Perspektive schätzen:

1. Wo legen Sie die Grenze für die menschliche Zulassung von Wirkstoffen mit Ursprung in der Infrastruktur ein?
   Veränderungen?
2. Haben Sie WYSIWYS Review für deklarative Konfigurationen oder GitOps-Änderungen implementiert?
3. Wie führt man eine atomare, transitionskorrelierte Akzeptanz mit Git als Autorität durch?
4. Stellen Sie Ihre Agent-zugewandten APIs einen sicheren Vertrag durch die Konstruktion, oder eine gefilterte Ansicht von
   ein leistungsfähigeres API?
5. Welcher Lebenszyklus ändert sich, wenn überhaupt, könnte sich schließlich für eine scoped Standing-Genehmigung qualifizieren?
6. Welche Beweise würden Sie benötigen, bevor Sie diesem Design in der Produktion vertrauen?

Wir haben absichtlich die autonome und dauerhafte Zustimmung von diesem ADR ausgeschlossen.
Es wird eine gesonderte Entscheidung, einen begrenzten Anwendungsbereich, eine ausdrückliche
Bedrohung Modell und seine eigene Akzeptanz Beweise.

## Der Schlüssel bleibt sichtbar

Aias Rucksack wird immer voller. Das ist ein Feature.

Wir wollen Agenten, die mehr Beweise lesen können, mehr Hinweise verbinden, Fehler erklären und
Wir wollen, dass sich die Interaktion natürlich und die zugrunde liegenden
Plattform, um langweilig explizit über Autorität bleiben.

Das Ziel ist nicht, KI fern von Infrastruktur-Engineering zu halten. Ziel ist es, KI eine
wertvolle Rolle, ohne zuzulassen, dass der Komfort, um Verantwortung zu löschen.

Am OpenKubes Tor bringt Aia den Plan. Die Sensoren bringen die Beweise.
definieren die Versprechungen. Ein Mensch dreht den Schlüssel. Deterministische Systeme tragen die akzeptierten
sich in die Welt verwandeln.

So wollen wir das agentische Cluster-Lebenszyklusmanagement nützlich, überprüfbar machen,
und des Vertrauens würdig.

---

## Literaturverzeichnis

- [ADR-Platform-035: Hybride Intent- und Control-Plane Execution Architecture](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-035-hybrid-intent-and-control-plane-execution.md)
- [ADR-Platform-035 Pull Anfrage und Design Diskussion](https://github.com/openkubes/openkubes/pull/258)
- [ADR-Platform-015: Agentische AI](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-015-agentic-ai.md)
- [ADR-Platform-021: Read-Only-Plattformdiagnosevertrag](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-021-read-only-platform-diagnostics-contract.md)
- [Oki Universe — Oki und das Geheimnis der Inseln](https://oki.openkubes.org/#start)
- [OpenKubes auf GitHub](https://github.com/openkubes/openkubes)

---

* Anmerkung des Autors: Dieser Artikel wurde von ADR-Platform-035 durch eine von Menschen geführte
Überprüfung mit Codex, Claude und Gemini. Die architektonische Entscheidung, Editorial
Der Autor bleibt bei der Veröffentlichung und der endgültigen Veröffentlichungsbehörde.*
