# AI-Glossar für Neulinge – Von Grundlagen bis OpenKubes

> Dieses Glossar ist für Anfänger, und vor allem für Neulinge. Technische Begriffe bleiben auf Englisch (mit einer kurzen Erklärung), denn genau so werden Sie sie bei der Arbeit hören. Jeder Eintrag: **Was es ist** · **Analogie** · **Mini-Beispiel** · **Warum es zählt / Fallstrick**.

## Für wen ist das und wie liest du es?

Dieses Glossar erklärt die Begriffe, die tatsächlich in realen Projekten auftauchen: in Meetings, in Pull-Request Beschreibungen und in den Slack Botschaften, wenn etwas um 2 Uhr morgens bricht. Die Struktur geht bewusst von konkret zu abstrakt, in vier Stufen:

1. **Grundlagen** – mit was das Modell selbst arbeitet
2. **Wissen von außen** – wie das Modell aktuelles und unternehmensspezifisches Wissen bekommt
3. **Taking Action** – wie das Modell etwas macht, anstatt nur zu reden
4. **Qualität und Betrieb** – wie Sie wissen, dass es funktioniert, und wie man es sicher und erschwinglich laufen

Um ** etwas nach oben schauen**, springen Sie direkt zum Begriff. Um ** lernen**, lesen Sie eine Stufe Ende zu Ende – die Begriffe auf einander aufbauen.

---

## Stage 1 – Grundlagen: Womit das Modell selbst arbeitet

### Großes Sprachmodell (LLM)

**Was es ist:** Der Motor. Ein Programm, das auf enorme Mengen von Text trainiert wurde, das gelernt hat, das nächste Wort immer und immer wieder vorherzusagen, bis sich die Vorhersage des nächsten Wortes in etwas verwandelte, das wie eine Argumentation aussieht.

**Analogie:** Ein sehr gut gelesener Bekannter, der fast alles gelesen hat, sich aber nicht an dein spezifisches Gespräch erinnert, bis du es daran erinnerst.

* Mini-Beispiel:** Claude, GPT und Zwillinge sind alle LLMs.

**Warum es zählt / Fallstrick:** Das Modell ist nicht das Produkt. Was man um ihn herum baut (alles in diesem Glossar) ist das Produkt. Allein der LLM ist nur der Motor – ohne Auto fährt er nicht.

### Zeichen

**Was es ist:** Modelle lesen nicht in Worten, sondern in Zeichen – kleine Stückchen Text: manchmal ein ganzes Wort, manchmal ein Teil davon, manchmal ein Satzzeichen.

**Analogie:** Wie Silben beim Lesen laut – außer die Grenzen fallen an verschiedenen Orten, als wir erwarten würden.

*Mini-Beispiel:** "Engineering" könnte ein Token sein. "Unglaublich" spaltet sich in mehrere.

**Warum es zählt / Fallstrick:** Sie zahlen pro Token, und der Speicher des Modells wird in Token gemessen. Wenn etwas teuer oder langsam fühlt, zählen Sie zuerst die Token.

### Kontextfenster

**Was es ist:** Die maximale Menge an Text (gemessen in Token) kann ein Modell während einer einzigen Interaktion lesen, merken und verweisen. Alles außerhalb dieses Fensters existiert einfach nicht für das Modell.

**Analogie:** Ein Schreibtisch. Das Kontextfenster ist die Größe des Desktops. Im nächsten Raum kann es einen ganzen Ablageschrank geben – aber was nicht auf dem Tisch ist, das Modell kann nicht sehen.

**Mini-Beispiel:** Wenn Sie ein Handbuch zur 500-Seite in den Chat laden, aber nur die ersten Seiten in das Fenster passen, kann das Modell nicht auf Seite 480 antworten.

**Warum es zählt / Fallstrick:** Ein größerer Schreibtisch klingt wie die Lösung für alles – aber das ist es nicht.Die Forschung an dem so genannten **Kontextfäule** zeigt, dass Modelle weniger zuverlässig werden, je mehr man sich auf den Schreibtisch stopft, auch wenn nichts daran falsch ist.

### Beantragung

**Was es ist:** Der Text, den Sie dem Modell geben. Oft gibt es eine **Systemaufforderung** (die Grundregeln, die immer gelten) und eine **Benutzeraufforderung** (die konkrete Anforderung).

**Analogie:** Eine Arbeitsanweisung an einen neuen Kollegen. Je klarer es ist, desto besser das Ergebnis.

**Mini-Beispiel:** "Zusammenfassen dieses Textes in drei Punkten" ist eine bessere Aufforderung als "mit dem Text etwas tun".

**Warum es zählt / Fallstrick:** Die meisten Qualität kommt von besseren Aufforderungen, nicht von einem teureren Modell.

### Schlussfolgerung

**Was es ist:** Inferenz ist der Moment, in dem ein voll ausgebildetes Modell tatsächlich verwendet wird – Sie senden eine Aufforderung, das Modell berechnet die Antwort. Unterscheidung vom Training (das einmalige, teure Lernen im Vorfeld).

**Analogie:** Die Ausbildung ist ein Studienjahr; Schlussfolgerung ist die einzige Frage, die man dem Experten danach stellt.

*Mini-Beispiel:** Jede Chat-Nachricht und jeder API-Aufruf zu einem Modell ist eine Folgerung.

**Warum es wichtig ist / Fallstrick:** In der Produktion zahlen Sie fast immer für Rückschlüsse, nicht Training. Latenz und Kosten pro Antwort entstehen hier – weshalb sich Hebel wie Prompt-Caching (Stage 4) auszahlen.

### Begründung

**Was es ist:** Reasoning bedeutet, dass ein Modell eine Aufgabe in Zwischenschritte bricht, anstatt sofort zu antworten ("Chain-of-Thought"). Einige Modelle sind dafür speziell ausgebildet – sogenannte "Reasoning Models" – und "denken" länger vor der Antwort.

**Analogie:** Nicht ein mathematisches Problem in Ihrem Kopf zu tun, sondern Schritt für Schritt auf Papier zu bearbeiten – die Zwischenschritte machen das Ergebnis zuverlässiger.

**Mini-Beispiel:** Bei einer schwierigen Logik- oder Codierungsaufgabe liefert ein Argumentationsmodell oft bessere Ergebnisse, weil es durch die Zwischenschritte funktioniert.

**Warum es zählt / Fallstrick:** Vernunft kostet mehr Token und Zeit (es denkt länger). Für einfache Aufgaben ist es Overkill – mehr Denken ist nicht immer besser, nur teurer.

### Temperatur

**Was es ist:** Eine Einstellung, die kontrolliert, wie zufällig die Ausgabe ist. Niedrig (nahe 0) = fokussiert, vorhersehbar, ähnlich Antwort jedes Mal. Hoch = vielfältiger und kreativer, aber auch weniger vorhersehbar.

**Analogie:** Ein Zifferblatt für Zufall. Niedrig = das gleiche Lied jedes Mal, hoch = Überraschungen.

**Mini-Beispiel:** Für die Codegenerierung oder Datenextraktion verwenden Sie niedrige Temperatur; für Brainstorming oder Anzeigenkopie, eine höhere.

**Warum es zählt / Fallstrick:** Hohe Temperatur erhöht das Risiko von Halluzinationen und macht Ergebnisse schwer zu reproduzieren. Halten Sie es niedrig für zuverlässige Pipelines.

### Parameter / Modellgröße

**Was es ist:** Parameter sind die "Tuning-Knopfe", die ein Modell während des Trainings lernt. Ihre Anzahl (z.B. 7B = 7 Milliarden, 70B = 70 Milliarden) ist ein grobes Maß für Größe und Kapazität eines Modells.

**Analogie:** Grob wie die Anzahl der Neuronen im Gehirn – mehr neigt dazu, fähiger zu sein, aber auch "teuer zu halten".

*Mini-Beispiel:** Ein 7B Modell läuft auf einer einzigen GPU; ein 70B Modell benötigt mehrere oder sehr große GPUs.

**Warum es zählt / Fallstrick:** Größer ist nicht automatisch besser für Ihre Aufgabe – ein kleineres, spezialisiertes Modell ist oft schneller, billiger und gut genug. Modellgröße bestimmt auch, was Sie selbst hosten können (relevant z.B. für GPU-Knoten).

### Wissensausschnitt

**Was es ist:** Der Zeitpunkt, bis zu dem die Trainingsdaten eines Modells reichen. Alles, was danach passierte, weiß das Modell nicht allein.

*Analogie:** Ein Lehrbuch mit einem Druckdatum – was nach dem Drucken passiert, ist nicht darin.

**Mini-Beispiel:** Fragen Sie ein Modell über eine Veranstaltung von letzter Woche und es kann nur erraten – es sei denn, Sie geben ihm die Informationen über RAG oder Web-Suche.

**Warum es zählt / Fallstrick:** Der Cutoff ist der Hauptgrund, warum RAG und Tool-Nutzung (Websuche) existieren.

### Multimodal

**Was es ist:** Ein multimodales Modell kann nicht nur Text verarbeiten oder erzeugen, sondern auch Bilder, Audio und manchmal Video – mehrere "Modalitäten" in einem Modell.

*Analogie:** Statt eines Mitarbeiters, der nur lesen kann, einer, der auch sehen und hören kann.

**Mini-Beispiel:** Sie laden einen Screenshot hoch und fragen "Was ist hier falsch konfiguriert?" – das Modell liest das Bild.

**Warum es zählt / Fallstrick:** Bilder und Audio kosten oft viel mehr Token als Text. Und nicht jedes Modell verarbeitet jede Modalität – überprüfen Sie, was es zuerst unterstützt.

### Halluzination

**Was es ist:** Wenn das Modell etwas erfindet und immer noch präsentiert es fließend, selbstbewusst und schön formatiert. Es liegt nicht absichtlich – es berechnet nur das wahrscheinlichste nächste Wort, und manchmal ist das einfach falsch.

*Analogie:** Ein Test-Taker, der keine Antwort kennt, aber trotzdem etwas Überzeugendes schreibt, anstatt "Ich weiß es nicht" zu sagen.

*Mini-Beispiel:** Das Modell zitiert ein plausibel klingendes Gesetz oder eine Quelle, die nicht existiert.

**Warum es wichtig ist / Fallstrick:** Nehmen Sie nie die kritische Ausgabe ungecheckt – vor allem Zahlen, Anführungszeichen, Quellen und Code. Gegenmaßnahmen umfassen RAG (Stage 2) und Ausscheidungen (Stage 4).

---

## Stufe 2 – Wissen von außen: Wie das Modell sein eigenes Wissen bekommt

### Einbetten

**Was es ist:** Eine Einbettung verwandelt ein Stück Text in eine Liste von Zahlen, die ihre Bedeutung erfasst – nicht ihre genaue Formulierung. Texte mit ähnlicher Bedeutung enden mit ähnlichen Zahlen.

**Analogie:** Wie Koordinaten auf einer Bedeutungskarte. Was im Inhalt nahe ist, bekommt enge Koordinaten.

*Mini-Beispiel:** "Der Hund lief schnell" und "die Hunde sprinteten dicht zusammen, obwohl sie fast keine Worte teilen.

**Warum es zählt / Fallstrick:** Dies macht Suche intelligenter als Schlüsselwort-Matching – Sie vergleichen Bedeutung, nicht Rechtschreibung.

### Vektordatenbank

**Was es ist:** Der Ort, um alle einbettenden Zahlenlisten zu speichern und durch sie schnell zu suchen.

**Analogie:** Eine normale Datenbank ist ein Telefonbuch (genaue Übereinstimmungen).Eine Vektordatenbank ist ein "Find me something similar" Regal.

*Mini-Beispiel:** Pinecone, Qdrant und pgvector sind gebräuchliche Namen von Stellenausschreibungen.

**Warum es zählt / Fallstrick:** Welche Sie wählen, zählt weniger als Anfänger annehmen. Die Einbettungen und die Suchlogik richtig zu bekommen, ist wichtiger als das Produkt.

### Zucken

**Was es ist:** Bevor Dokumente zu Einbettungen werden, werden sie in kleinere Stücke (z.B. Absätze) aufgeteilt. Jeder Brocken wird einzeln eingebettet.

**Analogie:** Ein Buch Kapitel für Kapitel einreichen, so dass Sie später wieder genau das richtige Kapitel, nicht das ganze Buch.

*Mini-Beispiel:** Eine 40-Seite PDF ist in 120 Abschnitte aufgeteilt; für eine Frage kommen nur die 3 relevanten zurück.

**Warum es zählt / Fallstrick:** Zu große Brocken bringen Lärm; zu kleine Zerrissenheit des Kontextes. Schlechtes Brocken ist eine der häufigsten Ursachen für schlechte RAG-Ergebnisse.

### RAG (Retrieval-Augmented Generation)

**Was es ist:** Bevor Sie antworten, erhalten Sie relevante Dokumente und geben sie als Teil des Kontextes weiter. Das Modell antwortet dann auf der Grundlage dieser Dokumente.

**Analogie:** Eine offene Prüfung statt einer geschlossenen Prüfung. Mit RAG übergeben Sie das Modell genau die richtigen Seiten, bevor es antwortet.

**Mini-Beispiel:** Ein Unterstützungsbot, der die richtige manuelle Seite aus der Vektordatenbank zieht, bevor er beantwortet und zitiert.

**Warum es wichtig ist / Fallstrick:** RAG ist ein Retrieval-Problem, bevor es ein Generierungsproblem ist. Wenn das falsche Dokument abgerufen wird, schreibt sogar das beste Modell eine selbstbewusste, gut formatierte, **falsch** Antwort. Fix retrieval zuerst, geben Sie nicht dem Modell die Schuld.

### Feinabstimmung

**Was es ist:** Weiterbildung eines bestehenden Modells an Ihren eigenen Beispielen, so dass es besser mit einem Stil, Format oder Aufgabe. Dies ändert das Modell selbst – im Gegensatz zu RAG.

**Analogie:** RAG bringt Ihre Notizen in die Prüfung. Feinabstimmung ist "einen Fachkurs vorher".

**Mini-Beispiel:** Feinabstimmung eines Modells auf Tausende von Beispielkarten, so dass es in Ihrem Haus Stil schreibt.

**Warum es wichtig ist / Fallstrick:** Feinabstimmung bringt neuen Stil, aber **no** aktuelles Sachwissen – dafür ist RAG. Faustregel: Vortrieb zuerst, dann RAG, Feinabstimmung zuletzt.

---

## Stage 3 – Action: Wenn das Modell etwas tut, anstatt nur zu reden

### Tool-Nutzung / Funktionsaufruf

**Was es ist:** Lässt das Modell mehr tun, als Text zu erzeugen. Sie beschreiben eine Funktion, die aufgerufen werden darf, und das Modell kann sich entscheiden, es aufzurufen und das Ergebnis zu verwenden.

**Analogie:** Sie geben dem Modell Hände. Es könnte bereits sprechen; jetzt kann es auch erreichen und handeln.

**Mini-Beispiel:** Statt "Ich kann den Bestellstatus nicht sehen", ruft das Modell `order_status(id)` auf und antwortet mit dem realen Ergebnis.

**Warum es wichtig ist / Fallstrick:** Das Modell **proposes**, Ihr Code **disposes**. Das ist genau die Linie zwischen einem Chatbot (spricht über Ihre Bestellung) und einem Agenten (geht und überprüft ihn).

### Agent & Agentic Loop

**Was es ist:** Ein Agent ist ein LLM mit Tool-Nutzung, die eine Aufgabe auf eigene Faust verfolgt. Die agentische Schleife ist der Zyklus, den er von sich aus läuft: Kontext sammeln, handeln, überprüfen, wiederholen – ohne dass ein Mensch bei jedem Schritt eine neue Anweisung schreibt.

*Analogie:** Ein Praktikant, der ein Ziel gegeben hat, der es Schritt für Schritt durcharbeitet, überprüft den Weg und fährt weiter, bis es richtig ist.

**Mini-Beispiel:** Ein Codieragent liest eine Datei, ändert sie, führt die Tests aus, sieht einen Fehler, behebt sie – mehrere Runden ohne Fragen dazwischen.

**Warum es zählt / Fallstrick:** Was eine gute Schleife von einer auslaufenden trennt, ist die **stopping Bedingung**. Eine Schleife, die nicht erkennen kann, wann sie fertig ist – oder wenn sie versagt – brennt durch Ihr Budget. Immer Grenzen setzen: max Schritte, max Kosten, ein klares Erfolgskriterium.

### MCP (Model Context Protocol)

**Was es ist:** Ein Standard für KI-Modelle zur Verbindung mit externen Werkzeugen und Datenquellen – ohne dass jedes Unternehmen benutzerdefinierten Klebstoffcode für jedes Tool schreibt. 2024.

**Analogie:** Wie ein USB-Anschluss. Sie bauen **einen** Anschluss für Ihr Tool, und jedes Modell, das MCP spricht, kann es verwenden.

**Mini-Beispiel:** Vor MCP benötigten Sie drei herstellerspezifische Integrationen für Kalender, Datenbank und Ticketing. Mit MCP: ein Anschluss pro Werkzeug.

*Warum es wichtig ist / Fallstrick:** MCP ist schnell einem Standard nahe gekommen, weshalb er sich in der Nähe von fast jeder KI-Engineering-Jobliste zeigt. Relevant für uns: z.B. der Rovo MCP für Jira/Confluence – mehr im OpenKubes-Teil.

---

## Stufe 4 – Qualität & Betrieb: Wie Sie wissen, dass es funktioniert

### Evale

**Was es ist:** Automatisierte Tests, die bewerten, ob die Ausgabe Ihres AI-Systems gut ist – die Art und Weise Unit prüft, ob Ihr Code funktioniert.

**Analogie:** Ein Testkatalog in einer Fahrprüfung: nicht "gilt sicher", sondern eine messbare Checkliste.

**Mini-Beispiel:** 200 Beispielfragen mit erwarteten Antworten; nach jeder Änderung läuft das Set durch und Sie sehen, ob die Passrate steigt oder sinkt.

**Warum es wichtig ist / Fallstrick:** Evale machen aus "Fühlen besser" eine Zahl. Teams, die Ausscheidungen überspringen, sind nicht schneller – sie fliegen blind.

### Geländer

**Was es ist:** Die Überprüfungen, die ein Modell davon abhalten, etwas zu tun, das es nicht sollte, bevor der Ausgang einen Benutzer erreicht. Drei Arten: Filtern, was hineingeht, filtern, was herauskommt, und beschränken, welche Werkzeuge es aufrufen kann.

*Analogie:** Der Unterschied zwischen einem Auto mit Bremsen und einem Motor, der an einem Rahmen festgeschraubt ist.

**Mini-Beispiel:** Ein Support-Agent kann Aufträge nachschlagen, aber keine Rückerstattung ausgeben – das Tool ist einfach nicht verfügbar.

**Warum es zählt / Fallstrick:** Geländer sind kein optionales Polieren. Sie sind der Unterschied zwischen einer Demo und etwas, das man vor echte Benutzer stellen kann.

### Sofort-Caching

**Was es ist:** Speichert den Teil Ihrer Eingabeaufforderung, der sich nicht ändert (z.B. eine lange Systemaufforderung oder ein großes Dokument), so dass das Modell es nicht bei jedem Aufruf neu verarbeiten muss.

**Analogie:** Scannen Sie ein Dokument einmal und archivieren Sie es, anstatt es für jede Frage wieder laut zu lesen.

**Mini-Beispiel:** Ihr Agent sendet die gleichen 5,000 Token von Anweisungen mit jeder Anfrage, nur die letzte 50 Änderung. Mit Caching zahlen Sie den vollen Preis einmal und einen Bruchteil auf jede Wiederholung.

**Warum es zählt / Fallstrick:** Für jeden, der einen Agenten in der Produktion betreibt, ist es einer der einfachsten Hebel gegen eine Rechnung, die Ihnen eine Slack-Nachricht von der Finanzwelt bringt.

### Latenz und Durchsatz

**Was es ist:** Latenz ist die Zeit bis zur Antwort (wie lange wartet ein einzelner Benutzer?). Durchsatz ist, wie viele Anfragen das System pro Zeiteinheit verarbeitet (wie viele Benutzer auf einmal?).

**Analogie:** Latenz = wie schnell ein einzelnes Gericht serviert wird. Durchsatz = wie viele Gäste die Küche pro Stunde serviert.

*Mini-Beispiel:** Ein Chat benötigt eine geringe Latenz (fühlt sofort); ein Overnight Batch-Job braucht einen hohen Durchsatz und Latenz spielt keine Rolle.

**Warum es wichtig ist / Fallstrick:** Die beiden können gegeneinander gehandelt werden (Batching erhöht den Durchsatz, aber oft Latenz). Klären Sie, was zuerst zählt – und unterscheiden "Zeit zum ersten Token" von der Gesamtzeit.

### Kontextplanung

**Was es ist:** Das Handwerk, genau das Richtige in das Kontextfenster des Modells zu bringen – nicht zu viel, nicht zu wenig, in der richtigen Reihenfolge. Die Evolution des "prompten Engineering" als System wird komplexer.

**Analogie:** Stellen Sie den Schreibtisch für eine Aufgabe: nur die Papiere im Moment benötigt, gut sortiert – und der Rest weg.

**Mini-Beispiel:** Anstatt den gesamten Chatverlauf zu senden, fasst man ältere Teile zusammen und fügt nur die drei relevanten Dokumente bei.

**Warum es zählt / Fallstrick:** Weil Kontext rot real ist, ist mehr Kontext nicht besser – der richtige Kontext ist besser.

---

## Schlüssel zum Mitnehmen – was alles verbindet

- **Das Modell ist nicht das Produkt.** RAG, Werkzeugeinsatz, Ausscheidungen und Geländer machen aus einem Modell etwas Verlässliches.
- **Ein größeres Kontextfenster ist nicht automatisch besser** (Kontext rot).
- **Wenn die Antwort falsch ist, überprüfen Sie das Retrieval, bevor Sie dem Modell die Schuld geben.**
- **Evale und Geländer sind nicht poliert** – sie trennen eine Demo von der Produktion.
- **Für Agenten ist der Haltezustand entscheidend.**

### Eine Sache, die heute zu tun ist

Wählen Sie den **one** Begriff, zu dem Sie nicken, ohne wirklich zu verstehen – und bauen Sie die kleinste mögliche Version davon: ein fünfzeiliges RAG-Skript, einen einzigen Tool-Aufruf, ein Auswert, der eine Sache überprüft. 20 Minuten des Bauens lehrt mehr als eine Stunde des Lesens.

---

## Teil 2: OpenKubes-spezifisch – *in seinem eigenen Dokument*

> Dieser Teil ist als separates **OpenKubes Glossar** (Cluster, Tooling, ADR-Prozess, MCP/Rovo, etc.) geplant. Er ist noch nicht auf dieser Seite enthalten.

Geplante Kategorien im OpenKubes Glossar:

| Kategorie | Begriffsbestimmungen |
| --- | --- |
| Cluster & Infrastruktur | Ok-infra, ok-gpu, ok-mgmt, ok1-talos, Hetzner blanke Metall, Talos |
| Networking & Storage | Cilium, Traefik, Langhorn |
| KI-Komponenten bei OK | Ollama, GPU-Knoten, Pilotcluster |
| Werkzeug & Prozess | ADR-erste, 3-Wege-Rezension, okgraph.py, gh CLI |
| Integrationen (MCP) | Rovo MCP (Jira/Konfluenz) |

---

## Quellen & weitere Literatur

- Divy Yadav (2026): *12 AI-Bedingungen, die Sie kennen müssen, bevor Sie sich als KI-Ingenieur bezeichnen* – [Medium](https://medium.com/ai-engineering-simplified/12-ai-terms-you-need-to-know-before-calling-yourself-an-ai-engineer-e8750c4f69d1) (Originalartikel, erweitert und hier für Anfänger angepasst)
- Anthropologisch (2025): *Effektives Kontext-Engineering für AI-Agenten* – [anthropic.com/engineering](https://www.anthropic.com/engineering/effective-context-engineering-for-ai-agents)
- anthropisch (2024): *Kontextuelles Retrieval* – [anthropic.com/engineering](https://www.anthropic.com/engineering/contextual-retrieval)
- Chroma (2025): *Kontext Rot: Wie steigende Input-Token Auswirkungen LLM Leistung* – [research.trychroma.com](https://research.trychroma.com/context-rot)
