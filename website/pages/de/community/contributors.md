# Rollen und Einstieg

**Die Anmeldung zur OKCQ ist noch geschlossen.** Fragen, Tests, Fehlerberichte und Pull Requests sind schon jetzt willkommen. Die Rollen bauen nicht zwingend aufeinander auf. Du kannst direkt den Bereich wählen, der dich interessiert.

## Welche Rolle passt zu dir?

| Rolle | Deine Aufgabe | Voraussetzungen für die formelle Anerkennung |
|---|---|---|
| Learner | Lernen, Fragen stellen und Erfahrungen teilen | Keine |
| Test Contributor | Einen Test nachvollziehen und das Ergebnis erklären | Trainer abschließen und Standard Local (OKCQ-L) bestehen |
| Documentation Contributor | Eine Anleitung mit dem tatsächlichen Verhalten vergleichen | Trainer abschließen und Standard Local (OKCQ-L) bestehen |
| Engineering Contributor | Abgegrenzte Änderungen umsetzen und die Engineering- und Repository-Regeln einhalten | Trainer abschließen und Standard BYOH (OKCQ-B) bestehen, dazu mindestens CKAD, vorzugsweise CKA, oder eine ausdrücklich vom Gründer genehmigte und dokumentierte Ausnahme |
| Maintainer | Einen festgelegten Bereich betreuen | Nachgewiesene Kompetenz, einschlägige Erfahrung, passende Qualifikation und ausdrückliche Ernennung durch eine befugte Person für einen festgelegten Bereich |

Für Local ist ein isolierter Cluster vorgesehen, den du mit dem Console-Installer auf deinem Rechner erstellst. Passende Local-Ergebnisse kannst du für Test und Dokumentation verwenden. Jede Rolle wird getrennt bewertet und anerkannt. Für BYOH brauchst du je einen eigenen Host für Management, Control Plane und Worker sowie einen separaten Rechner zur Bedienung. Advanced HA (OKCQ-HA) ist eine freiwillige Zusatzaufgabe.

## Vom Lernen zur Anerkennung

1. Entdecke [OpenKubes](index.md) und seine Projekte.
2. Starte mit dem [Operator Trainer](https://trainer.openkubes.org/).
3. Tausche dich in [GitHub-Issues](https://github.com/openkubes/openkubes/issues) aus.
4. [Teste eine Änderung](testing.md), melde ein Problem oder reiche einen Pull Request ein.
5. Wähle eine Rolle, falls du eine Anerkennung möchtest.
6. Sobald die Anmeldung geöffnet ist, absolviere die erforderlichen Lektionen und die freigegebene Praxisaufgabe. Erstelle einen neuen isolierten Cluster, installiere die Console und prüfe beides.
7. Reiche nur bereinigte Ergebnisse über den freigegebenen privaten Weg ein, sobald er verfügbar ist.
8. Erkläre deine Entscheidungen und zeige einer unabhängigen, befugten Person eine aktuelle Prüfung.
9. Bei Erfolg erhältst du eine private Bestätigung für deine Rolle. Für eine öffentliche Nennung brauchen wir deine gesonderte Zustimmung.

OKCQ ist eine kostenlose Anerkennung durch die Community und von einer beruflichen Zertifizierung getrennt. Infrastruktur und externe Prüfungen können Geld kosten. Die Anerkennung gilt 24 Monate. Sie verleiht weder Repository-Rechte noch Befugnisse für Merges, Releases oder Infrastrukturzugriffe. Maintainer werden gesondert ernannt.

[Häufige Fragen](faq.md) · [Community](index.md)

## Projektarbeit

Lies die [Architekturentscheidungen](https://github.com/openkubes/openkubes/tree/main/architecture/decisions) und die [Engineering-Methode](https://github.com/openkubes/openkubes/blob/main/docs/platform-engineering-method.md). Begründe neue Abstraktionen mit konkreten Anwendungsfällen. Arbeite auf einem eigenen Branch, öffne einen Pull Request und führe die erforderlichen Prüfungen aus. Prüfe beim Review Gegenargumente und die Konsistenz über mehrere Entscheidungen hinweg. KI ersetzt weder CI noch menschliche Freigaben. Merge, Veröffentlichung und Systemzugriff brauchen jeweils eine eigene Berechtigung. Halte Zugangsdaten und vertrauliche Anbieterangaben privat.

| Repository | Aufgabe |
| --- | --- |
| [openkubes](https://github.com/openkubes/openkubes) | Framework, Architektur, ADRs und Wissensgraph |
| [ok-cluster](https://github.com/openkubes/ok-cluster) | Cluster-Lebenszyklus und CLI |
| [ok-baremetal-byoh](https://github.com/openkubes/ok-baremetal-byoh) | Infrastrukturanbieter für BYOH |
| [ok-storage](https://github.com/openkubes/ok-storage) | Speicherschnittstellen und Implementierungsprofile |
| [ok-observability](https://github.com/openkubes/ok-observability) | Beobachtbarkeit einzelner Cluster |
| [ok-local](https://github.com/openkubes/ok-local) | Alternative lokale Entwicklungsumgebung |
| [ok-linux](https://github.com/openkubes/ok-linux) | Betriebssystem und Edge-Profile |
| [ok-console](https://github.com/openkubes/ok-console) | Plattform-Console |
