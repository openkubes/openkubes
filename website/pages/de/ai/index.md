# OK AI — KI-Workloads und Agentische Operationen

**Ihr Kubernetes Framework. Erbaut für das Zeitalter der KI.**

OK AI ist der AI-Fähigkeitsbereich von OpenKubes: Führen Sie selbstgehostete KI-Dienste auf Kubernetes aus und erkunden Sie explizit eingeschränkte, evidenzgesteuerte Agentenintegrationen. Es handelt sich um eine **Plattformfähigkeit**, keine separate Kubernetes-Distribution oder ein separates `ok-ai`-Quellenrepository.

## OK AI Chat — erste Vorschau von UI

[**Erkunden Sie den OK AI Chat UI Prototyp →**](chat-preview.md) – eine interaktive visuelle Vorschau mit nur Beispielantworten. Sie sendet keine Fragen an einen KI-Dienst oder öffentliches API. Keine Anmeldung erforderlich.

## OK AI Roadmap

Erkunden Sie den [four-agent OK AI Roadmap](ai-roadmap.md): **AI Assistant · AI Diagnostic Agent · AI SRE Agent · AI Security Agent**. Jeder Track hat seine eigenen Reife- und Nachweispflichten. Der SRE Track deckt die vorgeschlagene exakte HITL und zukünftige Forschungs-nur HOTL ab; dies ist keine Produktions vier Agenten Release.

## OK AI entdecken

| Kapazität | Zweck | Dokumentation |
| --- | --- | --- |
| **Open WebUI** | Selbstgehostetes Chat-Frontend für KI-Backends | [Open WebUI](open-webui.md) |
| **OpenClaw** | Optionales Agenten-Backend über den Agent Interface Vertrag | [OpenClaw](openclaw.md) |
| **Kagent & Platform Diagnostics** | Read-only-Diagnoseanbieter hinter dem HTTP/OpenAPI Vertrag | [kagent & Platform Diagnostics](kagent-platform-diagnostics.md) |
| *Agentische Operationen** | SRE HITL Vorschläge und zukünftige Forschungs-nur HOTL; unabhängige Autorisierung, Ausführung und Beweisgrenzen | [Agentische Operationen](agentic-operations.md) |
| **KI-Glossar** | Anfängerfreundliche Erklärungen von KI-Konzepten, von LLMs bis zu Agenten, RAG und Evaluierungen | [AI Glossar](ai-glossary-newbies.md) |

Der vorgeschlagene **AI Security Agent** bewertet das Risiko; er ersetzt niemals die unabhängige Policy Authority. Siehe das [four-agent Architekturdiagramm und Meilensteine](ai-roadmap.md).

## Architektur auf einen Blick

OpenKubes trennt die Managementebene, KI-Workloads, modelldienende Endpunkte und optionale Agenten. Das Framework definiert Verträge; ausgewählte Ökosystemkomponenten implementieren sie.

- **Management-Ebene:** Crossplane Claims können AI-Dienste mit autorisierten Workload-Clustern vereinbaren.
- *AI-Workload-Cluster (`ok-ai`):** Hosts KI-zugewandte Dienste wie Open WebUI, wo bereitgestellt.
- **Modell-Backend:** GPU-gestützte Dienste wie Ollama können separat bereitgestellt werden, abhängig von Infrastruktur und Netzwerkkonfiguration.
- **Agent-Grenze:** Optionale Agenten verbrauchen explizit definierte Schnittstellen und dürfen keinen uneingeschränkten Kubernetes-Zugriff still erben.

Die [AI-Plattformübersicht des Projektarchivs](https://github.com/openkubes/openkubes/blob/main/platform/ai/README.md) dokumentiert die Architektur und historische Bereitstellungsbeispiele. Behandeln Sie Beispiele als umweltspezifisch, bis Voraussetzungen und Versionen überprüft sind.

## Hier anfangen

1. Neu in OpenKubes? Verwenden Sie [Getting Started](../getting-started/), um zuerst Lokal oder Cluster zu wählen.
2. Haben Sie einen Kubernetes Workload-Cluster? Lesen Sie [Open WebUI](open-webui.md) und seine vorgelagerte Komponente README.
3. Bewerter? Lesen Sie [OpenClaw](openclaw.md), [agent & Platform Diagnostics](kagent-platform-diagnostics.md), [Agentic Operations](agentic-operations.md) und die relevanten ADRs vor Live-Tests.

**Quellenbesitz:** KI-Komponenten werden in [`openkubes/openkubes/platform/ai/`](https://github.com/openkubes/openkubes/tree/main/platform/ai) gehalten; Clusterspezifische Bereitstellungsinputs gehören zur jeweiligen Operatorumgebung und dem jeweiligen Repository. Diese Website ist ein geführter Einstiegspunkt, kein Ersatz für die sourceneigenen Runbooks.
