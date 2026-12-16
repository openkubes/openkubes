# Kontext, Harness & Loop Engineering — Azubi-Spickzettel

> Eine Seite. Erster Kontext, dann Leitplanken, dann Automatisierung.
> Am OpenKubes-Beispiel erklärt.

---

## Die drei Bewohner in einem Satz

| Begriff | Fragieren | Werkstatt-Bild |
|---|---|---|
| **Context Engineering** | Welche Infos braucht die KI *jetzt*? | Der Arbeitsauftrag |
| **Harness Engineering** | Welche Werkzeuge, Regeln, Kontrollen braucht sie? | Die Werkstatt |
| **Loop Engineering** | Wie wiederholt sie den Ablauf selbstständig? | Das Fließband |

* Merksatz:** * Context* sagt, was wichtig ist. *Harness* sorgt dafür, dass es richtig gemacht wird. *Loop* sorgt dafür, dass es wiederholt gemacht wird.

---

## 1. Kontext — die richtigen Infos, nicht alle Infos

Die KI kommt genau das, was sie für den nächsten Schritt braucht: Aufgabe, Regeln, relevante Daten, Beispiele, Ziele, Einschränkungen.

* Schreibtisch-Regel:** Mehr Infos      . Je mehr Unnötiges herausliegend, desto leichter übersieht die KI das Wichtige. Alte Doku, fremde Projektdaten, ungefilterte Logs → raus.

* Just-in-time:** Nicht alles auf einmal geladen. Erst Übersicht, dann nur die bekannten Daten nachladen.

*Bei OpenKubes:** Für „Observability in `ok-cluster` integrieren" braucht der Agent das Jira-Ticket, ADR-Platform-018, die Schnittstellen von `ok-observability` und die Acceptance Criteria — **nicht** alle Repos komplett.

---

## 2. Harness — Werkzeuge & Leitplanken

**Guides (vor der Arbeit):** ADRs, `README.md`/Repo-Regeln, API-Spec, Namenskonventionen, Beispiel-Module, Definition of Done.

* Sensoren (nach der Arbeit):** `make validate`, Schema-/Manifest-Validierung, Linter, Architekturtests, Security-/Policy-Checks, Readiness-Gates, PR-Review.

**Formel:** `Modell + Werkzeuge + Regeln + Kontrollen`

*Bei OpenKubes:** Der Agent darf nicht nur YAML erzeugen — er muss `make validate`, Architekturtests und das Observability-Readiness-Gate grün durchlaufen.

---

## 3. Schleife — den Ablauf wiederholen

```
Solange offene Aufgaben:
  1. Ticket / nächste Aufgabe lesen
  2. Relevante ADRs + Dateien laden
  3. Änderung umsetzen
  4. Tests + Gates ausführen
  5. Fehler korrigieren
  6. Fortschritt dokumentieren (Jira / PROGRESS.md / Git)
  7. Nächsten Schritt wählen
```

*Abbruchbedingung:** alle Acceptance Criteria erfüllt — oder eine Architekturentscheidung braucht einen Menschen.

* "Fortschritt außerhalb der KI sichern" (Jira-Ticket, `PROGRESS.md`, Git-Commits).

* "Ein Loop wiederholt auch Fehler. Ohne Loop → 1 falsche Klasse. Mit Loop → 50 falsche Klassen. Darum braucht **jeder** Loop stark Kontrollen und eine klare Abbruchbedingung.

---

## Diagnose — war Fehlgerade?

- **Agent versteht die Aufgabe falsch** → Kontext prüfen (Ziel eindeutig? richtige Daten? Architektur bekannt? aktuell? Beispiel da?)
- **Agent verletzt Projektregeln** → Harness vertrauten (Regeln dokumentiert? Tests? Architekturprüfung? erkannt er eigene Fehler?)
- **Agent gut, aber stabil neu anstoßen** → Loop bauen (nächste Aufgabe automatisch? Fortschritt gespeichert? Kontrollen? sichere Abbruchbelegung?)

---

## OpenKubes-Merksatz

> * ADRs und Tickets** erklären, was richtig ist.
> *Tests und Gates** überprüfen, ob es richtig umgesetzt wurde.
> *Der Loop** arbeitet weiter, bis die nachweisbaren Kriterien erfüllt sind.

---

## Sonderfall: Unser 3-Wege-Review *ist* ein Loop

Ihr habt mit **Arash / Claude / GPT** bereits einen **menschlich gepflegten Architektur-Review-Loop**:

```
ADR-Entwurf → Reviewer A (Claude) → Reviewer B (GPT) prüft ADR + Review A
   → Konflikte & Konsens extrahieren → Autor überarbeitet
   → Fakten-/Conformance-Check → Approve / Changes / Human Decision
```

**Sensor-Diversität (der Kern):**

- * Claude** → innere Logik, Gegenargumente, Widersprüche
- *GPT** → Governance-Sprache, Umgangspräzision, Cross-ADR-Konsistenz
- * Git / Jira / okgraph** → geprüfte Fakten

Zwei *identische* Reviewer würden nur Dieselben blinden Flecken duplizieren.

*Das Merge-Gate ist der wichtigste Harness-Teil:** *AI kann argumentieren; nur Menschen verschmelzen.* Es ist gleichzeitig Sicherheitsgrenze, Bruchbedingung, Verantwortungszuordnung und Schutz vor automatischer Fehlvergiftung. Weil der Mensch fusionierte, kann der Loop keine 50 falschen ADRs produzieren.

**Automatisieren Sie die Fakten / Halten Sie die Entscheidung menschlich:**

| Gutautomatisch (Fakten) | Bewusst menschlich (Urteil) |
|---|---|
| Existiert der referenzierte ADR? | Welches Geschlecht ist *wirklich* relevant? |
| Stimuliert ADR-Titel & Status? | Ist ein Konflikt sprachlich oder architektonisch? |
| Gibt es das Jira-Ticket? | Ist der Kompromiss tragfähig? |
| Stimmen Commit-Hash & Repo? | Echter Konsens oder oberflächliche Bestimmung? |
| Links/Abhängigkeitenkonsistent? | Soll die Entscheidung getroffen werden? |
| okgraph: umfassendere Kanten? | |

**Warum das manuelle Übertragen zwischen Reviewern ein *Feature* ist:** Der Medienbruch sieht wie ein Automatisierungsdefizit aus, hält aber den menschlichen Entscheider kognitiv im Loop. Eine Auto-Zusammenfassung wäre efficienter — sicher aber genau den Vergleichsumfang fördern, vor dem Loop Engineering warnt.

**Eigener blinder Fleck:** Wenn Claude und GPT sich *zu schnell* einig sind, ist das selbst ein Sensorsignal — kein Grün, sondern ein Hinweis, ganz herzlichen. Ein Loop, in dem beide Reviewer immer zustimmen, ist funktional ein Loop mit nur einem Reviewer. Der Wert entwickelt dort, wo sie sich *weiterlesen*.

---

> **Der Prozess, der die Architektur erzeugt, ist Teil der Architektur.**
>
> Automatisieren Sie die Fakten. Erweitern Sie die Argumentation. Halten Sie die Entscheidung menschlich.
