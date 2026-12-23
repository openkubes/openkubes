# Kontext, Harness & Loop Engineering — Cheat Sheet

> Eine Seite. Kontext zuerst, dann Leitplanken, dann Automatisierung.
> Erklärt mit dem Beispiel OpenKubes.

---

## Die drei Begriffe in einem Satz

| Laufzeit | Frage | Analog zur Werkstatt |
|---|---|---|
| **Context Engineering** | Welche Informationen benötigt die KI jetzt * right*? | Der Arbeitsauftrag |
| **Harness Engineering** | Welche Instrumente, Regeln, Kontrollen braucht es? | Der Workshop |
| **Loop Engineering** | Wie wiederholt sie den Workflow alleine? | Die Montagelinie |

**Mnemonic:** *Kontext* sagt, was zählt. *Harness* sorgt dafür, dass es richtig gemacht wird. *Loop* stellt sicher, dass es wiederholt geschieht.

---

## 1. Kontext — die richtige Info, nicht alle Infos

Die KI bekommt genau das, was sie für den nächsten Schritt benötigt: Aufgabe, Regeln, relevante Dateien, Beispiele, Ziele, Einschränkungen.

**Desk-Regel:** Mehr Infos besser. Je mehr Unordnung herumliegt, desto einfacher verpasst die KI, was zählt. Alte Dokumente, nicht verwandte Projektdateien, ungefilterte Protokolle → aus.

**Just-in-time:** Laden Sie nicht alles auf einmal. Übersicht zuerst, dann ziehen Sie nur die betroffenen Dateien.

*In OpenKubes:** Um die Beobachtbarkeit in `ok-cluster` zu integrieren, benötigt der Agent das Jira-Ticket, ADR-Platform-018, die Schnittstellen von `ok-observability` und die Akzeptanzkriterien - **nicht** jede Repo in vollem Umfang.

---

## 2. Harness — Werkzeuge und Leitplanken

*Hinweise (vor der Arbeit):** ADRs, `README.md`/Repo-Regeln, API spec, Namenskonventionen, Beispielmodule, Definition von Done.

*Sensoren (nach der Arbeit):** `make validate`, Schema/Manifest-Validierung, Linters, Architekturtests, Sicherheits-/Policy-Checks, Ready Gates, PR-Review.

* Formula:** `Model + Tools + Rules + Controls`

**In OpenKubes:** Der Agent darf YAML nicht einfach emittieren – er muss `make validate`, Architekturtests und die Beobachtungsbereitschaft gate grün bestehen.

---

## 3. Loop — Wiederholen Sie den Workflow

```
While open tasks remain:
  1. Read ticket / next task
  2. Load relevant ADRs + files
  3. Apply the change
  4. Run tests + gates
  5. Fix errors
  6. Record progress (Jira / PROGRESS.md / Git)
  7. Pick the next step
```

**Stop Bedingung:** alle Annahmekriterien erfüllt — oder eine Architekturentscheidung erfordert einen Menschen.

* Memory:** Persistischer Fortschritt außerhalb der KI (Jira Ticket, `PROGRESS.md`, Git Commits), so dass der Agent nach einem Neustart wieder aufnehmen kann.

**- > Danger:** Eine Schleife wiederholt auch Fehler. Ohne Schleife → 1 falsche Klasse. Mit einer Schleife → 50 falsche Klassen. Deshalb braucht **jede** Schleife starke Kontrollen und eine klare Stoppbedingung.

---

## Diagnose — was fehlt gerade?

- **Agent missversteht die Aufgabe** → Kontext überprüfen (Ziel klar? richtige Dateien? Architektur bekannt? up to date? Beispiel zur Verfügung gestellt?)
- **Agent verstößt gegen Projektregeln** → Verbesserung des Kabelbaums (Regeln dokumentiert? tests? Architekturprüfungen?Kann es eigene Fehler erkennen?)
- **Agent funktioniert gut, benötigt aber konstante Reprompting** → eine Schleife erstellen (nächste Aufgabe automatisch? Fortschritt gespeichert? Kontrollen? sichere Stop-Zustand?)

---

## OpenKubes mnemonic

> ** ADRs und Tickets** erklären, was richtig ist.
> **Tests und Gates** bestätigen, dass es richtig umgesetzt wurde.
> **Die Schleife** arbeitet weiter, bis die nachweisbaren Kriterien erfüllt sind.

---

## Sonderfall: unsere 3-Wege-Rezension *ist* eine Schleife

Mit **Arash / Claude / GPT** führen Sie bereits eine **human-governed Architektur Review Schleife**:

```
ADR draft → Reviewer A (Claude) → Reviewer B (GPT) checks ADR + Review A
   → extract conflicts & consensus → author revises
   → fact / conformance check → Approve / Changes / Human Decision
```

**Sensor Vielfalt (der Kern):**

- **Claude** → innere Logik, Gegenargumente, Widersprüche
- **GPT** → Governance-Sprache, Begriffspräzision, ADR-übergreifende Konsistenz
- *Git / Jira / okgraph** → überprüfbare Fakten

Zwei *identische* Rezensenten würden nur die gleichen blinden Flecken duplizieren.

**Das Merge Gate ist der wichtigste Teil des Harnesss:** *AI kann argumentieren; nur Menschen verschmelzen.* Es ist gleichzeitig die Sicherheitsgrenze, der Stop Condition, die Zuweisung von Verantwortung und der Schutz vor automatischer Fehlervermehrung. Da ein Mensch verschmelzt, kann die Schleife nicht 50 falsche ADRs erzeugen.

**Automatisieren Sie die Fakten / Halten Sie die Entscheidung menschlich:**

| Gut automatisierbar (Fakten) | Bewusst menschlich (Urteil) |
|---|---|
| Existiert der referenzierte ADR? | Welches Gegenargument *Wahrheit* zählt? |
| Ist der ADR-Titel & Status korrekt? | Ist ein Konflikt sprachlich oder architektonisch? |
| Gibt es das Jira-Ticket? | Ist der Kompromiss gut? |
| Haben Sie Hasch & Repo-Match? | Realer Konsens oder Vereinbarung auf Oberflächenebene? |
| Sind Verbindungen/Abhängigkeiten konsistent? | Sollte die Entscheidung überhaupt getroffen werden? |
| okgraph: widersprüchliche Kanten? | |

*Warum die manuelle Übergabe zwischen Gutachtern ein *Feature* ist:** Der Medienbruch sieht aus wie eine Automatisierungslücke, hält aber den menschlichen Entscheidungsträger kognitiver in der Schleife. Eine Auto-Zusammenfassung wäre effizienter – aber würde genau den Verlust des Verständnisses fördern, vor dem Loop Engineering warnt.

**Own blind spot:** Wenn Claude und GPT *zu schnell* zustimmen, ist das selbst ein Sensorsignal – kein grünes Licht, sondern ein Stichwort, um näher zu schauen. Eine Schleife, in der sich beide Gutachter immer einig sind, ist funktional eine Schleife mit einem einzigen Gutachter. Der Wert taucht dort auf, wo sie *abstimmen*.

---

> **Der Prozess, der die Architektur erzeugt, ist Teil der Architektur.**
>
> Automatisieren Sie die Fakten. Erweitern Sie die Argumentation. Halten Sie die Entscheidung menschlich.
