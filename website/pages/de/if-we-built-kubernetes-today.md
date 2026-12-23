# Wenn wir heute Kubernetes bauen, würden wir dann Kubernetes bauen?

<p class="ok-editorial-dates"><span>Veröffentlicht: <time datetime="2026-11-16">2026-11-16</time></span> <span class="ok-editorial-dates__separator" aria-hidden="true">·</span> <span>Zuletzt aktualisiert: <time datetime="2026-11-16">2026-11-16</time></span></p>

**Von deterministischer Infrastruktur zu intelligenten, menschenverwalteten autonomen Operationen.**

*OpenKubes · Architektur und Vision · November 2026*

---

## Eine Frage, die man sich stellen sollte

In 2014, Google eingeführt Kubernetes auf der Welt.

Seine Idee war mächtig: Anstatt Maschinen genau zu sagen, was zu tun ist, konnten Entwickler einen gewünschten Zustand beschreiben, und Kubernetes würde kontinuierlich arbeiten, um es geschehen zu lassen.

Dies änderte grundlegend, wie wir Software bauen und betreiben.

Aber stellen Sie sich etwas anderes vor.

**Was ist, wenn die Ingenieure, die Kubernetes in 2014 entworfen haben, Zugang zu der KI-Technologie hatten, die wir heute haben?**

Würden sie immer noch Kubernetes bauen? Oder würden sie ein intelligentes, selbstfahrendes Cloud-Betriebssystem schaffen, in dem KI-Agenten die Infrastruktur direkt verwalten?

Unsere Antwort ist einfach:

**Ja, wir würden immer noch Kubernetes bauen. Aber wir würden überdenken, wie Menschen, KI und Infrastruktur gemeinsame operative Entscheidungen treffen.**

Intelligenz sollte die Infrastruktur leiten, nicht die deterministischen Grundlagen ersetzen, die sie zuverlässig machen.

## Kubernetes hat etwas grundlegend Richtiges

Eine der größten Innovationen von Kubernetes ist seine deklarative Architektur.

Sie beschreiben den gewünschten Zustand. Kubernetes beobachtet den tatsächlichen Zustand und arbeitet kontinuierlich daran, den Unterschied zu vereinbaren.

Ein fehlgeschlagener Container kann neu gestartet werden. Workloads können verschoben werden, wenn Knoten nicht verfügbar sind. Bereitstellungen konvergieren zu ihren gewünschten Replikationszahlen.

Diese Mechanismen erfordern keine künstliche Intelligenz. Sie erfordern vorhersehbare, zuverlässige Technik.

Und genau deshalb arbeitet Kubernetes.

Die Einführung eines probabilistischen Sprachmodells in den kritischen Ausführungspfad eines Clusters würde Unsicherheit genau dort verursachen, wo Determinismus am wichtigsten ist.

Stattdessen kann KI helfen, Fragen zu beantworten Kubernetes wurde nie entwickelt, um zu beantworten.

## Vom gewünschten Zustand zu den gewünschten Ergebnissen

Kubernetes versteht Anweisungen wie:

*Run fünf Repliken dieser Anwendung.*

Aber Entwickler und Betreiber kümmern sich letztlich um die Ergebnisse:

*Halten Sie diese Anwendung zur Verfügung, halten Sie schnelle Reaktionszeiten aufrecht, beachten Sie die Sicherheitsanforderungen und bleiben Sie im Budget.*

Die Erreichung dieser Ergebnisse erfordert eine Korrelation der Telemetrie, die Untersuchung von Misserfolgen, die Bewertung von Kompromissen und die Entscheidung, ob eine Intervention helfen könnte.

Hier kann KI einen Beitrag leisten.

Aber ein Ziel zu verstehen ist nicht dasselbe wie die Genehmigung zur Änderung der Infrastruktur.

**Diese Unterscheidung steht im Mittelpunkt unserer OpenKubes Vision.**

## Der fehlende Link ist kein weiterer Controller

Kubernetes bietet bereits leistungsstarke Bausteine.

Autoskalierer wie HPA und KEDA passen die Kapazität an. Politische Motoren wie OPA und Kyverno setzen Regeln durch. GitOps-Tools versöhnen Änderungen. KI-gestützte Werkzeuge wie K8sGPT helfen Ingenieuren, Zwischenfälle zu untersuchen.

Wir brauchen diese Fähigkeiten nicht neu zu erfinden.

Was wir ansprechen wollen ist die Verbindung zwischen ihnen:

**Wie wird eine evidenzgestützte Diagnose zu einer genehmigten operativen Entscheidung, wie wird diese Entscheidung innerhalb von humangenehmigten Grenzen durchgeführt und wie überprüfen wir unabhängig deren Ergebnis?**

Jede Fähigkeit kann unabhängig existieren. Unser Ziel ist es, sie durch offene, versionierte Verträge mit konsistenter Autorisierung, Rückverfolgbarkeit und Verifikation zu verbinden.

Dies ist die architektonische Richtung, die wir mit OpenKubes erkunden.

## KI denkt. OpenKubes Executes. Beweise.

Unser Ansatz trennt drei Aufgaben.

### KI denkt.

KI-powered diagnostische Agenten beobachten Infrastruktur, korrelieren Metriken, Protokolle und Ereignisse, untersuchen Vorfälle und schlagen mögliche Maßnahmen vor.

Mit **Kubernautic**, unserer Erfahrung in Agentic Operations, wollen wir diese operative Intelligenz für Engineering- und Plattformteams zugänglich machen.

Aber eine KI-generierte Erklärung ist nicht automatisch die Wahrheit.

Eine Diagnose ist zunächst eine Hypothese. Sie muss in überprüfbaren Beobachtungen begründet und gegen alternative Erklärungen angefochten werden.

### OpenKubes wird ausgeführt.

OpenKubes bietet die souveräne Plattform-Stiftung, versionierte Verträge, Governance-Grenzen und deterministische Ausführungsarchitektur.

Agenten erhalten keinen uneingeschränkten Schreibzugriff auf Produktionscluster.

Vorgeschlagene Änderungen müssen durch vertrauenswürdige Autorisierungen, Richtlinienprüfungen und kontrollierte Durchführungsmechanismen gehen.

Wir bauen auf Kubernetes und etablierten Open-Source-Controller statt Einführung einer parallelen KI-Steuerungsebene.

Unser Engineering-Prinzip bleibt:

**Own die Verträge, nicht die Komponenten.**

### Beweise beweisen.

Eine Operation ist nicht erfolgreich, nur weil ein API-Aufruf `200 OK` zurückgibt.

Unabhängige Überprüfung, getrennt von dem Agenten, der die Maßnahme vorgeschlagen hat, muss feststellen, was tatsächlich passiert ist durch beobachtbaren Systemzustand, Telemetrie und deterministische Kontrollen.

Hat sich die Latenz verbessert? Hat sich der Arbeitsaufwand erholt? Wurden die genehmigten Grenzwerte eingehalten?

Nachweise belegen die beobachteten Ergebnisse und die Einhaltung definierter Bedingungen. Sie beweisen nicht automatisch, dass eine KI die einzig mögliche Ursache identifiziert hat.

Und wenn das Ergebnis ungewiss ist, muss die Plattform diese Ungewissheit anerkennen anstatt Erfolg zu behaupten.

**AI kann vorschlagen. Politiken genehmigen. Deterministische Systeme ausführen. Unabhängige Beweise überprüfen.**

## Menschen regieren. Agenten arbeiten innerhalb von Verträgen.

Sollte ein Mensch jede operative Aktion genehmigen?

Stellen Sie sich einen unerwarteten Verkehrsanstieg bei 3:00 AM vor.

Eine Anwendung erlebt erhöhte Latenz. Ein diagnostisches Mittel identifiziert unzureichende Kapazität als plausible Ursache und schlägt vor, seine Repliken von drei auf vier zu erhöhen.

Muss ein Administrator aufwachen, mehrere Dashboards inspizieren und diese kleine Einstellung manuell genehmigen?

In der Größenordnung, die menschliche Zustimmung für jede Aktion zu verlangen, schafft ein anderes Risiko: ** Genehmigung Müdigkeit**.

Ingenieure, die von plausibel klingenden AI-Empfehlungen überwältigt werden, können damit beginnen, sie ohne sinnvolle Überprüfung zu genehmigen.

Das menschliche Engagement bleibt bestehen, aber eine wirksame Aufsicht verschwindet.

Wir glauben, der bessere Ansatz ist **Human-on-the-Loop**, mit explizit gebundener Autonomie.

### Von der menschlichen Autorität zur nachprüfbaren Ausführung

Eine technische Erlaubnis antwortet, ob ein Agent ** eine Aktion ausführen kann**. Plattformrichtlinie bestimmt, ob er** sie ausführen kann**. Menschliche Autorität entscheidet, wann eine ausdrückliche Genehmigung oder eine vorab genehmigte Betriebsgrenze erforderlich ist. Und unabhängige Überprüfung – getrennt von dem Agenten, der die Aktion vorgeschlagen hat – stellt fest, was tatsächlich passiert ist.

In unserer konzeptuellen Architektur stellt **OpenKubes** die offenen, austauschbaren Verträge für Governance, Autorisierung, Fähigkeiten und Evidenz bereit. **Kubernautic** vereint diese Verträge in einer Enterprise Agentic Operations Erfahrung zusammen. Tools können über **MCP** erreicht werden, während eine vorgeschlagene **CMCP**-Koordinations-/Kontextebene der Plattformrichtlinie untergeordnet bleibt und niemals zu einer unabhängigen Quelle der Ausführungsbehörde wird. Vertrauenswürdige Ausführung und Kubernetes-Controller bleiben getrennt von KI-Überlegungen. Beweise fließen aus der Infrastruktur zurück in die Governance, so dass Ergebnisse überprüft werden können und unsichere Autonomie ausgesetzt werden kann.

![Conceptual OpenKubes target architecture showing Humans Government, OpenKubes contracts and governance, Kubernautic agentic operations, vertrauenswürdige Ausführung mit MCP und vorgeschlagene CMCP-Infrastruktur, Kubernetes-Infrastruktur und unabhängige Beweise für die Rückkehr in die Governance.](media/human-governance-cmcp-mcp-architecture.svg)

*Conceptual target architecture – keine vollständig implementierte Lösung. MCP bietet Werkzeugschnittstellen, keine Autorisierung; vorgeschlagene CMCP überschreibt nicht Plattformautorität oder Human Governance.*

Anstatt jede Routineaktion einzeln zu genehmigen, billigt der Mensch die Regeln, nach denen ausgewählte Aktionen auftreten können.

Wir nennen diese Regeln **Autonomieverträge**.

### Wie könnte ein Autonomievertrag aussehen?

Betrachten Sie dieses vereinfachte Beispiel für eine einzige Anwendung:

```yaml
# Illustrative concept — not an implemented OpenKubes API

workload: payment-api

allowedAction: scale-replicas

boundaries:
  minReplicas: 2
  maxReplicas: 8
  maxActionsPerHour: 2

preconditions:
  diagnosticEvidence: verified
  scalingBenefit: independently-validated

verification:
  metric: p99_latency
  target: below-500ms
  onFailure: suspend-and-alert

governance:
  approval: human-pre-authorized
  expiresAfter: 90d
```

Es handelt sich nicht um eine neue Kubernetes-Ressourcendefinition oder einen Anspruch auf bestehende Funktionalität. Es zeigt die Art von eng gefassten, vom Menschen genehmigten Betriebsvereinbarungen, die wir erforschen.

Selbst in diesem einfachen Beispiel wäre eine hohe Latenz allein keine Rechtfertigung für Skalierung. Die Plattform würde zunächst Beweise dafür benötigen, dass zusätzliche Nachbildungen eine angemessene Intervention sind.

Der Vertrag definiert, was zulässig ist, wie häufig eine Aktion stattfinden kann, welche Beweise erforderlich sind und wie der Erfolg bewertet wird.

Der Agent kann diese Grenzen nicht erweitern oder sich selbst autorisieren.

**Die menschliche Kontrolle erfordert nicht die Zustimmung des Menschen zu jeder Aktion. Sie erfordert menschliche Autorität über die Grenzen, innerhalb derer autonome Systeme funktionieren.**

## Autonomie muss wissen, wann sie aufhören soll

Die eigentliche Herausforderung der autonomen Infrastruktur ist es nicht, dass ein Agent eine Aktion durchführt.

Es verhindert, dass eine autonome Aktion eine schlechte Situation verschlimmert.

Was passiert, wenn zwei Agenten widersprüchliche Änderungen empfehlen? Wenn Telemetrie nicht verfügbar wird? Oder wenn eine Operation ausbricht und niemand weiß, ob der Cluster die Änderung akzeptiert hat?

Wenn mehrere Agenten gegensätzliche Maßnahmen vorschlagen, muss die Governance-Schicht konkurrierende Änderungen an den gleichen Ressourcen verhindern und die genehmigten operativen Prioritäten durchsetzen.

Blinde Wiederholungen könnten einen Ausfall verstärken.

Unser Ansatz ist bewusst konservativ:

**Fail geschlossen, nie raten.**

Wenn eine autonome Operation ein unsicheres Ergebnis hat, sollten weitere autonome Interventionen für die betroffene Arbeitsbelastung aufhören, bis die Situation unabhängig beurteilt wurde.

Wenn eine Nachprüfung nach der Ausführung zeigt, dass ein Eingriff nicht wirksam oder schädlich war, sollte das System die Autonomie aussetzen und einen Betreiber warnen.

Zeitkritische Sicherheitsmaßnahmen müssen weiterhin die Verantwortung für deterministische Runtime-Security-Mechanismen tragen, die unabhängig von der Verfügbarkeit von KI funktionieren können.

Und die vorhandenen Controller von Kubernetes müssen auch dann funktionieren, wenn die KI-Schicht nicht verfügbar ist.

Autonomie sollte die Widerstandsfähigkeit verbessern, keine weitere kritische Abhängigkeit einführen.

## Souveränität bedeutet, die Kontrolle zu behalten

Für uns geht es bei souveräner Infrastruktur nicht nur darum, Workloads in einem bestimmten Land oder Rechenzentrum zu betreiben.

Es bedeutet, die Kontrolle über ** wo Infrastruktur läuft, wo Betriebsdaten verarbeitet werden, welche AI-Modelle verwendet werden und wer befugt ist, die Plattform zu wechseln**.

OpenKubes ist auf offene Schnittstellen, austauschbare Komponenten und Bereitstellungsoptionen für nackte Metall-, private Infrastruktur-, Public Cloud- und Edge-Umgebungen ausgelegt.

Das ist umso wichtiger, wenn KI in Betrieb geht.

Organisationen sollten in der Lage sein, ihre Modelle auszuwählen, ihre Telemetrie zu kontrollieren, ihre Governance-Politiken festzulegen und ohne Abhängigkeit von einer einzigen Infrastruktur oder einem KI-Anbieter zu agieren.

**Souveränität ist nicht das Fehlen von Technologieanbietern. Es ist die Freiheit, sie zu wählen, zu ersetzen und zu regieren.**

## Was wir bauen auf

OpenKubes ist ein Open-Source Kubernetes Metarahmen für den Bau souveräner Infrastrukturplattformen.

Kubernautic baut auf dieser Basis als neue Erfahrung in Agentic Operations auf und verbindet KI-unterstützte Diagnostik mit Plattformwissen und operativen Workflows.

Unser Ziel ist es, zusammenzubringen:

**Intelligente Diagnose. Vertragsverwaltete Ausführung. Unabhängige Überprüfung.**

Wir ersetzen nicht Kubernetes Scheduler oder Abgleichschleifen. Wir untersuchen, wie bestehende Plattformverträge und vertrauenswürdige Ausführungspfade intelligente, rechenschaftspflichtige operative Entscheidungen unterstützen können.

Unser nächster Meilenstein ist bewusst bescheiden: Zeigen Sie ein begrenztes operatives Szenario, in dem ein Diagnostikum ein Problem identifiziert, einen evidenzgestützten Vorschlag erstellt und durch kontrollierte Autorisierung und Ausführung weiterleitet.

Längerfristiges Ziel ist die Unterstützung eng gefasster, vom Menschen anerkannter Autonomie für ausgewählte Maßnahmen mit geringem Risiko.

**Broad autonome Sanierung ist eine Richtung, die wir untersuchen, nicht eine Produktionsfähigkeit, die wir angeblich geliefert haben.**

## Also, würden wir Kubernetes wieder bauen?

Doch.

Wir würden immer noch ihr deklaratives Modell, Sollzustandsabgleichsschleifen, stabile APIs und Stiftungen für verteilte Systeme wollen.

Das sind keine Grenzen, die überwunden werden müssen. Sie sind die Grundlagen, die moderne Infrastruktur zuverlässig machen.

Aber wir würden eine intelligentere operative Erfahrung um sie herum aufbauen.

Eine, in der Menschen beschreiben die Ergebnisse, die sie brauchen.

Eine, bei der KI Ingenieuren hilft, komplexe Systeme zu verstehen.

Einer, in dem Menschen die Grenzen des autonomen Verhaltens regeln.

Und eine, in der unabhängige Beweise prüfen, was tatsächlich funktioniert hat.

Die nächste Generation der Cloud-Infrastruktur muss Kubernetes nicht weniger vorhersehbar machen.

**Es muss intelligente Operationen so rechenschaftspflichtig machen wie die Infrastruktur unter ihnen.**

---

### KI denkt. OpenKubes Executes. Beweise.

**Menschen regieren. Agenten arbeiten innerhalb von Verträgen.**

*Voreingestellt öffnen. Deklarativ nach Design. Souverän nach Architektur.*

Erkunden Sie [OpenKubes](https://openkubes.org/) und entdecken Sie unsere sich entwickelnde Erfahrung mit [Kubernautic Agentic Operations](https://kubernautic.com/).
