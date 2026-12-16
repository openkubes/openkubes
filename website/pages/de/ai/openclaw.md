# OpenClaw — Optionales Agent-Backend

OpenClaw ist eine optionale Agentenimplementierung hinter dem OpenKubes **Agent Interface Contract**. Das Repository beschreibt eine token-authentifizierte, staatenlose Bereitstellung, die mit Open WebUI als agentengestütztes Modell integriert ist.

## Architektur und Grenzen

- Open WebUI stellt die chat-orientierte Schnittstelle zur Verfügung; Agentenlaufzeiten bleiben hinter einem definierten Vertrag austauschbar.
- Plattformdiagnostik wird über die beschränkte, schreibgeschützte Diagnose/MCP-Schnittstelle und nicht durch vererbte Administratordaten abgerufen. [kagent & Platform Diagnostics](kagent-platform-diagnostics.md) erklärt das erste Diagnoseanbieterprofil.
- Agent-Integrationen müssen explizite Autorisierung, Werkzeuggrenzen und Beweissammlung respektieren.
- Experimentelle PoC-Arbeiten und Roadmap-Einträge dürfen nicht als allgemein verfügbarer Dienst für autonome Produktion interpretiert werden.

## Quelleseigene Dokumentation

- [OpenClaw-Komponente README](https://github.com/openkubes/openkubes/blob/main/platform/ai/openclaw/README.md) — Status, Architektur, Sicherheitskontrollen und komponentenspezifische Bereitstellungsführung.
- [Agentische AI-Implementierungsrichtlinie](https://github.com/openkubes/openkubes/blob/main/docs/agentic-ai-poc-guideline.md).
- [ADR-Platform-015 — Agentic AI](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-015-agentic-ai.md).
- [ADR-Platform-021 — Read-Only Platform Diagnostics](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-021-read-only-platform-diagnostics-contract.md).
- [Agentic Operations](agentic-operations.md) – breitere Referenzarchitektur und Governance.

**Betriebsnotiz:** Nur Agent-Deployments ausführen, nachdem Sie die aktuelle Komponente README gelesen und Ziel-Cluster-Zugriffs- und Sicherheitsanforderungen validiert haben.
