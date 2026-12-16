# KI denkt. OpenKubes Executes. Beweise.

<p class="ok-editorial-dates"><span>Veröffentlicht: <time datetime="2026-10-10">2026-10-10</time></span> <span class="ok-editorial-dates__separator" aria-hidden="true">·</span> <span>Zuletzt aktualisiert: <time datetime="2026-10-10">2026-10-10</time></span></p>

* Aufbau einer Referenzarchitektur für vertrauenswürdige Agentische Kubernetes Operationen*

*OpenKubes Architecture Team · Oktober 2026 · Architekturvorschlag v0.1*

> **Status: Vorgeschlagen — Kein Implementation Commitment.** Dieser Artikel stellt eine architektonische Absicht für die Gemeinschaftsdiskussion dar, nicht eine Release-Ankündigung oder einen Anspruch auf produktionsreife agent-originierte Mutationen.

![OpenKubes Agentic Operations Reference Architecture: Untrusted Agents bereiten Kandidaten vor; die vertrauenswürdige Kontrollebene regelt Zulassung und Autorität; Controller versöhnen sich; Beweise werden unabhängig überprüft.](./agentic-operations-reference-architecture.svg)

## Was passiert, wenn AI-Agenten Kubernetes betreiben?

KI-Agenten werden zunehmend in der Lage, komplexe Infrastrukturumgebungen zu verstehen. Sie können Kubernetes-Ressourcen überprüfen, Protokolle analysieren, Ereignisse korrelieren, Dokumentation interpretieren und Lösungen für operative Probleme vorschlagen.

Aber eine wichtige architektonische Frage bleibt:

**Sollte ein KI-Agent, der ein Problem verstehen kann, auch die Befugnis haben, die Infrastruktur zu ändern?**

Unsere Antwort ist **no**.

Bei OpenKubes glauben wir, dass Intelligenz und Autorität getrennt bleiben sollten. Ein KI-Agent kann dabei helfen zu bestimmen, was getan werden muss*. Die Plattform bleibt für die Validierung, Autorisierung, Ausführung und Überprüfung einer Operation verantwortlich.

Dies ist die Grundlage unserer vorgeschlagenen **OpenKubes Agentic Operations Reference Architecture v0.1**.

**AI denkt. OpenKubes führt aus. Beweise beweisen.**

## Warum Agentische Operationen?

Kubernetes bietet bereits leistungsstarke deklarative APIs, Controller und Abgleichmechanismen. Plattform-Engineering-Projekte bauen auf diesen Fähigkeiten auf, um Provisioning, Cluster-Lifecycle-Management, Networking, GitOps und Anwendungsbereitstellung zu automatisieren.

OpenKubes folgt einer vertragsorientierten Architektur, in der Plattformfunktionen unabhängig von ihren Implementierungen definiert werden.

Warum also KI-Agenten überhaupt einführen?

Da es einen wichtigen Unterschied gibt zwischen **Ausführung einer bekannten Operation** und **Verstehen, welche Operation geeignet sein könnte**.

Eine begrenzte, deterministische Ausführungsmaschine kann auf einen validierten Plan reagieren. Sie versteht nicht unbedingt, warum ein Cluster versagt, welche früheren Vorfälle relevant sein könnten oder welche alternative Konfiguration ein Ingenieur berücksichtigen sollte.

Das ist, wo KI-unterstützte Argumentation *könnte* Mehrwert.

Wir sehen sechs praktische Vorteile:

- ** Intelligente Fehlersuche.** Korrelieren Sie die Kubernetes-Bedingungen, Ereignisse, Protokolle, operative Evidenz und Runbooks, um priorisierte Hypothesen zu generieren, einschließlich Gegenbeweis.
- ** Natürlich-sprachliche Operationen.** Beschreiben Sie die operative Absicht gesprächsmäßig, während der Agent einen strukturierten, **nicht-autoritativen** Kandidaten vorbereitet.
- **Context-aware planning.** Vergleichen Sie Konfigurationen, Kapazitäten und erklärten Einschränkungen, bevor Sie eine entsprechende Änderung vorschlagen.
- ** Beständige Genesung.** Untersuchen Sie Fehlschläge und bereiten Sie alternative Pläne für die menschliche Überprüfung vor – versuchen Sie nie still eine Mutation erneut.
- ** Betrieblicher Wissenszugang.** Machen Sie ADRs, Architekturdokumentation und Runbooks leichter zu entdecken und zu verstehen.
- **Evidence-basierte Erklärungen.** Übersetze unabhängig überprüfbare Plattformergebnisse in zugängliche Betriebsberichte.

Dies sind **erwartete Vorteile**, nicht gemessene OpenKubes-Ergebnisse. Ihr Wert muss schließlich durch Operator-Zeit-Messungen, Diagnosegenauigkeit und operative Workflows nachgewiesen werden – nicht die Anzahl der eingesetzten Agenten.

## Verträge über Bauteile

Eines unserer Grundprinzipien ist:

**OpenKubes besitzt die Verträge, nicht die Komponenten.**

Eine Plattformfähigkeit sollte nicht von einer bestimmten Implementierungstechnologie abhängen. Eine Clusterlebenszyklusimplementierung kann sich ändern, während ihr Vertrag stabil bleibt.

Das gleiche gilt für KI-Agenten.

OpenKubes Agentic Operations sollte nicht von einem bestimmten Modell, Agenten-Framework oder Konversationsschnittstelle abhängen. OpenClaw, Kagent oder zukünftige Technologien können als Implementierungsprofile fungieren, wenn sie die entsprechenden Verträge einhalten.

Ebenso kann das Model Context Protocol (MCP) ein nützlicher **Adapter** für agentorientierte Interaktionen sein, darf aber nicht zur maßgeblichen Definition des Plattformverhaltens werden.

**Agenten bleiben austauschbar. Plattformverträge bleiben maßgeblich.**

## Die vorgeschlagene Referenzarchitektur

Wir stellen uns Agentic Operations als **optional Intelligence Layer** oberhalb der bestehenden OpenKubes-Control Plane vor.

Die Architektur trennt vier Verantwortungsbereiche.

### 1. Agentische Intelligenz — nicht vertrauenswürdig

KI-Agenten interpretieren natürliche Sprachanfragen, konsultieren autorisierte Lese-only-Diagnose, Grund über Bedingungen, und bereiten Kandidaten.

Ihre Ausgabe wird als **unvertrauenswürdige Eingabe** behandelt. Agenten können nicht direkt autoritativen gewünschten Zustand mutieren, Änderungen genehmigen, politische Zuschüsse erteilen oder den Lebenszykluserfolg erklären.

### 2. Vertrauenswürdige Plattform-Steuerungsebene

Eine vorgeschlagene Schnittstelle für den Kandidatenantrag akzeptiert die nicht-autoritative Anfrage des Agenten. Vertrauenswürdige Mechanismen etablieren authentifizierte Herkunft und Herkunft, führen deterministische Kanonikalisierung durch und leiten einen genauen semantischen Übergang ab.

Ein authentifizierter Mensch überprüft die **tatsächliche semantische Veränderung**, einschließlich effektiver Standardeinstellungen. Eine unabhängige Politikbehörde legt fest, ob dieser Übergang zulässig ist und bindet gegebenenfalls eine kurzlebige Einzelnutzungsberechtigung an sie.

Der bestehende auswechselbare Contract Executor überprüft die Autorisierung und führt gebundene Aktionen durch. Ein ausgewähltes Authority-Profil muss atomar den genauen gewünschten Zustandsübergang mittels Compare-and-Swap Semantik akzeptieren.

Keine dieser logischen Rollen erfordert zwangsläufig einen eigenen Mikroservice.

### 3. Bestehende Aussöhnungseigentümer

Der Agent wird nicht zu einem Kubernetes-Versöhner.

Cluster API und seine Anbieter, Networking Enablement, Kubernetes-Controller und GitOps behalten die Verantwortung für die Konvergenz ihrer jeweiligen Domains. Der Vertragsvollstrecker kann einreichen und beobachten; er wird nicht zum zweiten Eigentümer des Infrastrukturlebenszyklus.

### 4. Unabhängige Beweise

Eine Antwort auf ein Sprachmodell stellt keinen Erfolg dar.

Ein gültiges Ergebnis muss in verbindlichen Annahmen, dauerhaften Ausführungsaufzeichnungen und revisions- und generationskorrelierten Beobachtungen der verantwortlichen Controller begründet sein. Ein unabhängiger Prüfer sollte das Ergebnis ermitteln können **ohne der Interpretation des Agenten zu vertrauen**.

Das obige Diagramm zeigt **logische Vertrauens- und Eigentumsgrenzen**, nicht eine Reihe von bereitgestellten Diensten.

## Die Agenten schlagen vor, die Menschen genehmigen.

Betrachten Sie einen Entwickler fragen:

> Erstellen Sie einen Entwicklungs-Kubernetes-Cluster mit zwei Worker-Knoten, Cilium-Netzwerk und GitOps aktiviert.

In einer einfachen werkzeugbasierten Integration kann ein AI-Agent diese Anforderung direkt in Infrastrukturbefehle übersetzen.

Unser Vorschlag legt bewusst stärkere Grenzen zwischen Verständnis und sich verändernder Infrastruktur:

1. Der Agent bereitet einen ** nicht vertrauenswürdigen Kandidaten** vor, nicht verbindlich gewünschten Zustand.
2. Ein vertrauenswürdiger Service zeichnet authentifizierte, servergetestete Herkunft auf.
3. Ein deterministischer Kanonicalizer leitet den exakt geforderten Übergang aus der derzeit maßgeblichen Revision ab.
4. Ein geschützter Überprüfungsprozess zeigt den **human-visible semantic diff** und effektive Defaults; der Mensch stimmt genau dieser Überprüfung Artefakt.
5. Die Politikbehörde evaluiert den genauen Übergang und erteilt eine beschränkte Genehmigung oder Verweigerung.
6. Der Vertragsvollstrecker überprüft und fordert dauerhaft die Genehmigung vor einer möglichen Autoritätsmutation.
7. Das Authority-Profil akzeptiert die angeforderte Revision atomar – oder lehnt ein abgestreiftes/konfliktierendes Schreiben ab.
8. Bestehende Kontrolleure versöhnen den akzeptierten Zustand. Unabhängige Beweise überprüfen das historische Ergebnis.

Genehmigung ist **nicht** Akzeptanz. Annahme ist **nicht** Konvergenz. Erfolgreiche Einreichung ist **nicht** Nachweis der Bereitschaft.

Wenn die Operation verweigert wird, sollte keine autoritative Annahme oder Executor-Mutation auftreten. Ein Agent kann das politische Ergebnis erklären und einen anderen Kandidaten vorbereiten, aber es darf nicht überschreiben.

## Der Runner ist ein Implementation Detail

OpenKubes hat bereits eine begrenzte Contract Executor Implementierung durch die OK-147 Arbeit entwickelt. Seine Bausteine umfassen deterministische canonicalization, unterzeichnet Bühne Autorisierung, dauerhafte Ansprüche, gebundene Einreichung, Beobachtung und Belege Quittungen.

Dies sind wertvolle Grundlagen, aber sie bedeuten nicht, dass wir bereits den vollständigen agent-originierten Kontrollpfad umgesetzt haben.

Der Runner ist weder der Plattformvertrag noch eine autonome KI-Komponente. Seine Aufgabe besteht darin, einen bereits autorisierten Betrieb innerhalb definierter Grenzen auszuführen und zu beobachten.

Die vorgeschlagene Integration erfordert immer noch eine vertrauenswürdige Kette verbinden Kandidaten Provenienz, menschliche semantische Zulassung, Genehmigung, atomare gewünschte Zustand Annahme und unabhängige Überprüfung.

Wir sollten einen unterzeichneten Stufenzuschuss nicht mit menschlicher Genehmigung, einem Vollstreckungsanspruch mit Autoritätsannahme oder einer erfolgreichen Unterwerfung mit versöhnter Clustergesundheit verbinden.

## Was ist, wenn der KI-Agent falsch liegt?

Modelle können Anweisungen missverstehen, Konfigurationen erfinden, sich auf unvollständige Informationen verlassen oder durch bösartige Eingaben beeinflusst werden. Eine vertrauenswürdige Plattform sollte nicht von Modellunfehlbarkeit abhängen.

Unsere vorgeschlagenen Grenzen sind daher so konzipiert, dass sie** Modellfehler enthalten:

- Die Kandidaten werden nie zu einem maßgeblichen Staat, nur weil sie von einem Agenten emittiert wurden.
- Agenten können nicht direkt zu geschützten Zulassungen, Richtlinien, Executor oder Authority Mutation APIs gelangen.
- Der genaue kanonische Übergang und seine versionierte menschenlesbare Überprüfung sind zur Genehmigung verpflichtet.
- Die Autorisierung wird durch Identität, Publikum, Zeit, Übergang und Einzelnutzung eingeschränkt.
- Vielfältige Eingaben, abgestandenes Schreiben, Wiederholungsversuche und unsichere Annahmeergebnisse scheitern geschlossen.
- Kandidatenläden bleiben außerhalb aktiver Aussöhnung Beobachtungswege.
- Ein Agent kann seinen eigenen Erfolg nicht bestätigen.

Auf diese Weise kann die Intelligenz den Betrieb ** ohne Empfang der Infrastrukturbehörde** unterstützen.

## Beweise beweisen – auch wenn der Agent sagt, "Erfolg"

Stellen Sie sich einen Agenten vor:

> Der Kubernetes Cluster wurde erfolgreich erstellt.

An sich beweist diese Aussage nichts über den Zustand des Clusters. Der Agent kann eine erfolgreiche API-Antwort oder einen abgeschlossenen Eingabeschritt wiederholen.

OpenKubes unterscheidet die Autoritätsentscheidung, Ausführungsaktivitäten, Controllerbeobachtungen, **unveränderliches historisches Übergangsergebnis** und **dynamische aktuelle Gesundheit**.

Angenommen, ein Übergang von der Revision R17 zu R18 wurde erfolgreich realisiert.

Der historische Übergang bleibt **SUCCEEDED**. Spätere Driftänderungen **Aktuelle Gesundheit**, die neue Beobachtungen produzieren, ohne den Beweis für das frühere Ergebnis neu zu schreiben.

Diese Trennung ist besonders dann von Bedeutung, wenn Agenten sich ständig verändernde Systeme interpretieren. Ein Agent kann beide Ansichten erklären; es darf auch nicht die Autorität dafür sein.

## Ein praktisches Beispiel: Cilium ist nicht Ready

Stellen Sie sich einen neu erstellten Kubernetes Cluster vor, dessen Control Plane verfügbar ist, während die erforderlichen Netzwerkbedingungen unzufrieden bleiben.

Ohne Agentenunterstützung überprüft ein Ingenieur die Cluster API-Bedingungen, Cilium-Ressourcen, Ereignisse, Netzwerkprofile, CIDRs und Runbooks.

Mit der vorgeschlagenen Fähigkeit könnte ein Agent autorisierte diagnostische Beobachtungen korrelieren und eine Inkongruenz zwischen der erwarteten und beobachteten Cilium-Konfiguration oder Pod CIDRs untersuchen.

Das ist **eine hypothetische Diagnosehypothese**, keine verifizierte Ursache für einen tatsächlichen Vorfall. Der Agent muss die relevanten Beweise anführen und Alternativen anerkennen. Wenn er eine Konfigurationsänderung vorschlägt, erfordert diese Änderung immer noch kanonische Überprüfung, menschliche Zustimmung, politische Autorisierung und Autoritätsakzeptanz.

Der Wert ist keine uneingeschränkte Sanierung.

**Der Wert reduziert die Arbeit, die erforderlich ist, um von Symptomen zu einer informierten, überprüfbaren Entscheidung zu wechseln.**

## Optionale Intelligenz – keine weitere obligatorische Control Plane

OpenKubes muss funktionell bleiben, wenn ein AI-Agent, Modellserver oder Konversationsfrontend nicht verfügbar ist.

Kernlebenszyklusoperationen, politische Durchsetzung, Aussöhnung und Beweisverifizierung können nicht davon abhängen, ob ein Agent online ist.

Diese Referenzarchitektur erfordert auch keinen neuen AI Runner, einen dedizierten Agent Gateway Microservice, einen generischen Tool-Executor oder einen separaten Lifecycle Controller.

Die Architektur definiert ** Verantwortlichkeiten und Vertrauensgrenzen**, nicht eine Einkaufsliste von Komponenten.

## Was gibt es heute – und was bleibt vorgeschlagen?

In unserer schreibgeschützten Machbarkeitsbewertung im Oktober 2026 wurden sinnvolle Grundlagen identifiziert:

- Eine ADR-gesteuerte, vertragsbasierte Plattformarchitektur.
- Read-Only-Agentendiagnostik und ein dokumentierter KI-Beweis des Konzepts.
- Gebundene OK-147 Runner-Mechanismen für die Heiligsprechung, unterzeichnete Autorisierung, dauerhafte Ansprüche und Einreichungen.
- Beobachtung, Quittungen und ausgewählte DEV-Profil-Evidenzmechanismen.

Es fand auch wichtige fehlende Ende-zu-Ende-Elemente:

- Eine Schnittstelle zum Kandidatenantrag mit servergeprüfter Herkunft.
- Geschützte menschliche Zulassung eines genauen kanonischen semantischen Übergangs.
- Politische Autorisierung kryptografisch an diese Genehmigung gebunden.
- ADR-034-ähnliche atomare gewünschte Zustandsakzeptanz.
- Unabhängige Überprüfung der "vollständigen" Agent-Ursprungskette.

In der Machbarkeitsüberprüfung wurde der Ansatz als **durchführbar mit Bedingungen** beschrieben, nicht wie implementiert. In den vierzehn agentischen Annahmekriterien von ADR-035 an diesem Überprüfungspunkt wurde kein vollständiger PASS nachgewiesen. Es gibt einige grundlegende Quelltests und begrenzte DEV-Evidenz, aber dies ist **nicht** eine unabhängige Neuauflage der Full-Suite- oder Produktionsreifezertifizierung.

**OpenKubes Agentic Operations v0.1 ist eine vorgeschlagene Referenzarchitektur ohne Implementierungsverpflichtung.**

## Wie sollten wir den Erfolg messen?

Der Erfolg sollte anhand operativer Ergebnisse und nicht anhand von Modelldemos gemessen werden:

- **Zeit zu diagnostizieren:** Erkennen Operatoren glaubwürdige Wurzel-Ursache Hypothesen früher?
- **Recovery Planungsaufwand:** Können Teams genaue, rezensierbare Verwertungsalternativen schneller vorbereiten?
- **Human Provisioning Aufwand:** Verringert Kandidat Autoring Zeit für die Konfiguration ohne Erhöhung der Genehmigungsrisiko?
- ** Operateurarbeit:** Werden wiederholte Untersuchungsschritte eliminiert?
- **Erkennen Sie die Zugänglichkeit:** Werden ADR- und Runbook-Fragen schneller und genauer beantwortet?

Jede Bewertung muss Modelllatenz und Kosten, zusätzliche Überprüfungsarbeiten, Integrationswartungen, irreführende Diagnosen und Sicherheitsrisiken umfassen. Diese Vorteile sind Hypothesen, bis sie mit vergleichbaren Nicht-Agenten-Workflows gemessen werden.

## Der Weg nach vorn: eine Einladung, das Design herauszufordern

Bei dieser Initiative handelt es sich derzeit um **architectural intention and community review**. Wir verkünden keinen autonomen AI-Controller, kein neues Release oder ein Implementierungsdatum.

Wir begrüßen technische Herausforderungen für unsere Kandidaten-Isolierung, die Integrität der menschlichen Überprüfung, politische Grenzen, atomare Akzeptanz Semantik, Sollzustandsabgleichseigentum und unabhängiges Evidenzmodell.

Wir planen auch, die Ideen rund um KI Tinkerers Düsseldorf am **November 25, 2026** zu diskutieren.Die Veranstaltung ist eine Gelegenheit, die Architektur zu diskutieren, **nicht** ein Lieferverpflichtung für die komplette Fähigkeit.

Lesen Sie die Designquellen:

- [OpenKubes Entscheidungen über öffentliche Architektur](https://github.com/openkubes/openkubes/tree/main/architecture/decisions) — die maßgeblichen Design-Datensätze hinter diesem Vorschlag
- [Agentic Operations Artikel und Referenzdiagramm](https://github.com/openkubes/openkubes/blob/main/docs/agentic-operations-reference-architecture.md) — öffentlich verfügbare Quelle für diesen Artikel
- [ADR-Platform-001 — Verträge, nicht Komponenten](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-001-contracts-not-components.md)
- [ADR-Platform-004 — Runner als Implementierung Detail](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-004-runner-is-implementation-detail.md)
- [ADR-Platform-021 — Read-Only-Diagnostik (Draft)](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-021-read-only-platform-diagnostics-contract.md)
- [ADR-Platform-034 — Genehmigte Übergänge des gewünschten Zustands (vorgeschlagen)](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-034-ok-up.md)
- [ADR-Platform-035 — Hybride Intent- und Control-Plane Execution (vorgeschlagen)](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-035-hybrid-intent-and-control-plane-execution.md)
- [OpenKubes auf GitHub](https://github.com/openkubes)

---

**AI denkt. OpenKubes führt aus. Beweise beweisen.**

*Das Ziel ist nicht, KI-Agenten leistungsfähig genug zu machen, um Kubernetes zu steuern. Es ist, KI-unterstützte Operationen vertrauenswürdig genug für Plattform-Engineering zu machen.*
