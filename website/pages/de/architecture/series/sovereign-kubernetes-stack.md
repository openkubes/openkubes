# Der Souveräne Kubernetes Stack

*OpenKubes, das Meta-Framework – und OKP, das architektonische Einhorn.*

![OpenKubes-Framework, offizielle Referenzverteilung OKP und unabhängig zusammengesetzte Distributionen](sovereign-stack.svg)

[OpenKubes Architecture Series](index.md) · Kapitel 01 · Architekturperspektive

Kubernetes hat uns eine außergewöhnliche Grundlage für den Bau von Plattformen gegeben. Es hat nicht entschieden, welche Infrastruktur wir besitzen müssen, welchen Speichersystemen wir vertrauen müssen, welche KI-Modelle über unsere Workloads denken können oder wer Änderungen genehmigen kann.

Diese Entscheidungen gehören den Menschen, die die Plattform bauen und bedienen.

Digitale Souveränität wird nicht einfach dadurch erreicht, dass Kubernetes auf einem Server in einem bestimmten Land installiert wird. Standortfragen sind ebenso wichtig wie die Fähigkeit, Lieferanten zu erholen, zu wechseln, das System zu verstehen und eine sinnvolle Kontrolle über seinen Betrieb zu behalten.

**Souveränität ist nicht der Besitz jeder Komponente. Es geht darum, die Freiheit zu behalten, Komponenten zu ersetzen, ohne Kontrolle, Wissen oder Vertrauen zu verlieren.**

Diese Freiheit ist ein architektonisches Ziel, nicht eine Behauptung, dass jeder Ersatz mühelos sei.

## Über traditionelle Verteilungen hinaus

Eine Distribution macht eine wertvolle Reihe von Technologie- und Integrationsentscheidungen im Namen ihrer Nutzer. Aber was passiert, wenn sich ihre Anforderungen ändern? Eine Speicherimplementierung kann nicht mehr den Einschränkungen einer Edge Deployment gerecht werden. Ein Infrastrukturanbieter kann ungeeignet werden. Eine KI-Laufzeit muss sich möglicherweise ändern.

Die Frage ist nicht, ob ein Vertrieb genügend Komponenten enthält, sondern ob die Garantien, auf die sich Verbraucher verlassen, eine Änderung der Umsetzung überleben können.

OpenKubes nähert sich diesem Problem eine Ebene über den einzelnen Werkzeugen: Es ist ein Framework zum Aufbau souveräner Kubernetes-Plattformdistributionen. Wir verwenden hier *meta-framework* als erklärenden Begriff für diese Architektur, nicht als neues Produkt oder Laufzeit.

## OpenKubes definiert das Framework. OKP beweist, dass es laufen kann.

**OpenKubes** definiert die Fähigkeitskontrakte, die Entscheidungsmethode und Vertragstests. **OpenKubes Platform (OKP)** ist die offizielle Referenzdistribution, die mit diesen Prinzipien erstellt wurde. Eine benutzerdefinierte Distribution, die mit OpenKubes gebaut wurde, ist keine andere OKP.

Die Analogie ist Yocto und Poky: ein Rahmen bietet die Mittel, um Verteilungen zu konstruieren; eine Referenzverteilung zeigt eine konkrete Montage. Dies ist die strukturelle Analogie, die in [ADR-Platform-022](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-022-distribution-framework-not-a-distribution.md) aufgezeichnet wird.

Eine wichtige Qualifikation: ADR-022 bleibt Draft, mit seiner Akzeptanzbedingung, die eine erste unabhängige externe Distribution erfordert. Die Rahmenarbeit ist daher noch nicht unabhängig durch eine zweite Distribution etabliert. Konformität muss immer die Vertragsversion und das anwendbare Profil identifizieren. Siehe die [kanonische Benennungsregeln](https://github.com/openkubes/openkubes/blob/main/NAMING.md).

## Von Fähigkeiten zu Beweisen

**Kapazität → Vertrag → Implementierungsprofil → Anbieterwerte → Vertragstests**

Stellen Sie sich eine Plattform vor, die dauerhaft gespeichert werden muss. Die Fähigkeit beschreibt diesen Bedarf. Im Vertrag steht, dass das Verhalten der Verbraucher davon abhängen kann. Ein Implementierungsprofil wählt eine Technologie, die sie erfüllen kann. Anbieterwerte konfigurieren diese Wahl für eine bestimmte Umgebung. Vertragstests prüfen die geltenden Garantien.

Das akzeptierte [ADR-Platform-001](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-001-contracts-not-components.md) erfasst das zentrale Prinzip: OpenKubes besitzt die Verträge, nicht die Komponenten.

Unterschiedliche Umgebungen benötigen unterschiedliche Garantien. Eine eingeschränkte Edge-Site ist kein Datacenter in Miniatur. [Constraint Envelopes](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-017-constraint-envelopes.md) garantiert explizit Umfang für die Betriebsumgebung. Ersetzbarkeit ist an die Erfüllung dieser Garantien geknüpft; es bedeutet keine automatische Migration des Zustands oder uneingeschränkte Interoperabilität.

## Acht Dimensionen der Souveränität

Die folgenden Dimensionen sind eine vorgeschlagene redaktionelle Linse für die Prüfung einer Plattform, nicht eine neue Vertrags-Taxonomie oder Zertifizierungssystem.

| Dimension | Die Frage, eine souveräne Plattform zu beantworten |
| --- | --- |
| Infrastruktur | Können wir wählen, wo unsere Workloads laufen und die anwendbaren Lebenszyklusoperationen validieren? |
| Technologie | Können wir eine Komponente ersetzen, während wir ihren Vertrag erhalten? |
| Vorhaben | Können wir Upgrades, Recovery und gewünschte Zustandsübergänge steuern? |
| Daten | Können wir Datenstandort, Zugriff, Aufbewahrung, Backup und Wiederherstellung steuern? |
| KI | Können wir Schlussfolgerungsanbieter und gebundene Agenten Zugang und Autorität wählen? |
| Wissen | Können wir die Gründe für Entscheidungen bewahren und dieses Wissen wiedergewinnen? |
| Governance | Können rechenschaftspflichtige Menschen operative Autorität definieren, überprüfen und widerrufen? |
| Überprüfung | Können wir zeigen, welche Garantien tatsächlich in einer benannten Umgebung gehalten werden? |

Das sind komplementäre Fragen, nicht acht unabhängige Produkte. Ein lokal gehostetes KI-Modell stellt keine Datensouveränität selbst her. Ein erfolgreicher Einsatz schafft keine Verwertbarkeit. Eine Open-Source-Lizenz schafft nicht allein die operative Unabhängigkeit.

## OKP — das architektonische Einhorn

Warum ein Einhorn? Nicht eine Bewertung, nicht der Anspruch, die einzige Plattform seiner Art zu sein, und nicht das Versprechen, dass jede Fähigkeit heute bereit ist.

Es ist eine Metapher für einen ungewöhnlichen architektonischen Ehrgeiz: Kombinieren Sie Infrastrukturwahl, austauschbare Technologie, kontrollierte Operationen, dauerhaftes Wissen und evidenzbasierte Governance in einer kohärenten Referenzverteilung.

Der Wert von OKP ist, dass dieser Ehrgeiz hat einen konkreten Platz zu testen. Erkunden Sie die [BYOH Advanced Guide](/docs/byoh/advanced-guide/) für scoped real-host Lebenszyklusarbeit, [OK Observability](/observability/contract/) für Fähigkeiten garantiert, und die [Living Knowledge Graph](/knowledge-graph/) für Git abgeleitete Architekturbeziehungen.

Der Graph ist bereits eine zugängliche Engineering-Wissensprojektion, nicht eine zertifizierte Ontologie. Die [AI Roadmap](/ai/ai-roadmap/) und [Experimentregister](/research/experiments/) unterscheiden absichtlich vorgeschlagene Agentenfunktionen von lokalen Laborergebnissen. Allgemeine autonome Produktionssanierung wird durch diese Experimente nicht etabliert.Die [ Verträge Inventar](https://github.com/openkubes/openkubes/blob/main/architecture/contracts-inventory.md) zeichnet die unterschiedlichen Reifegrade der Plattformverträge auf.

## Sicherheit zuerst, nicht Souveränität durch Behauptung

Die Kontrolle muss den Lebenszyklus überleben. Ein zurückgewonnenes System darf nicht stillschweigend widerrufene Autorität zurückgewinnen. Ein Agent, der eine Operation versteht, darf dadurch nicht das Recht erhalten, sie auszuführen.

[Security First](../security-first.md) ist die architektonische Grundlage. Human Governance, politische Durchsetzung, autorisierte Ausführung und Beweise sind separate Verantwortungen. Souveräne Operation erfordert mehr als den Besitz von Infrastruktur: es erfordert eine sinnvolle, testbare Kontrolle dieser Grenzen.

## Von der Infrastruktur zur Intelligenz

[Die Immortal Platform](/openkubes-self-healing-blog-post/) erforscht die Kontinuität der Infrastruktur. [Der Immortal Mind](/openkubes-ai-immortal-mind-manifesto/) erweitert diesen Ehrgeiz auf technisches Wissen.Der Living Knowledge Graph macht einige dieser Erkenntnisse heute erlebbar.

Unsere nächste architektonische Frage ist, wie man Agenten vertrauenswürdigen Kontext ohne Erteilung zusätzlicher Autorität geben. Context Engineering und Context as Code bleiben ein Thema der Entdeckung und ein zukünftiges Kapitel in dieser Serie.

*Context Grounds. AI Thinks. Humans Govern. OpenKubes Executes. Evidence Proves.**

Dies ist eine Richtung für Architektur und Verifikation, nicht eine Erklärung der vollumfänglichen Autonomie.

## Erstellen Sie Ihre eigene souveräne Kubernetes-Distribution

Stellen Sie OKP wie vorgesehen bereit, passen Sie es an oder verwenden Sie OpenKubes, um Ihre eigene souveräne Kubernetes-Plattformdistribution zu erstellen. Starten Sie, indem Sie die Fähigkeiten identifizieren, die Sie tatsächlich benötigen, die Einschränkungen Ihrer Umgebung und die Beweise, die Sie erwarten, bevor Sie einer Implementierung vertrauen.

Wir laden unabhängige Distributionshersteller ein, die Rahmenarbeit mit eigenen Profilauswahlen, Anbieterwerten und Vertragstests herauszufordern.

[Erkunden Sie die Architektur](../index.md) · [Erster Anfang](/getting-started/) · [Quelle Repository](https://github.com/openkubes/openkubes)

Weiter mit [Kapitel 02 — Die unsterbliche Plattform](/openkubes-self-healing-blog-post/) oder zurück zur [Architekturreihe](index.md).
