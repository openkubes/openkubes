# WebUI auf OpenKubes öffnen

**Ein selbst gehostetes KI-Chat-Interface, das als Plattform-Fähigkeit zusammengesetzt ist.**

OpenKubes bietet eine Open WebUI-Komponente und ein Crossplane `OpenWebUIClaim` Beispiel. Das Chat-Frontend kann ein internes modelldienliches Backend wie Ollama verwenden. Ein vorhandener Workload-Cluster, Speicherbereitstellung, Netzwerkkonnektivität und vom Betreiber genehmigte Providerwerte sind Voraussetzung.

## Bauteilgrenzen

| Ebene | Verantwortung |
| --- | --- |
| WebUI öffnen | Mehrbenutzer-KI-Chat-Frontend |
| Crossplane `OpenWebUIClaim` | Deklarative gewünschte Zustands- und Zielclusterauswahl |
| Modell-Backend | Inferenz-Endpunkt getrennt betrieben |
| Cluster-Infrastruktur | Vernetzung, Speicherung und entsprechende Laufzeitpolitik |

**Kein einzeiliger universeller Installer:** Claims und Helm-Beispiele benötigen einen vorgesehenen Zielcluster und korrekte providerspezifische Einstellungen. Kopieren Sie keine Beispielendpunkte oder Speicher-/Sicherheitsrichtlinien direkt in eine Produktionsumgebung.

## Dokumentation und Beispiele

- [Component README](https://github.com/openkubes/openkubes/blob/main/platform/ai/open-webui/README.md) — Voraussetzungen, Installationspfade und operative Vorbehalte.
- [Crossplane Claim examples](https://github.com/openkubes/openkubes/tree/main/platform/ai/open-webui/crossplane/examples) — illustrative Manifeste, nicht produktionsspezifische Werte.
- [Crossplane Implementation](https://github.com/openkubes/openkubes/tree/main/platform/ai/open-webui/crossplane) — XRD und Zusammensetzung.
- [OK AI Übersicht](index.md) – wie die Fähigkeit in die breitere Plattform passt.

Für die genaue unterstützte Bereitstellungsprozedur, folgen Sie der Komponente gewartet README und das Runbook für Ihren ausgewählten Cluster.
