# Entwickler-Workspace — Validierung & Roadmap

OpenKubes validiert aktiv einen **vertragsgesteuerten Entwickler-Workspace** mit OpenCode als erstes Codierungs-Agent-Profil.

## Architekturrichtung und -bereitschaft — 20 Oktober 2026

Der Architektur-Entscheidungsträger registrierte einen ** bedingten GO zum Entwickeln und Testen** auf 2026-10-19. Auf 2026-10-20 akzeptierte der Entscheidungsträger [ADR-Platform-039](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-039-developer-workspace-contract.md) **als den Architekturvertrag**. Siehe die [aufgezeichnete bedingte Entscheidung](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-039-conditional-acceptance-record.md). Die Annahme stellt keine Implementierungsbereitschaft fest.

Alle [nine obligatorischen Bereitschaftsgates](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-039-readiness-gates.md) bleiben offen, bevor das Namespace-Profil vollständig konform genannt werden kann:

1. Erzwingen Sie Konnektivitätsberechtigungen für jedes Tool, über das Erlauben seines Endpunktes hinaus.
2. Verstärkte Lebenszyklus-Timer und Überprüfung Einschränkungen.
3. Export erforderlich Beweise dauerhaft vor der Reinigung; Sperren Sie Bereinigung, wenn der Export fehlschlägt.
4. Halten Sie abgeschlossene Aufgabenergebnisse unverändert, wenn sich die Laufzeit der Gesundheit ändert.
5. Geben Sie scoped Anmeldeinformationen durch den erforderlichen geheimen Vertrag.
6. Zeigen Sie vollen beobachtbaren Zustand: Bereitschaft, Ausfall, Beendigung, Aufgabenergebnisse und Beweise.
7. Reinigen Sie automatisch an den angegebenen Lebenszyklus-Grenzen, unter Einhaltung der Aufbewahrung.
8. Erlauben Sie die Erstellung, Anhaftung, Änderungen und Löschung getrennt von der eigenen Identität des Workspace.
9. Erzwingen Sie ein eindeutiges Review-Profil mit restriktiveren Tools und Anmeldeinformationen als die Entwicklung. Lokale Bearbeitungen und deklarierte Tests bleiben erlaubt; Merge Authority folgt nicht. Jede Ausnahme benötigt eine explizite Entscheidung über menschliche Architektur, eine Risikoerklärung und konkrete Sicherheitsnachweise. Keine Ausnahme wird angenommen genehmigt.

Implementation Besitzer für diese Tore noch warten Bestätigung. Aufnahme der Tore nicht erfüllen oder verzichten sie.

Für persistente Kapazität ist eine Konfigurationserklärung kein Nachweis. `runtimeEnforced: true` und sein Audit-Label sind Ansprüche, keine Zertifizierung. Jedes beworbene Backend benötigt einen eigenen unabhängigen `persistent-capacity-enforced`-Laufzeitnachweis unter der erforderlichen User-Namespace-Grenze (`hostUsers: false`). Das Entwicklungs-/Ortspfadprofil ist nicht kapazitätskonform. Separate Storage-Fixture-Beweise erweitern den Workspace-Proof nicht.

**Es gibt kein Produktionsangebot.** Architektonische Akzeptanz ist keine Produktionsgenehmigung. Volle Konformität und Produktionsbereitschaft werden nicht genehmigt. Der Produktionseinsatz braucht unabhängig zufriedene Bereitschaftstore und separate ausdrückliche Genehmigung. Produktionspublikation bedarf auch einer gesonderten Genehmigung. Diese Entscheidung fügt keine Umsetzung oder Laufzeitnachweise hinzu.

## Lieferstatus

| Öffentliche Quelle / Arbeitsbereich | Anwendungsbereich | Nachweise und verbleibende Arbeiten |
| --- | --- | --- |
| [Contract spike](https://github.com/openkubes/openkubes/tree/main/architecture/spikes/ADR-Platform-039) | Contract Spike und OpenCode-Bewertung | Gebundener Nachweis aufgezeichnet; Bereitschaftstore bleiben offen |
| [Namespace Referenzprofil](https://github.com/openkubes/openkubes/tree/main/platform/workspace/developer-workspace/crossplane) | Namespace-Referenzprofil mit OpenCode | Auf Einweg-Clustern nachgewiesener Ausgleich; nicht produktionsbereit |
| [Live Isolierung und Lebenszyklus-Proof](https://github.com/openkubes/openkubes/blob/main/platform/workspace/developer-workspace/crossplane/README.md#live-proof-disposable-clusters-only) | Lebendisolierung / Lebenszyklusvalidierung | Gebundener Einweg-Cluster-Beweis für Ressourcengrenzen, Driftkorrektur und UID-gebundenes Bereinigen aufgezeichnet; Nachweise für die Wiedereinführung/Wiederaufnahme von Persistenz sind getrennt; nachfolgend beschriebene Grenzwerte |
| [Zweiter Codierungs-Agent Laufzeitnachweis](coding-agents.md#opencode-and-the-second-runtime-proof) | Zweite Kodierungs-Agenten-Laufzeitvalidierung | OpenCode und Codex werden unter demselben überprüften Profil ausgeübt |
| [Kapazität stärkender Workspace-Speicher](https://github.com/openkubes/openkubes/blob/main/platform/workspace/developer-workspace/crossplane/README.md#hands-on-opencode-quickstart) | Reproduzierbare kapazitätsverstärkende Workspace-Speicher | Runtime Capacity Enforcement nachgewiesen auf Einweg-Clustern mit dem ok-storage-local-quota XFS Projekt-Quotenprofil; Cluster, Storage und Zulassungsaufbau reproduzierbar von Repository Entry Points; nicht produktionsbereit |
| [Benutzer-/Betreiberhandbuch](https://github.com/openkubes/openkubes/blob/main/platform/workspace/developer-workspace/crossplane/README.md#hands-on-opencode-quickstart) | Bedienerführung und OpenCode quickstart | Hands-on OpenCode quickstart (Live-Up / Live-Down) für Einweg-Cluster verfügbar; unterstützte Self-Service Installation bleibt zukünftige Arbeit |

*Beschreibt den Zustand des öffentlichen Repositorys ab 18 Oktober 2026.*

*Folgen Sie den oben genannten öffentlichen Quellen für den Nachweisumfang und die Implementierungsführung. Dies ist eine Referenzimplementierung, nicht produktionsbereit; die Tabelle beschreibt gezeigtes Verhalten und verbleibende Arbeit anstatt Ticketstatus.*

Eine geführte erste Auswertung finden Sie unter [Your First AI Coding Workspace](tutorial.md).

## Was bewiesen wurde

Das aktuelle [candidate-Urteil](https://github.com/openkubes/openkubes/blob/main/architecture/spikes/ADR-Platform-039/developer-workspace-verdict-v1.yaml) empfiehlt **GO** für weitere Arbeiten und zeichnet einen begrenzten Live-Proof auf, der 18/18 benötigte Effekte für OpenCode und Codex unter einem überprüften Namespace-Implementierungsprofil abdeckt.

Der Nachweis zeigt deklarierte Befehlsausführung und unabhängig geprüfte Fixture-Verifikation, ausgewählte Netzwerkbeschränkungen, ServiceAccount Token Controls, Ressourcen- und Speicherverhalten, Credential Checks und UID-scoped Bereinigung. Negative Kontrollen wurden verwendet, um fehlgeschlagene Vorraussetzungen erzeugte Fehler zu gewährleisten.

Die Crossplane-Referenzimplementierung wurde dann auf verfügbaren Talos-Clustern nachgewiesen: Aussöhnung und Driftkorrektur, Verweigerung von doppelten Workspace-Identitäten, die Operator/Non-Operator Authority-Grenze (einschließlich einer vollständigen Aufzählung dessen, wer den privilegierten Provider steuern kann), CPU-, Speicher- und Laufzeitspeicherkapazitäts-Durchsetzung unter User Namespaces, Zulassungsrichtlinien, die vorhanden sein müssen, bevor ein Workspace erstellt wird, sowie UID-gebundene Bereinigung für den Hands-On-Modus. Eine bewusst falsche Kapazitätsdeklaration wurde verweigert.

## Was noch nicht bewiesen wurde

- **Nicht Produktionsbetrieb:** Der Aussöhner ist nur auf Einweg-Clustern nachgewiesen; es gibt noch keine Requester-Rolle, Upgrade-Pfad oder Produktionsunterstützung.
- **Nicht feindselige Multi-Tenant-Isolierung:** Das Namespace-basierte Profil teilt den zugrunde liegenden Kubernetes-Kernel und vertraut seiner Infrastruktur.
- ** Nicht erschöpfende kridentielle Sicherheit:** Scoped credential Scans können nicht alle Datenexfiltration widerlegen.
- **Nicht Werkzeug-Level MCP Autorisierung:** getestete Erreichbarkeit nicht etabliert `approvedTools` Durchsetzung innerhalb des Agenten.
- ** Nicht reproduzierbare Bildaufbaubescheinigung:** aufgenommene Bildverdauungen sind keine End-to-End-Bescheinigungen.
- ** Keine Produktionsbehörde:** Agentenausführung bedeutet niemals die Genehmigung für Zusammenführung, Freigabe oder den Einsatz.

Die regierende [ADR-Platform-039](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-039-developer-workspace-contract.md) ist **Accepted as the architectural contract**. Die Live-Validierung ist aussagekräftige technische Beweise, nicht ein Produkt GA Ankündigung.

## Nächste Schritte

Ergänzen Sie die aktuellen Implementierungs- und Validierungsaufgaben, lösen Sie die verbleibenden Vertrags- und Sicherheitsgrenzen und erfüllen Sie die neun obligatorischen Bereitschaftstore. Dokumentieren Sie dann einen unterstützten Selfservice-Installationsfluss.

[Zurück zum Entwickler Workspace](index.md)
