# OpenKubes Forschung

** Offene Fragen. Explizite Annahmen. Unabhängig überprüfbare Beweise.**

Forschung ist, wo OpenKubes untersucht Sicherheitsarchitektur, Kubernetes Lebenszyklusverhalten und experimentelle Ansätze **vor** werden sie akzeptiert Architektur Entscheidungen oder Produktionsfähigkeiten.

Forschungsergebnisse ändern einen ADR nicht automatisch, genehmigen eine Implementierung oder bescheinigen einen Einsatz.

## Forschungsbereiche

[![Policy-Bounded Autonomy Forschungsarchitektur Diagramm: Human Governance, unabhängige Autorisierung, Kubernetes Sollzustandsabgleich und Evidenz.](security/policy-bounded-autonomy.svg)](security/hitl-hotl-policy-bounded-autonomy.md)

* Forschungspapier 001 – eine überarbeitete Architekturhypothese, nicht implementiert HOTL Funktionalität. [Lesen Sie die Papierübersicht](security/hitl-hotl-policy-bounded-autonomy.md).*

### [Sicherheit und Vertrauen](security/index.md)

Menschliche Aufsicht, operative Autorität, geringstes Privileg, Widerruf, Wiedereinziehung und politikgebundene Autonomie.

### [Experimente & Evidence](experiments/index.md)

Reproduzierbare Validierung, negative Tests und deutlich scoped Evidence. Experimente stützen nur Ansprüche auf ihre getesteten Versionen, Profile und Bedingungen.

## Wie man den Forschungsstatus liest

| Status | Bedeutung |
| --- | --- |
| Forschungsentwurf | Untersuchung und Entwurfsvorschlag; keine unabhängige Validierung impliziert |
| Überprüfte Forschung | Unabhängiges Feedback wurde aufgezeichnet; offene Befunde bleiben sichtbar |
| Experimentelle Validierung | Spezifische Mechanismen werden getestet; individuelle Ergebnisse müssen PASS, FAIL oder NICHT PROVEN angeben |
| Architekturentscheidung | Normative Entscheidungen leben separat im [ADR-Repository](https://github.com/openkubes/openkubes/tree/main/architecture/decisions), mit eigenem Akzeptanzstatus |

Diese Bezeichnungen beschreiben **Dokumente und Beweise**, nicht einen Fortschritt in Richtung autonomer Infrastruktursteuerung.

Für etablierte Prinzipien siehe [Security First](/architecture/security-first/). Für Implementierungsgeschichten und Ankündigungen siehe [Blog](/blog/).

## Offene Forschung und Entwicklung

Frühere Themen waren Edge-Systeme mit knappen Ressourcen (Betriebssystem, GitOps, Images, Speicher und Autonomie bei Netztrennung), CLI-Design, die Erfassung von Anforderungen und die Abmeldung von Clustern. Prüfe vor dem Einstieg die [aktuellen Issues](https://github.com/openkubes/openkubes/issues) und die Forschungsbereiche auf dieser Seite.

[Community](../community/index.md)
