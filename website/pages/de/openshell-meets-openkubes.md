# Sicherung Agentischer Operationen: OpenShell erfüllt OpenKubes

<p class="ok-editorial-dates"><span>Veröffentlicht: <time datetime="2026-11-11">2026-11-11</time></span> <span class="ok-editorial-dates__separator" aria-hidden="true">·</span> <span>Zuletzt aktualisiert: <time datetime="2026-11-14">2026-11-14</time></span></p>

*Eine sichere Ausführung ist erforderlich. Regulierte Kubernetes-Operationen und unabhängige Überprüfung machen es vertrauenswürdig.*

*OpenKubes Architektur · November 11, 2026 · Architekturexploration*

> **Status: Architecture proposal — keine Integrationsmeldung.** OpenKubes hat nicht OpenShell integriert oder produktionsqualifiziert. [ADR-Platform-042](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-042-openshell-hosted-external-agentic-operations.md) ist **Vorgeschlagen** und die technische Validierung steht noch aus. Dieser Artikel beschreibt eine Zielarchitektur und ihre erforderlichen Nachweise, nicht einen implementierten End-to-End-Betriebspfad.

![Vorgeschlagene OpenKubes-Integration: gehostete Agenten in einer OpenShell-Kandidatenlaufzeit und unabhängige externe Agenten konvergieren auf den gleichen nicht-autoritativen Diagnose- und Kandidatenschnittstellen, gefolgt von einem separat vertrauenswürdigen OpenKubes-Betrieb und Beweisgrenze.](openshell-openkubes-agentic-operations.svg)

## Zwei Probleme, zwei unterschiedliche Vertrauensgrenzen

KI-Agenten können Dateien lesen, Werkzeuge ausführen, APIs aufrufen und nützliche Empfehlungen geben. Diese Funktionen machen sie auch zu riskanten Infrastruktur-Clients. Prompte Anweisungen sind keine ausreichende Sicherheitsgrenze: Zugriff auf Anmeldeinformationen, Netzwerke, Prozesse und Plattform-APIs benötigen Durchsetzung außerhalb des Agenten.

**OpenShell** adressiert die *Execution Environment*: Sandbox-Isolierung, Durchsetzung der Laufzeitrichtlinien und kontrollierten Zugriff auf zugelassene Endpunkte und Anmeldeinformationen. Seine Betreuer beschreiben diese Mechanismen im [upstream OpenShell Repository](https://github.com/NVIDIA/OpenShell). Seine Kubernetes-Bereitstellung und seine Betriebsreife müssen noch für unsere Umwelt bewertet werden.

**OpenKubes Agentic Operations** adressiert eine andere Frage: *Was kann ein Agent von der Kubernetes-Plattform verlangen, zu ändern, wer genehmigt diese Änderung, und wie wird das Ergebnis unabhängig voneinander bewiesen?*

Diese Bedenken ergänzen einander, aber **Laufzeitisolation verleiht keine operative Autorität**. Ein sicher sandboxed Agent kann immer noch eine unsichere oder falsche Änderung vorschlagen.

## Unsere Richtung: Gehostete und externe AI-Agenten

Wir wollen, dass OpenKubes **beide** unterstützt, ohne zwei Governance-Modelle zu entwickeln.

### Gehostete Agenten: eine verwaltete sichere Ausführungslaufzeit

Ein OpenKubes-gehosteter Agent kann innerhalb einer OpenShell Sandbox ausgeführt werden. OpenShell ist unser **bevorzugter Kandidat für die standardmäßige gehostete Agentenlaufzeit**, vorbehaltlich einer erfolgreichen technischen und Sicherheitsvalidierung.

Ein gehosteter Agent sollte in der Lage sein, *genehmigte* Lese-only-Diagnostik, Begründung über Plattformkontext zu überprüfen und einen **nicht-autoritativen Operationskandidaten** einzureichen. Er darf keine direkten Schreibrechte über Kubernetes, geschützte Git-Referenzen, Genehmigungen, Finanzhilfen oder den autoritativen gewünschten Zustand API erben.

### Externe Agenten: Bringen Sie Ihren eigenen Rahmen mit

Organisationen betreiben bereits Agenten in vielen Frameworks und Trust Domains. Wir wollen nicht** OpenShell für jeden externen Agent benötigen.

Stattdessen sollten externe Agenten authentifizierte, explizit scoped OpenKubes-Schnittstellen verwenden und den **gleichen** Kandidaten, Überprüfung, Autorisierung, Ausführung und Evidenzpfad als gehostete Agenten passieren.

Dies hält ein nützliches Design-Versprechen: **Jeder kompatible Agent kann vorschlagen; nur die vertrauenswürdige Plattform kann genehmigen und ausführen.**

## Die OpenKubes Grenze: ein Agent schlägt vor, ein Mensch genehmigt

Die vorgeschlagene Sequenz ist absichtlich strenger als eine Generika-zu-`kubectl`-Integration:

1. Ein Agent verwendet gebundene, schreibgeschützte Diagnosen, um die Situation zu verstehen.
2. Es reicht einen ** nicht vertrauenswürdigen Kandidaten** mit authentifizierter, servergeprüfter Herkunft ein.
3. Vertrauenswürdige OpenKubes-Mechanismen validieren und kanonischisieren den Vorschlag gegen die maßgebliche Vorgängerrevision.
4. Eine authentifizierte menschliche Bewertungen und genehmigt den **exakten semantischen Übergang**, nicht eine KI-generierte Zusammenfassung.
5. Eine unabhängige politische Behörde stellt einen Zuschuss für den Übergang zu einer einzigen Nutzung aus.
6. Ein deterministischer Vertragsvollstrecker überprüft den Zuschuss; der maßgebliche gewünschte Staat wird durch Vergleichs- und Swapsemantik akzeptiert.
7. Bestehende Kubernetes, CAPI und GitOps Controller versöhnen den akzeptierten Zustand.
8. **Unabhängige Evidenz** legt das historische Übergangsergebnis fest. Aktuelle Gesundheit wird separat verfolgt.

Dies sind **vorgeschlagene End-to-End-Anforderungen**, nicht die Behauptung, dass alle Schritte heute umgesetzt und bewiesen werden.Unsere [Agentic Operations Reference Architecture](https://openkubes.org/agentic-operations-reference-architecture/) dokumentiert die Begründung und die aktuellen Nachweislücken.

**AI denkt. OpenKubes führt aus. Beweise beweisen.**

## Wenn CMCP passt — und wenn es nicht

Wir untersuchen CMCP/MCP als einen begrenzten, austauschbaren Weg, um Diagnosen und Kandidatenoperationen für Agenten zugänglich zu machen. Es ist ** nicht** eine Hintertür zur Kubernetes-Mutation, eine zweite politische Behörde oder eine unabhängige Quelle der Ausführungswahrheit.

OpenKubes-eigene versionierte Verträge bleiben maßgeblich; MCP kann diese Verträge Agenten als Adapter präsentieren. Die Wahl zwischen zentralisierten und föderierten MCP-Architekturen bleibt eine offene Designfrage.

Außerdem halten wir unseren bestehenden [Developer Workspace-Vertrag](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-039-developer-workspace-contract.md) getrennt: Ein Codierungsworkspace und ein Operations Agent können Isolationskonzepte teilen, dürfen aber nicht stillschweigend Privilegien oder Lifecycle Semantik teilen.

## OpenShell + Kyverno: Verteidigung in der Tiefe auf Kubernetes

Eine [CNCF Plattform-Engineering Anleitung, die am November 11, 2026](https://www.cncf.io/blog/2026/11/11/openshell-on-kubernetes-a-guide-for-platform-engineers/) veröffentlicht wurde, beschreibt eine weitere nützliche Grenze: OpenShell führt seine Sandboxen durch den Kubernetes **Agent Sandbox** API, während Kubernetes-native Zulassungs- und Netzwerkrichtlinien unabhängig die Ressourcen für ihre Ausführung einschränken können.

In der [Nirmata-Demonstration](https://github.com/nirmata/demo-openshell) verwendet **Kyverno** sechs validierende Richtlinien und eine in CEL geschriebene Mutierungsrichtlinie, um Sandbox-Definitionen und ausgewählte Kubernetes-Ressourcen zu überprüfen. Zu diesen Kontrollen gehören nichtprivilegierte Ausführung, restriktive OpenShell RBAC, begrenzte Arbeitsbelastung, verdaulich gepinnte Bilder, Standardressourcenanforderungen, Ressourcenobergrenzen und Einschränkungen bei der Einspritzung von Kubernetes Secrets in Sandbox-Umgebungsvariablen. **Cilium** setzt die Kubernetes NetworkPolicies durch; **OpenShell's Supervisor** setzt feinkörnigere Laufzeitbeschränkungen wie zulässige Anfragen und glaubwürdige Handhabung durch.

![Conceptual defense-in-depth model for OpenKubes: Kubernetes API Zulassung mit Kyverno, Hosted-Agent Runtime Controls über OpenShell, Cilium Netzwerkdurchsetzung und eine separate vertrauenswürdige OpenKubes Betriebsgrenze. Dies ist keine implementierte Integration.](openshell-kyverno-openkubes-defense-in-depth.svg)

*Conceptual OpenKubes Architektur, angepasst an die Aufgaben im [CNCF Plattform-Engineering Guide](https://www.cncf.io/blog/2026/11/11/openshell-on-kubernetes-a-guide-for-platform-engineers/) diskutiert. Es ist nicht die KarsSandbox Implementierung in anderen Gemeinschaftsdiagrammen gezeigt, noch eine Behauptung, dass diese OpenShell/Kyverno/OpenKubes Kombination läuft heute.*

Diese Kontrollen befassen sich mit unterschiedlichen Fragen:

| Grenzen | Was es kontrolliert | Was es tut *nicht* beweisen |
| --- | --- | --- |
| **OpenShell** | Ausführung von Agenten, Laufzeiten- und Anmelderechten pro Anforderung | Autorisierung zur Änderung des gewünschten OpenKubes-Status |
| **Kyverno** | Zulassung, Validierung und Mutation von Kubernetes-Ressourcen | Die Freigabe einer von einem Agenten angestoßenen Plattformoperation |
| *Cilium / Netzwerkpolitik** | Erreichbarkeit des Pod-Netzwerks | Genehmigung auf Antrag oder Betriebsergebnis |
| **OpenKubes** | Überprüfung des Trusted-Vorschlags, politische Genehmigung, deterministische Ausführung und unabhängige Beweise | Die Sicherheit einer Laufzeit, nur weil sie die Zulassung bestanden hat |

Das Beispiel ist **keine Produktionssicherheitsgarantie**. Im CNCF-Artikel wird ausdrücklich darauf hingewiesen, dass der ServiceAccount des Gateways immer noch Pods und NetworkPolicies direkt erstellen kann; die Produktionsverhärtung würde auch für diese Objekte eine Zulassungsabdeckung erfordern. Politische Lücken mit Anmeldeinformationen, Mieterisolation und alternativen Netzwerkpfaden müssen eher bewertet als geschlossen angenommen werden. Kyverno ist daher ein **candidate Referenz-Eintrittspolitikprofil** für OpenKubes-gehostete Agenten, keine obligatorische Abhängigkeit oder Ersatz für andere Policy Engines.

Unsere technische Bewertung umfasst die Reproduktion dieser Richtlinien in einer isolierten Kubernetes-Testumgebung, die Überprüfung sowohl erwarteter Geständnisse als auch absichtlicher Leugnungen, das Testen von Bypasspfaden und die Erhaltung der gleichen nur für den Kandidaten geeigneten OpenKubes-Schnittstelle für externe Agenten. Ob wir Kyverno neben OpenShell annehmen, wird den Beweisen folgen – nicht vorausgehen.

## Risikobasierte Autonomie: Wer definiert die Grenzen?

Eine wiederkehrende Frage der Community ist, wie KI-Agenten schnell in der Produktion reagieren können, ohne die menschliche Zulassung zu einem Engpass zu machen. Unser [vorgeschlagener ADR-Platform-042](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-042-openshell-hosted-external-agentic-operations.md) unterscheidet **Zulassungslatenz von Ausführungslatenz**.

Ein asynchroner, dauerhafter Überprüfungsfluss könnte CMCP einen nicht vertrauenswürdigen Vorschlag vorlegen lassen und es einem Agenten ermöglichen, andere Arbeiten zu trennen oder durchzuführen, während vertrauenswürdige OpenKubes-Dienste die Überprüfung handhaben. **Ein abgewarteter Vorschlag ist keine Autorisierung**, und CMCP ist nicht der Zulassungsmotor. Unter unserer aktuellen Architektur erfordern Agent-Ursprung Zustandsänderungen immer noch eine ausdrückliche menschliche Genehmigung für den genauen kanonischen Übergang.

Wenn wir weiter vorausschauen, können verschiedene Organisationen unterschiedliche Niveaus des operativen Risikos akzeptieren. Wir erforschen ** Politik-gebundene Autonomie**: eng gefasste, vom Menschen genehmigte Vorautorisierungen mit expliziten Eigentümern, Ablauf, Widerruf, Ressourcen- und Mieterbeschränkungen, Replay-Schutz und unabhängige Beweise. Dies ist ** Forschung, keine implementierte Fähigkeit oder eine genehmigte Ausnahme** der bestehenden Human-Zulassungsanforderung. Jede solche Änderung würde eine separate Architekturentscheidung und Sicherheitsvalidierung erfordern.

**Die Organisation definiert akzeptables Risiko. OpenKubes erzwungen die Grenzen. KI-Agenten arbeiten in ihnen.**

## Was wir vor der Übernahme von OpenShell beweisen müssen

Unsere geplante technische Machbarkeitsbewertung verfügt über explizite Akzeptanztore, darunter:

- Kann OpenShell reproduzierbar in einer Einweg-Kubernetes-Umgebung mit dokumentierten Voraussetzungen, Rollback- und Upgrade-Verhalten eingesetzt und betrieben werden?
- Kann ein gehosteter Agent-Zugriff **nur** zugelassene Diagnose und Kandidat-Einreichung, mit dem Deny-by-Default-Netzwerk und Anmeldeinformationen Zugriff?
- Werden direkte Kubernetes-Mutationen, geschützte Authority/Executor/Git APIs, verbotener Exgress und Cross-Tenant-Zugriff nachweislich verweigert?
- Traversiert ein unabhängig betriebener externer Agent mit OpenShell denselben Vorschlag und dieselbe Genehmigungsgrenze **ohne**?
- Werden Provenienz, politische Entscheidungen und unabhängige Beweise korreliert, ohne der eigenen Erfolgsbotschaft des Agenten zu vertrauen?
- Wie sehen Betriebskosten, Laufzeitalternativen, vorgelagerte Laufzeiten, Portabilitäts- und Restsicherheitsrisiken aus?

Bis diese Tore gemessen und überprüft werden, beschreiben wir nicht** OpenShell als integriert, produktionsbereit oder obligatorisch für OpenKubes. Core OpenKubes muss ohne Agent-Laufzeit voll funktionsfähig bleiben.

## Warum vor der Umsetzung einen ADR veröffentlichen?

Weil OpenKubes rund um **Contracts über Komponenten** gebaut wird. Wir wollen, dass die Community unsere beabsichtigten Vertrauensgrenzen vor der Implementierung überprüft.

[ADR-Platform-042: Hosted and External Agentic Operations with OpenShell](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-042-openshell-hosted-external-agentic-operations.md) ist jetzt öffentlich verfügbar mit **Vorgeschlagener** Status. Es beschreibt die architektonischen Alternativen, Konsequenzen und Beweise, die für eine Entscheidung erforderlich sind.

Bei der Vorbereitung von OpenKubes auf eine **potenzielle zukünftige CNCF Sandbox-Anwendung** sehen wir dies als Chance, offen mit der Cloud-native Community zusammenzuarbeiten, anstatt eine abgeschlossene Integration zu fordern.

Wir freuen uns darauf, OpenKubes auf der **KubeCon + CloudNativeCon Europe 2027 in Barcelona** vorzustellen; das genaue Format unserer Teilnahme ist noch nicht bekannt gegeben.

## Teilnahme an der Diskussion

Wir würden uns freuen, Feedback von den OpenShell und CNCF Communities zu erhalten, insbesondere über Agenten-Laufzeitisolation, Mietdauer, Politikdurchsetzung, sicheren Zugang zum Zertifikat und unabhängig überprüfbare Operationen.

**Wie autonom sollten KI-Agenten wirklich in der Produktion sein?**

Unsere Antwort beginnt mit einer Grenze: **Agenten schlagen vor; Plattformen regieren; Beweise beweisen.**

---

**Erweitern Sie die Arbeit:** [OpenKubes](https://openkubes.org/) · [ADR-Platform-042](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-042-openshell-hosted-external-agentic-operations.md) · [OpenShell upstream](https://github.com/NVIDIA/OpenShell) · [OpenKubes Agentic Operations](https://openkubes.org/agentic-operations-reference-architecture/)
