# Hintergrund

*Vom Kontext-Engineering zum vertrauenswürdigen Agentischen Betrieb*

[OpenKubes Architecture Series](index.md) · Kapitel 08 · Architekturperspektive

Stellen Sie sich einen KI-Agenten vor, der auf eine Kubernetes-Anwendung schaut. Es sieht, dass ein Deployment Null laufende Repliken hat.

Soll es zwei Repliken wiederherstellen?

Vielleicht. Aber was ist, wenn ein Bediener die Anwendung zur Wartung absichtlich gestoppt hat? Was ist, wenn sie zu einer Testumgebung gehört? Was ist, wenn ein anderes System für die Verwaltung des gewünschten Zustandes verantwortlich ist?

Der Agent braucht mehr als eine Metrik.

## Was ist Context Engineering?

Context Engineering ist die Praxis, AI die relevanten und zuverlässigen Informationen zu geben, die es braucht, um eine Situation zu verstehen. Es geht nicht darum, jedes Protokoll, Dokument und metrische in eine schnelle. Es geht darum, die richtigen Informationen zu finden, seine Bedeutung zu verstehen und seine Grenzen zu kennen.

Eine gute Aufforderung stellt eine Frage. Guter Kontext hilft dem Agenten, sie zu beantworten.

In OpenKubes unterscheiden wir drei Arten von Kontexten.

| Kontext | Was es uns sagt | Beispiel |
| --- | --- | --- |
| Technische | Was ist los? | Kubernetes meldet zero ready Repliken. |
| Semantisch | Was bedeutet das? | Diese Anwendung dient einem kritischen Geschäftsprozess oder wird absichtlich für die Wartung gestoppt. |
| Governance | Welche Regeln gelten? | Die Wiedereinziehung erfordert ein zulässiges Ziel, einen genehmigten Übergang und entsprechende Beweise. |

Technische Fakten stammen von Systemen wie Kubernetes, Observability und Git. KI kann helfen, Beziehungen zwischen ihnen zu entdecken. Verantwortliche für das System bestätigen wichtige Geschäftsbedeutungen. Richtlinien und Verträge definieren die Handlungsgrenzen.

**Systeme liefern Fakten. KI entdeckt Beziehungen. Menschen bestätigen Bedeutung. Verträge durchsetzen Grenzen durch vertrauenswürdige Mechanismen.**

## Wissen ist keine Erlaubnis

![Context-Grundanalyse, während eine unabhängige Berechtigungsgrenze die Ausführung regelt.](context-grounds.svg)

Angenommen, der Agent entdeckt, dass die gewünschte Replik Zahl ist zwei und dass die Anwendung nicht unter Wartung. Es kann vorschlagen, wie die Repliken und zitieren die Beweise für ihre Empfehlung.

Aber selbst eine richtige Empfehlung erlaubt keine Änderung.

Ein vertrauenswürdiger Richtlinien- und Ausführungspfad muss weiterhin das Ziel, die Berechtigungen und den aktuellen Zustand überprüfen. Wenn der Vorschlag genehmigt ist, legt der Vollstrecker die Änderung vor, Kubernetes versöhnt sie und ein geeigneter Verifikationsmechanismus überprüft das Ergebnis.

Wenn ein relevanter Kontext fehlt, veraltet oder widersprüchlich ist, sollte der Agent diese Ungewissheit melden, anstatt eine Schlussfolgerung zu erfinden.

Das ist die Trennung, die wir bewahren wollen:

**Kontext ist Wissen. Verträge definieren Grenzen. Autorisierung erteilt Genehmigung.**

## Kontext als Code

Stellen Sie sich vor, dass die geschäftliche Bedeutung einer Anwendung nur im Gedächtnis eines Ingenieurs existiert. Wenn diese Person verlässt, können die Kubernetes-Ressourcen überleben, während das Wissen, das für den Betrieb benötigt wird, verschwindet.

Kontext als Code ist unser vorgeschlagener Weg, um wichtige kontextuelle Definitionen in einer deklarativen, rezensierbaren und versionierten Form zu bewahren. Denken Sie an Anwendungseigentum, Abhängigkeiten, Kritikalität oder betriebliche Anforderungen, mit Verweisen auf ihre Quellen.

Der vorgeschlagene Lebenszyklus ist:

**Entdecken → Vorschlag → Validieren → Approve → Konsum → Evolve**

Ein Tool oder Agent kann eine mögliche Abhängigkeit entdecken. Es kann eine Definition in Git vorschlagen. Relevante Eigentümer validieren die Bedeutung und genehmigen sie durch den entsprechenden Überprüfungsprozess. Agenten verbrauchen dann die genehmigte Definition, und später Änderungen folgen der gleichen Disziplin.

Live-Beobachtungen bleiben dynamisch: Replikationszahlen, Metriken und Ereignisse gehören in ihre maßgeblichen Systeme, nicht in eine Git-Datei, die vorgibt, aktuell zu sein. Genehmigte semantische Definitionen können in Git leben; Governance-Regeln müssen unter ihren bestehenden autorisierten Veränderungsprozessen verbleiben.

Jede kontextuelle Behauptung sollte eine Quelle, einen Umfang, Frische- oder Validitätsinformationen und einen Vertrauensstatus haben. Eine abgeleitete Abhängigkeit ist nicht automatisch eine verifizierte. Kontext muss auch Zugriffsgrenzen respektieren: Eine Nur-Lese-Schnittstelle ist nicht berechtigt, alles offenzulegen, was sie lesen kann.

## Vier Ingenieurdisziplinen

| Disziplin | Zur Frage |
| --- | --- |
| Prompt Engineering | Was fragen wir die KI? |
| Kontextplanung | Was muss die KI wissen und verstehen? |
| Vertragstechnik | Was kann verlangt werden, und unter welchen Grenzen? |
| Evidenztechnik | Wie überprüfen wir, was tatsächlich passiert ist? |

Gemeinsam verbinden diese Disziplinen Intelligenz mit rechenschaftspflichtigen Operationen. Sie sind eine nützliche Möglichkeit, unsere Richtung zu erklären, nicht eine neue normative OpenKubes Vertragstaxonomie.

## Wir haben bereits einen Ausgangspunkt

Der [OpenKubes Living Knowledge Graph](/knowledge-graph/) verbindet Architekturentscheidungen, Komponenten, Funktionen und Problemreferenzen, die von Git abgeleitet wurden.

Seine Ränder sind text-abgeleitete Beziehungen, keine zertifizierten Laufzeitabhängigkeiten. Es ist eine vorhandene Wissensprojektion, noch kein vollständiger semantischer Kontextservice für Agenten.

Unsere vorgeschlagene [Agentic AI ADR](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-015-agentic-ai.md) identifiziert bereits Lese-only Knowledge Graph und Dokumentation Geschicklichkeitsverträge. Der Entwurf [Platform Diagnostics Contract](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-021-read-only-platform-diagnostics-contract.md) beschreibt Evidence Referenzen und eine HTTP/OpenAPI Schnittstelle mit MCP als optionalen Adapter.

Dort gehört Context Engineering: hinter bestehenden Verträgen, nicht in einer neuen Ausführungsbehörde.

[NVIDIA Auto Ontology](https://github.com/NVIDIA/auto-ontology) bietet nützliche Inspiration, um semantische Beziehungen aus Metadaten zu entdecken und Definitionen vor der Wiederverwendung zu validieren.

Für OpenKubes und Kubernautic ist die vorgeschlagene Richtung, autorisierte Kontextanbieter Wissen liefern zu lassen und Agenten konsumieren es zur Begründung. MCP kann solche Schnittstellen freilegen; mögliche koordinierte Multi-Agenten-Kontextmechanismen bleiben ein Entdeckungsthema. Weder ein Adapter noch eine Agentenkoordination dürfen Betriebsgenehmigungen erteilen.

## Von der menschlichen Zulassung zur menschlichen Aufsicht

In Human-in-the-Loop (HITL) genehmigt eine Person eine bestimmte geplante Operation. In Human-on-the-Loop (HOTL) können Menschen im Voraus eng begrenzte Regeln festlegen und den Betrieb innerhalb dieser Regeln überwachen.

Besserer Kontext kann unnötige Genehmigungsanträge reduzieren, aber nur, wenn ein separater Autorisierungsmechanismus die vorgenehmigten Grenzen tatsächlich durchgesetzt hat. Kontext allein kann die Zulassung nicht ersetzen.

Unsere Seite [Experiments & Evidence](/research/experiments/) dokumentiert lokale Recovery-Experimente und deren Grenzen. Allgemeine Produktion HOTL und ein vollständiger Context-as-Code Lebenszyklus bleiben zukünftige Arbeit. Das vorgeschlagene [Execution Model](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-030-control-plane-execution-model.md) genehmigt keine schreibfähigen AI-Agenten.

## Das Gesamtbild

Die [Immortal Platform](/openkubes-self-healing-blog-post/) fragt, wie Infrastruktur den Ausfall überleben kann. Die [Immortal Mind](/openkubes-ai-immortal-mind-manifesto/) fragt, wie Wissen den Wandel überleben kann. Context Engineering verbindet dieses Wissen mit den Entscheidungsträgern.

Unser Ziel ist nicht eine KI, die alles weiß oder alles kann. Es ist eine Architektur, in der Intelligenz wachsen kann, ohne still zu expandieren Autorität.

**Context Grounds.** Wissen gibt Entscheidungen eine Grundlage.<br>
**AI Thinks.** Agenten analysieren und schlagen vor.<br>
**Humans Govern.** Menschen bestimmen Regeln und Grenzen.<br>
**OpenKubes Executes.** Vertrauenswürdige Mechanismen führen autorisierte Aktionen durch.<br>
**Evidence Proves.** Scoped-Verifikation stellt fest, was passiert ist.

[Erkunden Sie den lebenden Wissensgraphen](/knowledge-graph/) · [Zurück zur Architekturserie](index.md)
