# Hundefutter: Autonome Software Engineering

*OpenKubes mit OpenKubes entwickeln.*

![Vorgeschlagene OpenKubes ASE Architektur](openkubes-ase-architecture.svg)

*Research & Engineering — Vision und vorgeschlagene Architektur; experimentelle Validierung ist geplant.*

## Was ist, wenn eine Software-Plattform sich selbst aufbauen könnte?

Bei OpenKubes erforschen wir, wie Agentic AI, Kubernetes, Security, Governance und Human-on-the-Loop Prinzipien eine neue Generation autonomer Infrastrukturoperationen ermöglichen können.

Aber was ist, wenn wir dieselben Prinzipien auf unseren eigenen Software-Engineering-Prozess anwenden?

Was ist, wenn KI-Ingenieure unabhängig Funktionen implementieren, Code überprüfen, Fehler beheben, Containerbilder erstellen, Infrastruktur bereitstellen, End-to-End-Tests durchführen und überprüfbare Nachweise erbringen könnten – ohne dass bei jedem einzelnen Schritt eine menschliche Zulassung erforderlich wäre?

Dies ist die Motivation hinter **OpenKubes Autonomous Software Engineering (ASE)**.

*Entwickeln Sie OpenKubes nach den Prinzipien von OpenKubes.**

## Über die KI-unterstützte Codierung hinaus

KI Coding Assistenten haben geändert, wie Entwickler Software schreiben. Allerdings ist die Generierung von Code nur ein Teil des Software-Engineering Lebenszyklus.

Der Aufbau zuverlässiger Software erfordert Verständnisanforderungen und architektonische Einschränkungen, die Implementierung und Erprobung von Änderungen, die Durchführung unabhängiger Code- und Sicherheitsüberprüfungen, die Lösung von Überprüfungsergebnissen, den Bau und die Veröffentlichung von Artefakten, die Bereitstellung und Validierung echter Infrastruktur sowie die Sammlung von Beweisen.

Unser Ziel ist es, diese Aktivitäten in einen geregelten, zunehmend autonomen Engineering-Lebenszyklus zu verbinden. Wir versuchen nicht, Menschen aus dem Software-Engineering zu entfernen.

## Vom Mensch-in-der-Loop zum Mensch-auf-die-Loop

Der Mensch definiert Ziele, Grenzen und Regeln, unter denen Engineering-Agenten arbeiten. Er bleibt für Produktrichtung, Architektur, Risikoakzeptanz und Autorisierung verantwortlich.

Agenten arbeiten autonom innerhalb dieser Grenzen. Menschliche Eingriffe werden notwendig, wenn ein Agent auf eine Situation außerhalb seiner Genehmigung trifft, sein Budget überschreitet, eine Sicherheitspolitik verletzt oder ein Qualitätstor nicht erfüllen kann.

**Autonomie ist nicht das Fehlen von Kontrolle. Es ist die Fähigkeit, unabhängig innerhalb explizit durchgesetzter Grenzen zu arbeiten.**

## Vom Entwickler-Workspaces zu autonomen Engineering Workspaces

Wir stellen uns vor, dass sich der [OpenKubes Developer Workspace](../developer-workspace/index.md) über eine traditionelle Entwicklungsumgebung hinaus zu einer geregelten Ausführungsumgebung für menschliche Entwickler und autonome Engineering-Agenten entwickelt.

Anstatt einen anderen Codierungsagenten zu bauen, beabsichtigen wir, bestehende Agentenlaufzeiten, einschließlich OpenCode und Codex, zu bewerten und zu integrieren. OpenCode ist eine Kandidatenreferenzlaufzeit; Codex bietet einen alternativen nativen Ausführungspfad. Unser Ziel ist es, autonome Engineering-Laufzeit unabhängig, modellagnostisch, sicher und evidenzgesteuert zu machen.

Die vorgeschlagene ASE-Erweiterung muss die Entwickler-Workspace Authority-Grenze (ADR-Platform-039) erhalten: Zusammenführen, Freigaben und Deployment Authority bleiben außerhalb des Codierungs-Agenten-Arbeitsraums. Vertrauenswürdige externe Steuerungen regeln Übergänge.

**Jedes Modell. Jeder Agent. Jede Infrastruktur. Geregelt durch OpenKubes.**

## Ein autonomes Engineering-Team

- **Mensch:** Verantwortlich für Produkt und Technik.
- **ChatGPT:** Architektur, Spezifikationen und Akzeptanzkriterien.
- **Codex / OpenCode:** Implementierung, Testung und Korrektur durch austauschbare Laufzeiten.
- **OK Dot:** Vorgeschlagener unabhängiger Code, Sicherheits- und Architekturprüfer.
- **Claude und Zwilling:** Optionale zusätzliche unabhängige Perspektiven.

Umsetzung und Überprüfung sollten unabhängig bleiben. Überprüfungsergebnisse sollten automatisch zum Durchführungsbeauftragten zurückkehren und einen begrenzten Korrektur- und Validierungszyklus auslösen.

## Der autonome Engineering Loop

**Voraussetzungen → Implement → Test → Test → Fix → Commit → Push → Build → Deploy → Valid → Evidence → Next Task**

Jeder Übergang sollte durch explizite Qualitätstore geregelt werden. Jedes Engineering-Ergebnis sollte rückverfolgbar sein. Jede autonome Aktion sollte innerhalb eines autorisierten Rahmens bleiben.

Vertrauenswürdige externe Bereitstellungssysteme statt des Codieragenten selbst steuern geschützte Zusammenführungen, Veröffentlichungen und Bereitstellungen. Persistente Checkpoints und Recovery-Mechanismen sollen eine sichere Fortsetzung nach Unterbrechungen ermöglichen, ohne blind wiederholte Nebenwirkungen.

## Sicherheit und Governance nach Gestaltung

Langfristige Agenten dürfen sich nicht allein auf zeitnahe Beschränkungen verlassen. Wir beabsichtigen, technisch durchgesetzte Mechanismen zu untersuchen für:

- Least-privilege Anmeldeinformationen und isolierte Engineering-und Infrastruktur-Umgebungen.
- Zeit, Token und Infrastrukturbudgets.
- Geschützte Filialen und kontrollierte Fusionsrichtlinien.
- maschinenlesbare Annahmekriterien und unabhängige Sicherheitsüberprüfung.
- Persistente Prüfpfade, Beweise und automatische Stoppbedingungen.
- Schutz vor unbefugten zerstörerischen Vorgängen und Zugang zur Produktion.

Ein Agent darf nicht in der Lage sein, die Politik oder Akzeptanzkriterien zu schwächen, die für die Bewertung seiner Arbeit verwendet werden.

Sicherheit und Regierungsführung sind Voraussetzungen für sinnvolle Autonomie, nicht Hindernisse dafür.

## Hundefutter für unsere eigene Architektur

OpenKubes ASE ist ein Experiment im Hundefutterbau. Wir wollen untersuchen, wie unsere Agentic KI, Security Contracts, Human-on-the-Loop Governance, kapazitätsbasierte Autorisierung und evidenzgesteuerte Ausführungskonzepte auf die Entwicklung von OpenKubes selbst angewendet werden können.

Unsere bestehende Kubernetes-Lebenszyklusautomatisierung und isolierte Laborumgebungen aus dem Metall bilden eine praktische Grundlage für diese Experimente. Anstatt autonome Agenzien ausschließlich durch synthetische Codierungs-Benchmarks zu bewerten, wollen wir sie mit realen Engineering-Problemen in Bezug auf reale Infrastruktur herausfordern.

## Adoptieren Sie zuerst. Erweitern Sie Zweite. Bauen Sie Letzte.

Wir haben nicht die Absicht, eine andere Agent-Engine zu bauen, nur weil wir können. Unser erster Schritt ist es, vorhandene Technologien, einschließlich OpenCode Ausführung Schnittstellen, Codex CLI/SDK, persistente Engineering Workspaces, GitHub Actions, GitLab CI/CD und unsere bestehende OpenKubes Lebenszyklusautomatisierung zu bewerten.

Nur wenn die vorhandenen Fähigkeiten unzureichend sind, werden wir zusätzliche Orchestrierungs- oder Governance-Komponenten einführen.

Das Ziel ist kein anderer Rahmen. Ziel ist zuverlässiges, sicheres und messbares autonomes Software Engineering.

## Von Stunden zu Tagen

| Ebene | Zielautonomie | Anwendungsbereich |
|---|---|---|
| Stufe 1 | 2–4 Stunden | Durchführung und Erprobung |
| Stufe 2 | 8–12 Stunden | Unabhängige Bewertungen, Korrekturen und Builds |
| Stufe 3 | 24 Stunden | Infrastrukturausbau und E2E-Validierung |
| Stufe 4 | 48 Stunden | Mehrere technische Meilensteine |
| Stufe 5 | Kontinuierlich | Reguliertes, rückständiges Engineering |

Dies sind Forschungsmeilensteine, nicht Behauptungen der derzeit erreichten Fähigkeiten. Fortschritt hängt von nachgewiesener Zuverlässigkeit, Sicherheit, Engineering-Qualität und operative Beweise ab, nicht einfach davon, wie lange ein Agent laufen kann.

## Unser erstes Experiment

Nach Abschluss unseres Clusters Bring Your Own Host (BYOH) der Klasse MVP planen wir unser erstes autonomes Engineering-Experiment.

Eine echte OpenKubes-Entwicklungsaufgabe wird einem Ingenieuragenten innerhalb einer explizit autorisierten Umgebung zugewiesen. Etwa zwei bis drei Stunden lang versucht der Agent, die Aufgabe ohne routinemäßiges menschliches Eingreifen umzusetzen, zu testen und zu validieren.

Wir werden technische Qualität, Akzeptanzkriterien Compliance, autonome Aufgabenerfüllung, menschliche Eingriffe, Fehlerrückgewinnung, Sicherheit und Richtlinienkonformität, Ausführungskosten, Ressourcenverbrauch sowie Vollständigkeit und Reproduzierbarkeit von Beweisen bewerten.

Ein vergleichender OpenCode/Codex-Lauf mit identischen Aufgabenkontrakten und Start von Revisionen ist ein Kandidaten Follow-up, abhängig von Entdeckung und Modellverfügbarkeit.

*Experimentelle Ergebnisse und gewonnene Erkenntnisse werden nach dem ersten Qualifikationslauf gesondert gemeldet. Es wird keine autonome technische Fähigkeit als durch diesen Artikel validiert beansprucht.*

## Eine Einladung an die Gemeinde

Autonomes Software-Engineering geht es nicht nur darum, KI-Agenten mächtiger zu machen. Es geht darum, Autonomie vertrauenswürdig, beobachtbar, regulierbar und nützlich zu machen.

OpenKubes ASE untersucht, wie diese Prinzipien in einer realen, Open-Source-Engineering-Umgebung zusammengeführt werden können. Wir beginnen klein, lernen von der tatsächlichen Ingenieurarbeit und erhöhen die Autonomie nur, wenn die Beweise es unterstützen.

** Die Zukunft der Software-Engineering kann nicht menschenfrei sein. Sie kann von Menschen regiert, agent-exekutiert und beweisverifiziert sein.**

Und wir wollen diese Zukunft offen erforschen, zusammen mit der Gemeinschaft.

---

*OpenKubes Forschung & Ingenieurwesen*

* Entwickeln Sie OpenKubes nach den Prinzipien von OpenKubes.*
