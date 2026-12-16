# Entwickler-Workspace — KI-gestützte Entwicklung auf Kubernetes

**Ein begrenzter Arbeitsbereich für Entwickler und Codierer. Verträge über Laufzeiten.**

OpenKubes Developer Workspace ist eine neu entstehende Plattform zur Ausführung von KI-unterstützten Codierungsworkflows in einer kontrollierten Kubernetes-Umgebung. **OpenCode** ist die erste Referenzcoding-Agentenlaufzeit; **Codex** wurde auch gegen denselben Vertrag ausgeübt.

Das Ziel ist eine portable **DeveloperWorkspace** Abstraktion, die Quelle, Ausführung, Identität, Konnektivität, Ressourcen, Lebenszyklus und Evidenz definiert – ohne ein bestimmtes Codierungs-Agentenprodukt oder Kubernetes Namespace Teil der permanenten Plattform API zu machen.

!!! info "Umsetzungsstatus"
    **Reference-Implementierung verfügbar; keine Produktion.** [ADR-Platform-039](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-039-developer-workspace-contract.md) ist **Akzeptiert** als architektonischer Auftrag; seine neun Bereitschaftstore bleiben offen. Der Kontrakt Spike berichtet, dass 18/18 Effekte für das überprüfte Namespace-Profil benötigt, und ein Crossplane-Simbaler für dieses Profil wurde auf Einwegclustern nachgewiesen. Es gibt **keine Produktionsangebote und keine Selbstbedienungs-Erstellung**: Nur Plattformbetreiber schaffen Workspaces.

## Entwickler-Workspace erkunden

| Thema | Was es umfasst |
| --- | --- |
| [Ihr erster KI Coding Workspace](tutorial.md) | Eine geführte erste Auswertung eines gebundenen Codierungs-Arbeitsraums |
| [Architektur & Vertrag](architecture.md) | Tragbare Workspace-Semantik, Isolation und Berechtigungsgrenzen |
| [OpenCode & Coding Agents](coding-agents.md) | OpenCode Referenzlaufzeit, Second-Runtime-Validierung und Schlussfolgerung |
| [Validierung & Roadmap](status.md) | Was der Live-Beweis zeigt, bekannte Grenzen und Lieferstatus |

## Autonome Softwaretechnik

Erkunden Sie die vorgeschlagene [Autonome Software Engineering Architektur](../architecture/autonomous-software-engineering.md), die den Entwickler-Workspace um externe Governance, unabhängige Verifikation und evidenzgesteuerte Engineering-Schleifen erweitert. Experimentelle Validierung ist geplant.

## Der Entwicklungsprozess

1. Deklarieren Sie das Quell-Repository und die Revision eines Workspaces, Laufzeitprofil, Modell-/Ausweiswahl und genehmigte Fähigkeiten.
2. Rendern Sie ein eingeschränktes Implementierungsprofil (derzeit ein Namespace pro Workspace).
3. Führen Sie einen zugelassenen Codierungsagenten innerhalb des Arbeitsbereiches aus, um die Quelle zu überprüfen, zu bearbeiten und zu testen.
4. Exportieren Sie Testergebnisse, Patches oder andere deklarierte Beweise vor der ephemeren Reinigung.
5. Halten Sie **Überprüfung, Zusammenführung, Freigabe und Infrastruktur-Übergangsbehörde außerhalb des Arbeitsbereichs**.

Dies ist ein Referenz-Workflow, **noch kein automatisierter Produktionsablauf**.

## Quelle der Wahrheit

- [ADR-Platform-039 — Entwickler-Workspace-Vertrag (Akzeptiert)](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-039-developer-workspace-contract.md)
- [Public workspace contract spike](https://github.com/openkubes/openkubes/tree/main/architecture/spikes/ADR-Platform-039)
- [OpenCode Namespace Referenzprofil](https://github.com/openkubes/openkubes/blob/main/platform/workspace/developer-workspace/crossplane/README.md#hands-on-opencode-quickstart)
- [Live Isolierung und Lebenszyklus-Proof](https://github.com/openkubes/openkubes/blob/main/platform/workspace/developer-workspace/crossplane/README.md#live-proof-disposable-clusters-only)
- [Referenzimplementierung (Crossplane-Fähigkeit)](https://github.com/openkubes/openkubes/tree/main/platform/workspace/developer-workspace/crossplane)

**Sicherheitshinweis:** Die Website verknüpft absichtlich nicht direkt mit rohen Laufzeit-Transkripten oder clusterspezifischen Betriebsnachweisen. Sie können Umweltdetails enthalten und erfordern eine unabhängige Überprüfung vor der Umverteilung.
