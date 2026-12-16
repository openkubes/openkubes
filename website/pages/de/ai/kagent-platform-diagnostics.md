# kagent & Platform Diagnostics

**Die schreibgeschützte Grundlage für den vorgeschlagenen KI-Diagnostiker.**

OpenKubes integriert [agent](https://github.com/kagent-dev/kagent) als **Providerprofil A** für den [Read-Only Platform Diagnostics Contract (ADR-Platform-021)](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-021-read-only-platform-diagnostics-contract.md). Dies ist ein *Diagnostik-Anbieter* für den vorgeschlagenen KI-Diagnostiker, kein weiteres Chat-Modell neben OpenClaw in Open WebUI exponiert.Die Rollen AI SRE und AI Security sind separate Funktionsspuren; der diagnostische Zugriff genehmigt keine Sanierung.

## Wie die Komponenten zusammenpassen

```text
Open WebUI (chat frontend)
        |
        v
OpenClaw (conversational consumer)
        |
        v
MCP adapter -> Platform Diagnostics Contract (HTTP + OpenAPI)
                  |
                  v
           kagent facade (Profile A)
                  |
                  v
         openkubes-platform-agent
                  |
                  +-- Kubernetes specialist
                  +-- Cilium specialist
                  +-- Observability specialist
                  +-- Helm / Argo specialists (declared)
                  |
                  v
         Scoped read-only Kubernetes tools
```

Die Fassade kartiert den öffentlichen Auftragsbetrieb in kagente Anrufungen und Formen zurück in das Vertragsschema. Interne Agentendelegation bleibt für den Verbraucher unsichtbar. A **deterministische Stub (Profil B)** übt Backend-Substitution aus, ohne den externen Vertrag zu ändern.

## Drei öffentliche Diagnoseoperationen

| Auftragsabwicklung | Zweck |
| --- | --- |
| `get_platform_health` | Zusammenfassung der beobachteten Gesundheit von Plattform-Ressourcen |
| `investigate_workload` | Untersuchen Sie eine spezifizierte Arbeitsbelastung durch begrenzte Diagnose |
| `collect_diagnostic_evidence` | Rücksendediagnostische Evidenz-Referenzen geeignet für unabhängige Beurteilung |

Diese Operationen werden durch den [machine-readable OpenAPI contract](https://github.com/openkubes/openkubes/blob/main/platform/ai/platform-diagnostics/contract/openapi.yaml) spezifiziert.Der Vertrag – nicht die kagent Implementation – definiert Inputs, Outputs, Capability Limits und Fehlersemantik.

## Sicherheit und Genehmigung

- Verbraucher wie OpenClaw empfangen*nicht** Kubernetes-Anmeldeinformationen.
- Das dokumentierte Kagent-Providerprofil gibt einen dedizierten ServiceAccount und einen **scoped Tools Server** an. Seine beabsichtigten Kubernetes Verben sind schreibgeschützt (`get`, `list`, `watch`) und **Secrets sind ausgeschlossen**. Laufzeitisolation und negative Autorisierungstests bleiben implementationsspezifische Nachweispflichten.
- Eine Aufforderung, ein Schreiben zu verlangen, ist keine Autorisierung. Die Auswahl der Werkzeuge allein reicht nicht aus: Nur Lesezugriff muss an der Kubernetes RBAC Grenze erfolgen.
- Sanierungsvorschläge und **Ausführung der genehmigten Sanierung** sind separate Phasen. Änderungen durchzuführen erfordert zusätzliche architektonische Genehmigung und ist **nicht** Teil des schreibgeschützten Diagnosevertrages.

## Stand und Grenzen der Umsetzung

Das Repository enthält das Provider-Profil, die Fassade, Vertragstests und den anbieterneutralen Stub. Auf dieser Seite wird **nicht** behauptet, dass jeder Spezialist live ist oder ein produktionsfertiger Betriebsagent den Cluster verändern kann.

Das [agent-Profil README](https://github.com/openkubes/openkubes/blob/main/platform/ai/platform-diagnostics/profiles/kagent/README.md) dokumentiert eine Bereitstellungszeitvoraussetzung für den scoped-Tools-Server: Bild, Argumente, Port und Transport müssen aus der installierten Kagent-Bereitstellung gelöst werden. Bis sie konfiguriert und aktiviert ist, können die von ihrem RemoteMCPServer abhängigen Spezialagenten nicht akzeptiert werden. Konsultieren Sie die sourceeigenen Runbooks und Live Evidence, bevor Sie die Bereitstellungsbereitschaft angeben.

Separate eigenständige Kagen-Tests in [`ok-cluster`](https://github.com/openkubes/ok-cluster/tree/main/ok-kagent/kagent) sind Auswertearbeiten und dürfen nicht mit dem schreibgeschützten Profil A-Vertrag verwechselt werden.

## Quellendokumentation

- [Platform Diagnostik Übersicht](https://github.com/openkubes/openkubes/blob/main/platform/ai/platform-diagnostics/README.md)
- [agent-Anbieterprofil A](https://github.com/openkubes/openkubes/blob/main/platform/ai/platform-diagnostics/profiles/kagent/README.md)
- [ADR-Platform-021: Read-Only Platform Diagnostics](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-021-read-only-platform-diagnostics-contract.md)
- [ADR-Platform-015: Agentische AI](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-015-agentic-ai.md)
- [OpenClaw Verbraucher](openclaw.md)
- [Vier-Agent AI Roadmap](ai-roadmap.md)\n- [Agentic Operations Referenz](agentic-operations.md)

[Zurück zu OK AI](index.md)
