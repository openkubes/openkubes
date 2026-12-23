# OpenKubes Architektur

**Kontrakte über Komponenten. Nachweise über Ansprüche.**

OpenKubes ist ein Framework für den Aufbau von Kubernetes-Plattformverteilungen. Die Plattform definiert stabile Kapazitätsgrenzen, während zugrunde liegende Tools und Provider austauschbar bleiben.

## Sicherheit zuerst — unsere Grundlage

** Sicherheit ist, wo OpenKubes Architektur beginnt.** [Lesen Sie die kurze Sicherheit Erste Einführung](security-first.md) zu sehen, wie unsere Plattform-Modelle teilen die gleichen Sicherheitsprinzipien, auch wenn ihre Implementierungen unterscheiden.

![BYOH, vCluster, VNC und HCP stehen auf der Security First Foundation.](security-first.svg)

## Architekturprinzipien

### Verträge über Bauteile

Der Rahmen legt fest, welche Fähigkeiten unabhängig davon, wie er umgesetzt wird, zur Verfügung gestellt werden müssen. Unterschiedliche Infrastruktur-, Clustermanagement- und Plattformserviceprofile können dieselben veröffentlichten Verträge erfüllen.

### Klare Autoritätsgrenzen

Gewünschter Zustand, Übergangsentscheidungen und Laufzeitabstimmung sind getrennte Verantwortlichkeiten. Werkzeuge und intelligente Assistenten können Operationen vorschlagen, aber maßgebliche Änderungen erfordern vertrauenswürdige Kontrollpfade.

### Evidenzbasierte Operationen

Die Akzeptanz der Plattform beruht auf inspizierbaren Beweisen und klar definierten Ergebnissen und nicht auf informellen Erfolgssignalen.

## OpenKubes Architektur-Serie

[From Infrastructure to Intelligence](series/index.md) – eine kuratierte Reise durch Souveränität, Infrastruktur, Wissen, Verträge und vertrauenswürdige Agentenoperationen. Starten Sie mit [The Sovereign Kubernetes Stack](series/sovereign-kubernetes-stack.md).

## Autonome Softwaretechnik

[Dogfooding: Autonomous Software Engineering](autonomous-software-engineering.md) erforscht kontrollierte Engineering-Agenten, unabhängige Verifikation und evidenzbasierte Autonomie als vorgeschlagene Erweiterung des Developer Workspace. Experimentelle Validierung ist geplant.

## Clusterlebenszyklus und CAPI Architektur

[OpenKubes Lifecycle Engine](../infrastructure/lifecycle-engine/index.md) – die anbieterneutrale Zielarchitektur für die kanonische Lebenszykluskoordination, native Aussöhnung, explizite Autorität und verifizierte Beweise.

Der [OpenKubes CAPI Architecture Blueprint](capi/blueprint.md) beschreibt die unabhängigen selbstverwalteten und zentralisierten Managementtopologien, das Schattenmanagement BYOH, explizites Eigentum und Fechten, Git-First-Konfiguration, geplante Blue/Green-Management-Übergabe und kalte Katastrophenrückgewinnung.

Die [seven Standalone CAPI Architekturentscheidungen](capi/decisions/index.md) werden im `ok-cluster` Repository beibehalten und hier aus einer gepinnten Revision importiert. Sie sind **akzeptierte Architekturentscheidungen**, nicht pauschale Ansprüche auf eine abgeschlossene Implementierung oder eine produktionsfähige E2E Validierung.

## Literaturhinweise

- [Agentic Operations Reference Architecture](/agentic-operations-reference-architecture/)
- [Der Vertrag ist der Guardrail](/the-contract-is-the-guardrail-blog-post/)
- [Vault Secret Contract](/vault-secret-contract-blog-post/)
- Entscheidungen zur [Quellenarchitektur](https://github.com/openkubes/openkubes/tree/main/architecture/decisions)
- [BYOH Advanced Guide](../docs/byoh/advanced-guide/index.md)

*Dies ist eine Einführung; normative Architekturentscheidungen bleiben im Git-Repository.*

## Von der Fähigkeit zum Beweis

**Kapazität → Contract → Implementation Profile → Provider Values → Contract Tests.** Ein Contract erfasst das erforderliche Verhalten unabhängig von seiner Implementierung. Der Observability Contract erfordert zum Beispiel die entsprechenden Fähigkeitsgarantien, um ihr Gate zu passieren; siehe [OK Observability](/observability/contract/).

Vermeiden Sie spekulative Abstraktionen: formalisieren Sie eine Struktur, wenn echte Konsumenten sie benötigen. Architekturentscheidungen und ihre Argumentation werden in den Quell-Repositorien beibehalten; der [Living Knowledge Graph](../knowledge-graph/index.md) liefert einen weiteren Kontext.
