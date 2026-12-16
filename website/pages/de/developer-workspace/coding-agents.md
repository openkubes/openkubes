# OpenCode & Coding-Agenten

**OpenCode ist die Referenzlaufzeit — nicht der Plattformvertrag.**

Das erste Entwickler-Workspace-Profil verwendet [OpenCode](https://opencode.ai/) als KI-Kodierungs-Agent, der innerhalb einer überprüften Kubernetes Namespace-basierten Ausführungsgrenze läuft.

## Was der Arbeitsbereich bietet

- Eine Quelle, die mit einem deklarierten Repository und Revision verbunden ist.
- Eine auswechselbare Coding-Agent-Laufzeit, mit dem Workspace-Dateisystem und eingeschränkten Rechenressourcen.
- Ein explizit ausgewählter Inferenzdienst, anstatt uneingeschränkten Zugriff auf jeden Modellendpunkt im Netzwerk.
- Scoped Git, Netzwerk und Werkzeug/MCP-Funktionen.
- Ein erklärter Verifizierungsbefehl mit unabhängiger Überprüfung des gemeldeten Ergebnisses des Agenten.
- Evidence Export und kontrollierte Reinigung für ephemere Arbeitsplätze.

Diese sind **angenommene Vertragssemantiken, deren Implementierung noch unter Validierung** steht, keine Garantien für einen allgemein verfügbaren gehosteten Arbeitsraum.

## OpenCode und der zweite Runtime-Proof

Das [ADR-Platform-039 Live-Proof-Paket](https://github.com/openkubes/openkubes/tree/main/architecture/spikes/ADR-Platform-039/live) dokumentiert eine limitierte Testversion, bei der **OpenCode und Codex** mit einer deklarierten Quellfixierung und Verifikation gegen dasselbe überprüfte Workspace-Profil liefen.

Beide Laufzeiten wurden unter den expliziten Einschränkungen des Nachweises ausgeübt, was die Auswechselbarkeit der Laufzeit als architektonische Richtung unterstützte. **nicht** beweist, dass jeder Codierungsagent, Modell oder Workload unterstützt wird.

## Verhältnis zu OK AI

[OK AI](../ai/index.md) kann modelldienende und Agent-bezogene Infrastruktur bereitstellen. Entwickler Workspace ist anders: es steuert die **coding Ausführungsumgebung**, Quellzugriff, Dateisystem, Anmeldeinformationen und Lebenszyklus.

Ein codierender Workspace kann einen genehmigten Inferenzendpunkt als Fähigkeit verbrauchen. Er darf keine Infrastrukturautorität erlangen, nur weil dieser Endpunkt oder der Workspace innerhalb von OpenKubes läuft.

## Gegenwärtiger Anwendungsbereich

Es gibt keinen schlüsselfertigen Workflow für den Produktionseinsatz. Zur Auswertung auf einem **disposable** Cluster bietet die Referenzimplementierung `make live-up` und `make live-down`, die einen OpenCode Workspace hochbringen und genau das entfernen, was sie erstellt haben. Breitere Zugriffskontrolle (Requester-Rolle) und Produktionslebenszyklusoperationen bleiben Implementierungsarbeit.

Um einer geführten Auswertung zu folgen, siehe [Your First AI Coding Workspace](tutorial.md).

Lesen Sie den [validierungsstatus](status.md) bevor Sie den Nachweis für Ihre eigene Umgebung auswerten.

[Zurück zum Entwickler Workspace](index.md)
