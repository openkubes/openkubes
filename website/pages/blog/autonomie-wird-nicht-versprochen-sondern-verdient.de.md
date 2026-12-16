---
title: "Autonomie wird nicht versprochen, sondern verdient."
author: "Arash Kaffamanesh"
date: 2026-12-16   # Veröffentlichungsdatum vor Go-Live setzen
lang: de
slug: autonomie-wird-nicht-versprochen-sondern-verdient
translationKey: autonomy-earned-not-promised
description: "Warum Autonomie im Infrastrukturbetrieb verdient werden muss – und welche Grundlagen OpenKubes und Kubernautic dafür bereits geschaffen haben."
image: ./kubernautic-autonomy-model-de.svg
draft: true
---

Die nächste große Vision unserer Branche ist Infrastruktur, die sich mit Hilfe von KI selbst betreibt. Ich teile diese Vision. Aber ich bin überzeugt: Autonomie darf kein Versprechen sein. Sie muss verdient werden, durch nachvollziehbare Entscheidungen, kontrollierte Ausführung und überprüfbare Ergebnisse.

Mit OpenKubes haben wir die wesentlichen technologischen Grundlagen dafür geschaffen. Mit Kubernautic führen wir sie zu einer Enterprise-Plattform zusammen, die mit Ihrem Kubernetes arbeitet: mit OpenKubes ebenso wie mit Managed Kubernetes oder bestehenden Clustern.

## Self-Healing: ein Versprechen mit Kleingedrucktem

Kubernetes stellt einen deklarierten Zustand wieder her. Stürzt ein Container ab, startet ihn das Kubelet entsprechend seiner Restart-Policy neu. Fällt ein Node aus, können Workloads auf anderen Nodes neu eingeplant werden, sofern Kapazität, Speicherbindungen und Scheduling-Regeln das zulassen. Das ist wertvoll, aber es heilt nicht die eigentliche Ursache.

Kubernetes fragt nicht, *warum* etwas schiefgeht. Ein Container im CrashLoopBackOff wird mit wachsenden Pausen immer wieder gestartet. Eine fehlerhafte Konfiguration wird zuverlässig immer wieder hergestellt. Und selbst schwere Fehler können unentdeckt bleiben: Das System meldet "gesund", während Nutzer längst merken, dass etwas nicht stimmt.

Jedes Betriebsteam kennt diese Lücke. Sie wird nachts um drei von Menschen geschlossen, mit Erfahrung, Logs und viel Kontextwissen. Wir wollen sie schließen.

## Autonomie ist eine Frage des Vertrauens

Einen KI-Agenten, der Pods neu startet oder ein Deployment zurückrollt, kann man heute vergleichsweise schnell bauen. Die eigentliche Frage ist eine andere: Würden Sie ihn nachts in Ihrer Produktion handeln lassen?

Die Antwort hängt nicht allein davon ab, wie klug das Modell ist. Sie hängt davon ab, ob Sie nachvollziehen können, was es getan hat, warum, mit welcher Befugnis und mit welchem Ergebnis. Eine Blackbox, die selbst entscheidet und ihre Befugnisse eigenständig erweitert, ist für Unternehmen mit Verantwortung für kritische Systeme keine Option.

Vertrauen ist keine Eigenschaft eines Modells. Vertrauen entsteht durch Nachweis.

## Evidence Proves: unser Architekturprinzip

OpenKubes und Kubernautic folgen einem gemeinsamen Prinzip: **AI Thinks. Infrastructure Executes. Evidence Proves.**

- **AI Thinks:** Die KI analysiert, bildet Hypothesen und schlägt Maßnahmen vor.
- **Infrastructure Executes:** Ausgeführt wird kontrolliert, über definierte, versionierte und freigegebene Runbooks. Die KI improvisiert keine Befehle in Ihrer Produktion.
- **Evidence Proves:** Aussagen und Ergebnisse werden an der verfügbaren Evidence geprüft. Fehlende oder widersprüchliche Belege werden kenntlich gemacht.

Dahinter steht eine einfache Trennung: Denken, Erlauben, Ausführen und Prüfen sind getrennte Verantwortlichkeiten, mit getrennten Identitäten. Genau darin liegt der Unterschied zwischen einem KI-Agenten mit Infrastrukturzugriff und einer Architektur für vertrauenswürdige autonome Operationen.

## Das Kubernautic Autonomy Model

Autonomie ist für uns keine Eigenschaft einer Plattform, sondern eine qualifizierte Fähigkeit: für eine konkrete Maßnahme in einem konkreten Kontext. Ein Pod-Neustart in einer Entwicklungsumgebung ist etwas anderes als derselbe Eingriff bei einer produktiven, zustandsbehafteten Anwendung.

[![Kubernautic Autonomy Model: fünf Stufen von L0 Beobachten bis L4 Parameter anpassen, qualifiziert je Fehlerklasse, Maßnahme und Ausführungskontext](./kubernautic-autonomy-model-de.svg)](./kubernautic-autonomy-model-de.svg)

Die fünf Stufen sind keine Roadmap, sondern ein dauerhaftes Modell. Jede Maßnahme durchläuft es einzeln, und verschiedene Aufgaben in derselben Infrastruktur stehen gleichzeitig auf verschiedenen Stufen.

Eine Stufe höher kommt eine Maßnahme nur mit Nachweis: belegte Diagnose- und Empfehlungsqualität auf unabhängiger Fallbasis, ein definierter Wirkungsradius, kontrollierte Tests auch mit Fehlerszenarien, die Prüfung der Service-Ziele nach der Ausführung, ein sicherer Rollback und die auditierbare Freigabe der exakten Regelversion. Eine Freigabe erweitert dabei nie automatisch Kubernetes-RBAC-Rechte. Schlägt eine Verifikation fehl, wird die Ausführungsberechtigung suspendiert, bis die Ursache geklärt und die Regel neu qualifiziert ist.

Ab L3 arbeitet der Mensch **on the loop** statt in the loop: Er setzt Policies, Scopes, Budgets und Grenzen, überwacht und kann jederzeit eingreifen. Auf L4 darf das System qualifizierte Parameter innerhalb dieser Grenzen anpassen. Die Grenzen selbst erweitert es nie.

## Was wir bereits gebaut haben

Das ist für uns keine Theorie. Im OpenKubes-Engineering haben wir die Mechanismen dieses Modells implementiert und in abgegrenzten Szenarien gezeigt. Ausgewählte Implementierungen und Nachweise sind öffentlich nachvollziehbar:

**OK AI – die KI, die prüft, bevor sie empfiehlt.** OK AI führt technische Aussagen deterministisch auf Evidence zurück, geht mit widersprüchlichen Belegen um und kann bewusst entscheiden, keine Maßnahme zu empfehlen. Entstanden ist es als funktionale Integration in der OK Console, nutzbar über "Ask OKAI", bisher im synthetischen Scope. ([Synthetische Ask-OKAI-Demo](https://github.com/openkubes/ok-console/blob/4ef57a4d23075ee5ade5ebe863129a674aef6e35/docs/development/OKAI-QUICKSTART.md#set-up-the-public-mock)) Den Reasoning Core haben wir daraus als eigenständiges Paket extrahiert und mit synthetischen Testreihen und Benchmarks untersucht; seine erneute Integration qualifizieren wir separat.

**Human in the Loop – der Mensch gibt jede Aktion frei.** In einem Kubernetes-Lab weicht ein Deployment von seinem Soll-Zustand ab. Die KI diagnostiziert und schlägt eine Reparatur vor, eine deterministische Policy prüft den Vorschlag, ein Mensch gibt genau diesen einen Vorschlag frei. Ausgeführt wird mit einer eigenen, eng begrenzten Identität, geprüft danach rein lesend. ([Tutorial](https://github.com/openkubes/ok-console/blob/main/demos/wjax-2026/TUTORIAL.md))

**Human on the Loop – die Operational Authority Control Plane.** Hier entscheidet der Mensch vorab, nicht mehr bei jeder Aktion. Unser Go-basierter Forschungsprototyp vergibt eng begrenzte, vorab erteilte Vollmachten (Standing Mandates) und prüft jede Aktion gegen deterministische Policies. Lesen, Schreiben und Bezeugen laufen über getrennte Identitäten. Jede Autorisierung wird wie eine Buchung in einem Ledger festgehalten, eine unabhängige dritte Identität bezeugt und signiert, was tatsächlich passiert ist. Unklare Ergebnisse werden abgeglichen, nicht einfach als Erfolg angenommen. Erprobt haben wir das in kontrollierten Kubernetes-Tests und Recovery-Szenarien. ([Control Plane](https://github.com/openkubes/openkubes/blob/4dda5d1721bfe8af3be64c72b45b162e38ff5fcc/research/ok-control-plane/README.md))

Damit haben wir die technischen Mechanismen der Stufen L1 bis L3 implementiert und in abgegrenzten Szenarien demonstriert. Was jetzt folgt, ist ihre Qualifikation nach unserem eigenen Modell: unabhängige Fallbasis, Negativtests, Freigabe der exakten Regelversion, für konkrete Kundenumgebungen.

**Wir bauen nicht erst die Grundlagen für Autonomie. Wir haben sie geschaffen und führen sie in Kubernautic zusammen.**

## Aus Fehlern lernen: dort, wo das Wissen heute verloren geht

Wer aus Incidents lernen will, stößt auf ein unbequemes Problem: Viele Incidents sind kaum dokumentiert. Bei einem Prio-1-Incident klingelt das Telefon, alle arbeiten am Problem, die Dokumentation gerät in den Hintergrund. Wenn danach ein Ticket entsteht, steht dort vielleicht nur: "Pod neu gestartet, läuft wieder." Was wirklich passiert ist, welche Hypothesen verworfen wurden und was geholfen hat, bleibt in Köpfen und Chat-Verläufen.

Ein System, das nur aus solchen Tickets lernt, lernt wenig. Unser Ansatz ist deshalb, die Dokumentation direkt mit der Beobachtung der Infrastruktur zu verbinden. Bei erkannten Störungen soll Kubernautic die verfügbare Evidence sichern, relevante Veränderungen im Cluster erfassen und daraus einen Incident-Entwurf erstellen. Das Team prüft und korrigiert, statt bei null anzufangen.

Das Prinzip dafür kennen wir aus unserem [OpenKubes Knowledge Graph](https://openkubes.org/knowledge-graph/): Das Gedächtnis liegt in Git, das Wissen entsteht aus den Beziehungen. Heute zeigt er, wie unsere Architektur entstanden ist und warum. Künftig soll dasselbe Prinzip auch Incidents, Ursachen, Maßnahmen und Ergebnisse verbinden, in einem Lernkreislauf:

1. **Erfassen:** verfügbare Evidence sichern, Veränderungen protokollieren
2. **Entwerfen:** einen Incident-Entwurf mit Befunden und Ursachenhypothesen erstellen
3. **Bestätigen:** Menschen prüfen und bestätigen Ursache und Maßnahme, oder halten fest, dass die Ursache unbekannt bleibt
4. **Verknüpfen:** validierte Fälle ins operative Wissensmodell aufnehmen
5. **Vorschlagen:** für wiederkehrende Muster versionierte Regeln und Runbooks ableiten
6. **Mitlaufen:** Regeln im Shadow Mode bewerten, ohne einzugreifen
7. **Freigeben:** die exakte Regelversion für einen definierten Kontext autorisieren
8. **Verifizieren:** Ergebnisse prüfen und als neue Evidence zurückführen

**Wissen kann wachsen, ohne dass operative Befugnisse automatisch wachsen.** Lernen heißt für uns nicht, dass sich ein Modell im Produktionsbetrieb unkontrolliert selbst verändert. Lernen heißt, validiertes Betriebswissen aufzubauen und daraus prüfbare Regeln abzuleiten, die einzeln qualifiziert werden.

## Shadow Mode: Vertrauen vor der Ausführung

Im Shadow Mode beobachtet eine Regel echte Situationen und hält fest, was sie empfohlen hätte, ohne eingreifen zu dürfen. So lassen sich zwei Dinge belegen, bevor irgendetwas passiert: ob sie Situationen und Ursachen richtig erkennt, und ob ihre Empfehlungen zulässig und sinnvoll wären. Ob eine Maßnahme tatsächlich wirkt, zeigen erst kontrollierte Tests und freigegebene Ausführungen.

Eine einzige Trefferquote reicht dafür nicht. Zur Bewertung gehören auch Fehlalarme, übersehene Fälle und Situationen, in denen bewusst nicht gehandelt werden darf. Die Empfehlung selbst beruht nur auf dem, was zum Entscheidungszeitpunkt bekannt war; späteres Wissen dient allein ihrer unabhängigen Bewertung. Und die Fälle, an denen eine Regel entwickelt wurde, gelten nicht zugleich als ihr Nachweis.

Die Grundlage dafür ist da: OK AI kann heute schon Aussagen gegen Evidence prüfen und begründet entscheiden, nichts zu empfehlen.

## OpenKubes und Kubernautic

OpenKubes ist das offene Fundament: Architekturverträge, Lifecycle-Komponenten und die Mechanismen, die wir oben beschrieben haben. Kubernautic macht daraus eine integrierte Enterprise-Erfahrung für Plattform-Engineering, SRE und intelligenten Infrastrukturbetrieb, unabhängig davon, welches Kubernetes Sie betreiben.

Unsere Zielarchitektur sieht dedizierte Kundeninstallationen vor, mit getrennten Vertrauens- und Berechtigungsdomänen, getrennter Evidence-Speicherung und explizit geregelten Datenflüssen. Wir starten mit Kubernautic Managed Dedicated; perspektivisch folgt Customer-hosted für Kunden mit besonderen Anforderungen an Kontrolle und digitale Souveränität.

Über den Early Access machen wir erste Fähigkeiten zugänglich. Ausgangspunkt ist die kontrollierte, lesende Beobachtung realer Kubernetes-Infrastruktur. Weitere Fähigkeiten kommen hinzu, sobald sie qualifiziert sind.

## Autonomie mit Beweis

Unser Ziel ist nicht maximale Autonomie. Unser Ziel ist nachweisbar verantwortungsvolle Autonomie.

Jede operative Maßnahme soll einen prüfbaren Audit-Trail hinterlassen: Ausgangszustand, Evidence, Hypothese, Autorisierung, Regelversion, Ausführung und Ergebnis. Erfolg heißt dabei nicht nur "gelöst", sondern sicher gelöst: innerhalb genehmigter Grenzen, mit verifiziertem Ergebnis und ohne festgestellte unzulässige Nebenwirkungen.

Ich glaube an eine Infrastruktur, die aus validierten Erfahrungen lernt, wiederkehrende Probleme zunehmend selbst behandelt und dabei ihre eigenen Grenzen respektiert. Neue, unbekannte Störungen werden immer menschliches Urteil brauchen. Aber jeder bestätigte Fall bringt uns ein Stück weiter.

Nicht die KI verdient sich Vertrauen. Jede konkrete Maßnahme verdient sich ihre Ausführungsberechtigung.

**AI Thinks. Infrastructure Executes. Evidence Proves.**

---

Wir laden Kunden, Partner und die Open-Source-Community ein, diesen Weg mit uns zu gehen.

- **OpenKubes entdecken:** [openkubes.org](https://openkubes.org)
- **Kubernautic entdecken:** [kubernautic.com](https://kubernautic.com)
- **Early Access beantragen:** [kubernautic.com/early-access](https://kubernautic.com/early-access/)

*AI for Infrastructure. Infrastructure for AI.*
