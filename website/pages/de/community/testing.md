# Community-Tests

Hilf anderen, deine Beobachtung nachzuvollziehen. Du brauchst weder OKCQ noch eine Prüfung oder Slack. Auch wenn du einen Fehler nicht reproduzieren kannst, ist ein genauer Bericht hilfreich.

**Im Programm sind noch keine Testfälle freigegeben.** Normale Fehler kannst du schon jetzt melden. Ein öffentlicher Testbericht ersetzt keinen privaten Qualifikationsnachweis.

## Einen Test auswählen

Sobald es Testfälle gibt, beginne bei den [OpenKubes-Issues](https://github.com/openkubes/openkubes/issues) und folge dem Link zum zuständigen Repository. Wähle einen offenen Testfall, den ein Maintainer mit **Ready for volunteers** freigegeben hat. Prüfe Kennung, Revision, genaue Version, Zeitbedarf, Kosten und unterstützte Umgebung. Frag nach, wenn etwas unklar ist. Ein Fehlerbericht allein ist keine Freigabe für einen Test.

Ohne Cluster kannst du eine Anleitung prüfen. Nutze für praktische Tests nur eine eigene isolierte Umgebung, für die du eine Freigabe hast. Verwende keine gemeinsam genutzten oder produktiven Systeme. Brich ab, wenn sich das Ziel ändert, die Berechtigung unklar ist oder Daten offengelegt werden könnten.

## Das Ergebnis melden

1. Lies vor dem Start, was du beobachten sollst und wie du die Umgebung anschließend aufräumst.
2. Folge den freigegebenen Schritten der Reihe nach. Notiere die erste Abweichung, auch wenn spätere Schritte funktionieren.
3. Stelle den vereinbarten Ausgangszustand wieder her und prüfe, ob noch Kosten entstehen.
4. Bei Sicherheitsverdacht nichts veröffentlichen. Andernfalls gilt Folgendes. Poste das bereinigte Ergebnis im verlinkten Issue. Suche nach vorhandenen Meldungen, bevor du ein neues Issue eröffnest.

| Ergebnis | Bedeutung |
|---|---|
| PASS | Alle erwarteten Beobachtungen sind eingetreten. |
| FAIL | Du hast die Prüfung durchgeführt und eine Abweichung festgestellt. |
| BLOCKED | Eine fehlende Voraussetzung oder ein Sicherheitsbedenken hat die Bewertung verhindert. |
| NOT TESTED | Du hast die Prüfung nicht versucht. Gib den Grund an. |

## Vorlage für einen Testfall

Beschreibe pro Testfall ein Verhalten. Behalte die Kennung bei und erhöhe die Revision, wenn sich Anforderungen ändern.

- Kennung und Revision, Komponente und Version, Zuständigkeit und Link zum Issue oder zur Anleitung
- Ziel, unterstützte Umgebung, Voraussetzungen, Zeitbedarf und Kosten
- Erlaubtes Testziel, Grenzen, Abbruchbedingungen und Aufräumschritte
- Nummerierte Schritte mit der jeweils erwarteten Beobachtung
- Tatsächliche Beobachtungen, Ergebnis, Einschränkungen und bereinigte öffentliche Verweise
- Zustand nach dem Aufräumen und offene Punkte

Entferne Namen, Adressen, Tokens, Zugangsdaten, private Konfigurationen und identifizierende Bildschirmfotos. Teile niemals eine kubeconfig oder private Qualifikationsnachweise. Brich bei einem möglichen Sicherheitsproblem ab. Nutze nur einen bestätigten privaten Meldeweg des zuständigen Projekts. Fehlt dieser, frage ohne technische Details nach einem vertraulichen Meldeweg.

## Wie geht es weiter?

Eine zweite Person wiederholt dieselbe Revision unabhängig. Maintainer vergleichen die Ergebnisse und geben unklare Anweisungen an das Dokumentationsteam, Produktfehler an das zuständige Entwicklungsteam weiter. Sie verlinken die Korrektur und den erneuten Test oder begründen, warum sich ein Fehler nicht reproduzieren lässt oder das Issue geschlossen wird. Ein einzelnes PASS gilt nur für diesen Durchlauf.

[Community](index.md) · [Rollen](contributors.md)
