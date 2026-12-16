# Die OpenKubes Plattform Engineering Methode

> Dieses Dokument ist eine lebendige Projektion der architektonischen Prinzipien
> von den OpenKubes Platform ADRs. Es definiert nicht
> Architektur; es fasst die Engineering-Methode, die aus ihr entstanden ist.
>
> Jedes Prinzip in diesem Dokument zitiert die engagierten ADRs, aus denen es hervorgegangen ist.
> Ein Prinzip ohne einen engagierten ADR gehört nicht hierher.

*Stand der Projektion: ADR-Platform-001 bis ADR-Platform-017 (Commit `8e61412`).*

---

## Warum dieses Dokument existiert

OpenKubes wird mit einem vertrags ersten Plattform-Engineering-Ansatz entwickelt.
In diesem Dokument wird erläutert, wie architektonische Entscheidungen entdeckt, bewertet,
Es ist absichtlich unabhängig von jeder einzelnen Technologie: die
Dieselbe Methode kann auf Roboterflotten, IoT-Plattformen oder KI-Laufzeiten angewendet werden.

[Der unsterbliche Geist](https://blog.kubernauts.io/the-immortal-mind-d960cc83c065)
erklärt **warum** OpenKubes existiert. Dieses Dokument erklärt **wie** wir es bauen.
Das ADR-Rekord **was** entschieden wurde.

---

## Das Schichtmodell

Jedes architektonische Element von OpenKubes lebt auf genau einer dieser Schichten:

```
                Changes frequently
                       ▲
                       │
        Provider Values          (IPs, schematics, storage classes, regions)
        Implementation Profiles  (Talos, Longhorn, ArgoCD, …)
        Constraint Envelopes     (datacenter, constrained-edge)
        Contracts                (guarantees a capability must honor)
        Capabilities             (OS, Storage, GitOps, AI Runtime, …)
        Platform Principles      (this document)
                       │
                       ▼
                 Changes rarely
```

Die Disziplin, die daraus folgt:

**Architecture-Änderungen sollten in diesem Stack so gering wie möglich sein.**
Ein neuer Anbieter sollte die Werte des Anbieters ändern, nicht einen Vertrag.
Ziel des Einsatzes sollte ein Profil hinzufügen oder unter einen bestehenden Umschlag fallen;
nicht erfinden Sie eine Fähigkeit. Wenn eine Änderung nach oben gezwungen wird — ein Profil ändern
die eine Vertragsänderung erfordert — das ist ein Signal, das einen ADR wert ist, kein
schnell bearbeiten.

Dies ergibt auch eine einfache Architektur-Metrik: je weiter der Stack
Ihre Veränderungen routinemäßig landen, je gesünder die Architektur.

Das Vokabular oben ist bewusst geschlossen. Ein Vorschlag, der nicht
In diesen sechs Begriffen ausgedrückt, ist es ein Signal, den Vorschlag erneut zu überprüfen, nicht
das Vokabular erweitern.

---

## Grundsätze

Jedes Prinzip nennt die begangenen ADRs, aus denen es hervorgegangen ist.
*destilliert* sind später Verdichtungen von Entscheidungen, nicht wörtliche Zitate.

### 1. Verträge, nicht Komponenten

*ADR-Platform-001.*

OpenKubes besitzt die Garantien, die eine Fähigkeit bieten muss – nicht die Software
Talos ist nicht die OS-Fähigkeit; es ist eine Implementierung
Das erfüllt den OS-Vertrag. Longhorn ist nicht Lagerung; es erfüllt die
`ok-storage-*`-Vertragsklassen (ADR-009: "Implementierungen von Speichersystemen sind
Austauschbar. Speicherfähigkeiten sind nicht."). Komponenten sind austauschbar.
Verträge überleben sie.

### 2. Eine gute Abstraktion erklärt bestehende Architektur

*ADR-Platform-001, ADR-Platform-003.*

Eine Abstraktion verdient ihren Platz, indem sie bereits bestehende Entscheidungen erklärt —
nicht durch die Beschreibung zukünftiger Pläne. ADR-003 sagt es direkt: "Gut
Abstraktionen erklären die Vergangenheit." Der Anspruch von ADR-001 wurde präzise validiert.
weil es erklären konnte, warum `capi-platform-v4.2` so aussah wie es war,
Der Präsident. — Nach der Tagesordnung folgt der Bericht (Dok.
Um Systeme zu betreiben, die es beschreibt, ist es Spekulation.

### 3. Verstehe, bevor du dich änderst

*ADR-Platform-003, ADR-Platform-004; in ADR-Platform-005 bestätigt.
("Erst genau verstehen, dann ändern.")*

Architekturarchäologie geht dem architektonischen Wandel voraus.
Problem hat diese Lösung, und existiert es noch" — nicht "ist dieser Code alt"
(ADR-003) Vermächtnisartefakte werden gelesen und kartiert, bevor sie umbenannt werden,
Refactored oder entfernt. Eine Änderung eines Systems, das Sie nicht erklären können, ist ein Glücksspiel,
Keine technische Entscheidung.

### 4. Redundanz lebt auf genau einer Ebene

* ADR-Platform-009 (Beschluss 3).

Jede Fehlerdomäne gehört genau einer Ebene.
im Besitz des Host-Clusters (Longhorn replica=2), nicht in der
Workload Cluster — Verschachtelter verteilter Speicher würde das Schreiben multiplizieren
Verstärkungs- und Ausfallmodi ohne Gewinn. Doppelte Redundanz ist nicht
zusätzliche Sicherheit; es ist undefiniertes Verhalten während der Wiederherstellung. (RAID1 × replica=2
ist keine Verletzung: Disk-Ausfall und Node-Ausfall sind verschiedene Domains auf
verschiedene Schichten — ADR-009.)

### 5. Ein Cluster, ein Name, eine Credentialquelle.

*ADR-Platform-013.*

Jeder registrierte Cluster hat genau einen kanonischen Namen und genau einen
Quelle der Anmeldeinformationen. Jeder Staat, der diese invariant verletzt — verwaist
Geheimnisse, Duplikate ProviderConfigs — ist ein Defekt, keine Variante.

### 6. Ein zweiter Verbraucher zwingt den Vertrag

*ADR-Platform-013; verstärkt durch ADR-Platform-016.*

Während eine Fähigkeit hat einen Verbraucher, seine Schnittstelle ist ununterscheidbar von
Der zweite Verbraucher — eine externe Cluster-Registrierung
gegen die Plattform (ADR-013), garantiert ein voreingestelltes Kantenprofil OS
(ADR-016) — zwingt die Trennung: was ist Vertrag, was war beiläufig.
Wir schreiben keine Verträge im Vorgriff auf die Verbraucher; wir formalisieren sie
wenn der zweite Verbraucher ankommt.

### 7. Entdecke, erfinde nicht

*Destilliert von ADR-Platform-001; zuerst explizit während der
Formalisierung von ADR-Platform-016.*

Struktur — Verträge, Verzeichnisse, Konventionen, dieses Dokument
entwickelt vorne. Es wird extrahiert, wenn wiederholte Praxis ein Muster beweist.
ADR-016 zeichnete einen OS-Vertrag auf, den ADR-001 behauptet hatte und einen echten Betrieb.
Es hat keinen neuen Vorschlag gemacht. Mehrere ADRs geben sogar die
Formalisierung bevor es passiert: ADR-009's Outlook nennt das Kommende
Kapazität→Contract→Profilverallgemeinerung; ADR-014 Flags Beschränkung
Hüllkurven als „erwachsenes Konzept". In jedem Fall der ADR, der verallgemeinert
kommt erst an, nachdem das Muster auf eigene Faust erschienen ist.
selbst: Dieses Dokument existiert nur, weil seine Grundsätze viele Male verwendet wurden
bevor sie niedergeschrieben wurden.

### 8. Ein zweiter Zwangsumschlag zwingt die Garantien

*ADR-Platform-017; Präzedenzfälle in ADR-Platform-009, -012, -016.*

Der Vertrag einer Fähigkeit kann gültig bleiben, während seine Garantien nicht überleben ein
Änderung der Einsatzumgebung. Speichergarantien, die in der
datacenter (replicated, RWX) halten nicht an einem Ein-Knoten-Kanten-Gerät
(ADR-009's Fähigkeit Matrix trennt bereits `ok-storage-local` von der
replizierte Klassen); Bildverfügbarkeit unterscheidet sich zwischen verbundenen Pulls und
air-gapped mirroring (ADR-012); der OS-Vertrag wurde geschrieben Umschlag-aware
ADR-017 formalisiert das Muster von Anfang an (ADR-016).
Umschläge qualifizieren Garantien, nicht Fähigkeiten.** Garantien werden gemacht
explizit, wenn ein zweiter realer Umschlag zeigt, dass die impliziten nicht
hold — das Pendant auf Garantieebene des Prinzips 6.

---

## Wie Entscheidungen fließen

Die Kette von Unternehmen muss zum laufenden System:

```
Requirement            what the platform must achieve
    ↓
Capability             which stable ability answers it (OS, Storage, …)
    ↓
Contract (ADR)         which guarantees that capability must honor
    ↓                  (qualified per constraint envelope — Principle 8)
Implementation Profile which component satisfies the contract
    ↓
Provider Values        the concrete parameters of one installation
    ↓
Jira / Commits         the work that realizes it
```

Dies ist das wiederkehrende Schema ADR-009 mit dem ersten Namen
("Kapazität → Vertrag → Implementierungsprofil → Anbieter-spezifisch
Werte") und ADR-017 generalisiert über Hüllkurven. Auswahl läuft immer
Top-down: nicht *"Talos?"* sondern *welcher Vertrag → welcher garantiert → welche
Umschlag → Welche Umsetzung erfüllt sie hier?*

---

## Checkliste überprüfen

Vor dem Öffnen eines neuen ADR:

1. Welche Anforderung ist diese Antwort?
2. Zu welcher Fähigkeit gehört sie? Existiert diese Fähigkeit?
3. Gibt es bereits einen Vertrag für diese Fähigkeit?
4. Für welchen(n) Zwangsumschlag(en) gilt er? (Schweigen über Umschläge)
   ist kein gültiger Vertragsstaat mehr — ADR-017.)
5. Ist das eine neue Garantie oder eine neue Umsetzung einer bestehenden?
6. Reicht ein neues Implementierungsprofil oder Provider-Wert aus?
7. Ist ein ADR überhaupt notwendig – oder ist das ein Jira-Ticket?

Wenn die Antwort auf Ebenen unter "Contract" landet, wird kein ADR benötigt.
Das ist das gewünschte Ergebnis, keine Abkürzung.

---

## Verhältnis zu den ADR

Die ADRs sind die Quelle der Wahrheit; dieses Dokument ist eine abgeleitete Ansicht — in der
Wie auch `okgraph.py` ist eine abgeleitete, Einwegprojektion von Git.
Dokument und ADR widersprechen, der ADR gewinnt und dieses Dokument korrigiert wird,
weil der ADR die historische Aufzeichnung der architektonischen Entscheidung ist.
ADR-Evolution folgt dem Lebenszyklus-Konvention in
[`architecture/decisions/README.md`](../architecture/decisions/README.md):
akzeptierte ADRs sind historische Aufzeichnungen, erweitert oder geklärt durch neue ADRs
Statt neu zu schreiben.
