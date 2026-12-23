# KI denkt. OpenKubes führt aus. Beweise beweisen.

* Hands-on Tutorial: Human-in-the-Loop (HITL) und Human-in-the-Loop (HOTL) Kubernetes Erholung**

> **Experimentelles lokales Labor — keine Produktionsautomatisierung.** Dieses Tutorial ändert nur die explizit genannte Einweg-Workload im lokalen `kind-wjax-demo` Cluster. Es geht davon aus, dass das vorhandene Demolabor W-JAX und dedizierte Anmeldeinformationen bereits installiert sind. Führen Sie diese Befehle nicht gegen gemeinsame oder Produktion Kubernetes Cluster aus.

In diesem Tutorial werden Sie bewusst eine nginx Deployment auf Null skalieren, einen LLM bitten, die Wiederherstellung vorzuschlagen, und zwei Möglichkeiten vergleichen, um die tatsächliche Änderung zu regeln: ** Genehmigung für eine genaue Operation** (HITL) und ** explizit aktivierte, eng begrenzte Überwachung** (HOTL). Sie werden Kubernetes unabhängig von dem, was die AI berichtet, inspizieren.

Dies ist die erhaltene, sicherheitsgehärtete Demo von **AI Tinkerers Düsseldorf, 25 November 2026** — keine universelle autonome SRE oder Produktionsgenehmigung Implementierung.

## Was du bauen und lernen wirst

| | HITL — Mensch genehmigt jede Operation | HOTL — Mensch überwacht gebundene Operationen |
| --- | --- | --- |
| Auslöser | Betreiber legt eine Sanierungsabsicht vor | Supervisor beobachtet stabile `0/0` Drift |
| Rolle des LLM | Vorschlag für strukturierte Daten zur Wiederherstellung | Die genauen erwarteten lokalen Wiederherstellungsdaten vorschlagen |
| Behörde | Politik plus ausdrückliche Genehmigung des genauen Vorschlags | Explizite lokale Opt-in plus deterministische Allowlist und Kubernetes Voraussetzungen |
| Ausführung | Operator führt den genehmigten Übergang aus | Vordergrund Supervisor Patches, die man erlaubt Deployment |
| Nachweis | Getrennte HITL Prüfstelle prüft Genehmigungs-/Ausführungsnachweise und beobachteten Zustand | Supervisor Rücklese plus **mutable, nicht signierte lokale JSONL**; *keine unabhängigen Beweise* |
| Zustand der Unterbrechung | Keine genehmigte Operation, keine genehmigte Ausführung | `--once` endet nach der Wiederherstellung; `--always` erfordert Strg-C, um zukünftige Versuche zu stoppen |

**Architektur in einer Zeile:** die LLM schlägt vor; vertrauenswürdige Code-Einschränkungen; Kubernetes versöhnt; Beweise müssen unabhängig von der Erfolgsansprüche eines Agenten überprüft werden.

## 0. Vorbereitung eines isolierten Labors

Diese Anleitung beginnt mit einer **bestehenden, gesunden W-JAX lokalen Umgebung**. Das W-JAX Setup wird nicht durch die HOTL Skripte gebootet. Um eine neue Umgebung zu bauen, folgen Sie der Quelle [W-JAX Demo Setup und Recovery Dokumentation](https://github.com/openkubes/ok-console/tree/main/demos/wjax-2026) und [HOTL README](https://github.com/openkubes/ok-console/blob/main/demos/ai-thinkers/README.md) bevor Sie fortfahren.

**Tools verwendet:** macOS mit Colima/Docker im getesteten Konferenzlabor, `kind`, `kubectl`, Python 3, `make` und einem lokal laufenden Ollama-Server mit `llama3.2:latest`. Andere Betriebssysteme wurden nicht als gleichwertige validierte Tutorialumgebung etabliert. Verwenden Sie den **merged `ok-console/main`**, nicht den archivierten Konferenzbereich.

```bash
git clone https://github.com/openkubes/ok-console.git
cd ok-console
git switch main
git pull --ff-only origin main

export DOCKER_CONTEXT=colima
# Set this to the EXISTING private W-JAX runtime, not the repo root:
export WJAX_DEMO_RUNTIME_DIR="/absolute/path/to/existing/private/wjax-runtime"
```

Das Laufzeitverzeichnis sollte privat sein (`0700`) und den dedizierten Demo-Executor kubeconfig enthalten, der durch den W-JAX Autorisierungsfluss erstellt wurde. ** Fügen Sie niemals ein oder übergeben Sie seinen Inhalt.** Führen Sie `make wjax-demo-auth` nicht aus, es sei denn, das Labor benötigt tatsächlich eine kridentielle Rotation.

### Vorflug — Erstlese

```bash
test -d "$WJAX_DEMO_RUNTIME_DIR" && echo "Runtime directory exists"
kubectl --context kind-wjax-demo get nodes
kubectl --context kind-wjax-demo -n wjax-demo get deploy wjax-nginx
make wjax-demo-check
make wjax-demo-status
curl -fsS http://127.0.0.1:11434/api/tags >/dev/null
ollama list
```

Überprüfen Sie den **genauen Kontext** `kind-wjax-demo`, Namespace `wjax-demo`, Deployment `wjax-nginx`, Bild `nginx:1.27.5-alpine` und gesunde **2/2** Repliken. Wenn das Labor nicht gesund ist, **stop**: Improvisieren Sie nicht gegen einen anderen Cluster. Die Basis-W-JAX-Dienste liefern die Konsole bei `127.0.0.1:8790/#/wjax` und HITL UI bei `127.0.0.1:8788/`. Falls diese unten sind, verwenden Sie das [W-JAX Runbook](https://github.com/openkubes/ok-console/tree/main/demos/wjax-2026), um sie zu diagnostizieren; `make wjax-demo` startet Dienste und ist keine Leseprüfung.

### Sicherheitsgrenze

Nur die Schritte **inzidenz-Simulation** und **explizite Ausführung** mutieren die benannte Einweg-Deployment. Für das HITL-Experiment stellen Sie sicher, dass **kein HOTL Supervisor läuft**. Verwenden Sie nicht den globalen `KUBECONFIG` oder Ihren aktuellen Standardkontext für diese Beispiele: Jede Mutation nennt `kind-wjax-demo` explizit.

## 1. Experiment A — Mensch-in-the-Loop (HITL)

HITL benötigt einen Menschen, der den *exact*-Kandidaten genehmigt, bevor er ihn anwenden kann.

### A1. Erstellen Sie einen bekannten Vorfall

Erst nach Bestätigung des richtigen Einweg-Clusters:

```bash
kubectl --context kind-wjax-demo -n wjax-demo \
  scale deployment/wjax-nginx --replicas=0
kubectl --context kind-wjax-demo -n wjax-demo \
  get deployment wjax-nginx
```

Beobachten Sie `0/0`. Öffnen Sie die [local HITL UI](http://127.0.0.1:8788/) und optional die [Console](http://127.0.0.1:8790/#/wjax), um die Workload-Beobachtung zu aktualisieren.

### A2. Bitten Sie um einen Vorschlag

Geben Sie diese Absicht in die HITL-Schnittstelle ein:

```text
Deploy nginx with two replicas to the demo cluster
```

Wählen Sie **Generieren Kandidaten** und überprüfen Sie die vorgeschlagenen eingegebenen Werte:

```json
{
  "operation": "deploy",
  "workload": "nginx",
  "replicas": 2,
  "target": "demo"
}
```

Die LLM-Ausgabe ist **candidate data**, keine Berechtigung zur Ausführung. Bestätigen Sie, dass die Richtlinie diesen genauen *demo* Vorschlag erlaubt und verbotene Ziele leugnet. Verwenden Sie **Verbotene Produktionsanforderung**, um die `TARGET_NOT_ALLOWED`-Abweisung zu überprüfen – es sollte keine Produktionsausführung stattfinden.

### A3. Überprüfung, Genehmigung, Ausführung

Wählen Sie **Genehmigen Sie den genauen Vorschlag**, dann **Ausführen genehmigten Betrieb**. Die menschliche Genehmigung ist an die genaue Kandidat/Gedächtnis gebunden; Genehmigung eines Kandidaten darf keine andere Operation genehmigen. Aktualisieren Sie den Workload-Status.

### A4. Überprüfen Sie unabhängig vom KI-Anspruch

```bash
kubectl --context kind-wjax-demo -n wjax-demo \
  rollout status deployment/wjax-nginx --timeout=90s
make wjax-demo-verify
```

Überprüfen Sie für die aktuelle HITL-Sitzung die Nachweise `HUMAN_APPROVED`, `EXECUTOR_APPLIED` und Recovery zusammen mit `desired=2`, `ready=2` und `available=2`. Eine manuelle Admin-Skalierung ist **nicht** HITL-Zulassungsnachweis. Wenn der Prüfer `ALREADY_VERIFIED` meldet, inspizieren Sie, welche Sitzung überprüft wurde, anstatt eine alte Quittung als neues Ergebnis zu interpretieren.

**HITL Takeaway:** *AI schlägt vor. Mensch genehmigt. Der Executor handelt. Ein separater Prüfer überprüft.*

## 2. Experiment B — Mensch-auf-der-Loop (HOTL)

HOTL ist **nicht HITL mit der Genehmigungstaste versteckt**. Hier entscheidet sich ein Mensch explizit für einen Vordergrund-Supervisor, dessen erlaubter Betrieb im Code fixiert ist. Dieser lokale Prototyp ist kein Produktionsstandauftrag.

Vor dem Start stellen Sie sicher, dass `wjax-nginx` wieder bei **2/2** ist, der HITL-Flow abgeschlossen ist und die Demolaufzeit von Sektion 0 bleibt konfiguriert. In jedem neuen Terminal setzen Sie `WJAX_DEMO_RUNTIME_DIR` erneut ein.

### B1. Starten Sie das Nur-Lese-Dashboard — Terminal A

```bash
cd /absolute/path/to/ok-console
export WJAX_DEMO_RUNTIME_DIR="/absolute/path/to/existing/private/wjax-runtime"
python3 demos/ai-thinkers/dashboard.py \
  --runtime-dir "$WJAX_DEMO_RUNTIME_DIR"
```

Öffnen Sie [127.0.0.1:8794](http://127.0.0.1:8794/). Es liest das lokale HOTL-Ereignisprotokoll und Herzschlag; es **kann Kubernetes-Änderungen nicht genehmigen oder ausführen**. Das zuletzt aufgenommene `VERIFIED` bedeutet historisches Rücklesen, keine Live-Gesundheit oder eine unabhängige signierte Quittung.

### B2. Geben Sie ausdrückliche, nur lokale Zustimmung — Terminal B

```bash
cd /absolute/path/to/ok-console
export DOCKER_CONTEXT=colima
export WJAX_DEMO_RUNTIME_DIR="/absolute/path/to/existing/private/wjax-runtime"
export AI_THINKERS_HOTL=I_ACCEPT_LOCAL_KIND_ONLY

make ai-thinkers-hotl-once
```

Lassen Sie diesen Prozess im Vordergrund. Es überprüft die private Laufzeit, dedizierte Executor kubeconfig und lokale Art Ziel, hält eine exklusive Laufzeitsperre und wartet auf stabile Drift. **Starten Sie keinen zweiten Supervisor.** Die Quelle bietet auch `make ai-thinkers-hotl-always`, aber dieses Tutorial verwendet absichtlich **one-shot** Operation.

### B3. Auslöser 1 begrenzter Rückgewinnung — Terminal C

Nach erneuter Überprüfung des gleichen Ziels:

```bash
kubectl --context kind-wjax-demo -n wjax-demo \
  scale deployment/wjax-nginx --replicas=0
```

Der Supervisor erwartet zwei konsistente Beobachtungen von `0/0` für dieselbe UID/Generation. Er bittet um einen lokalen Ollama für einen Kandidaten, akzeptiert **nur** die genauen JSON-Werte aus Teil 1 und verwendet dann einen Kubernetes JSON Patch mit `uid`, `resourceVersion` und bestehenden Repliken `0` als Vorbedingungen. Er kann **nur `spec.replicas` von 0 auf 2** auf der benannten lokalen Bereitstellung ändern.

Erwartete lokale Ereignissequenz:

```text
HOTL_ENABLED
DRIFT_CONFIRMED
AI_PROPOSAL
HOTL_EXECUTED
HOTL_RECOVERY_VERIFIED
```

Ein fehlgeschlagener Fehler meldet stattdessen `HOTL_FAILED_CLOSED`; behandelt ihn nicht als Erfolg oder stillschweigend erneut. Nach einer verifizierten One-Shot-Wiederherstellung stoppt der Supervisor.

### B4. Beide Ansichten des Ergebnisses prüfen

```bash
kubectl --context kind-wjax-demo -n wjax-demo \
  get deployment wjax-nginx
```

Erwartet: **2/2**. Überprüfen Sie den aktuellen Sitzungs-, Timeline- und Terminalstatus des HOTL-Dashboards. Das JSONL-Log kann lokal geändert werden und der Supervisor überprüft die Bereitschaft mit seinen **eigenen** Anmeldeinformationen. Es ist daher **keine unabhängige Überprüfung**. Führen Sie `make wjax-demo-verify` nicht so aus, als ob es HOTL validiert hätte: Dieser Prüfer erwartet korrekt ein HITL `HUMAN_APPROVED` Ereignis.

**HOTL Takeaway:** *Ein Mensch ermöglicht einen begrenzten Modus; deterministischer Code erlaubt eine eng umschlossene Operation; die KI erhält keine Kubernetes-Anmeldeinformationen.*

## 3. Negative Prüfung — fehlende Zustimmung ablehnen

Stellen Sie zunächst sicher, dass der vorherige `--once` Supervisor angehalten hat. In einem Terminal mit der Laufzeitvariable konfiguriert:

```bash
env -u AI_THINKERS_HOTL \
  python3 demos/ai-thinkers/hotl.py \
  --enable-hotl --once \
  --runtime-dir "$WJAX_DEMO_RUNTIME_DIR"
```

Erwartet: **nicht-Null Exit** mit der Meldung `HOTL disabled; require --enable-hotl and explicit AI_THINKERS_HOTL consent`. Diese Leugnung ist die erwartete **PASS**; sie darf die Deployment nicht ändern.

Optionale nicht-mutierende Codeprüfungen:

```bash
python3 -m py_compile demos/ai-thinkers/hotl.py demos/ai-thinkers/dashboard.py
python3 -m unittest discover -s demos/ai-thinkers -p 'test_*.py' -v
```

## 4. Sicher wiederherstellen, wenn die Demo fehlschlägt

Stoppen Sie einen HOTL Supervisor in seinem Vordergrund-Terminal mit **Strg-C** vor manueller Wiederherstellung; Strg-C kann einen bereits eingereichten Kubernetes Patch nicht widerrufen. Nur auf Ihrem bestätigten Einweg-Kontext:

```bash
kubectl --context kind-wjax-demo -n wjax-demo \
  scale deployment/wjax-nginx --replicas=2
kubectl --context kind-wjax-demo -n wjax-demo \
  rollout status deployment/wjax-nginx --timeout=120s
```

Beschreiben Sie dies als **manuelle Wiederherstellung**, keine agentischen Beweise. Bearbeiten Sie niemals JSONL-Dateien, um ein erfolgreiches Ereignis herzustellen. Halten Sie die Laufzeit und seine Kubeconfig privat.

## 5. Was dieses Experiment bewirkt — und nicht — beweist

- **Proven innerhalb der Grenzen der Demo:** exakte Kandidaten-Matching, explizite HOTL-Einwilligung, pinned lokales Ziel, konditional replica patch, Session-aware-Display und eine sichtbare Kubernetes-Lese-zurück.
- **Nicht für die Produktion etabliert:** widerrufliche unterzeichnete Zuschüsse, Autonomiebudgets, Wartungserkennung, vertrauenswürdige GitOps-Intention, Produktion RBAC, unabhängige HOTL-Verifikation, manipulationssichere Beweise, Multi-Operator-Koordination oder einen breit validierten E2E-Lebenszyklus.
- **Wichtige Unterscheidung:** Die größere OpenKubes Agentic Operations Architektur beschreibt ein geregeltes Zieldesign. Diese Demonstration implementiert eine **lokale experimentelle Teilmenge**, nicht die vollständig vorgeschlagene Architektur.

## Weiter erkunden

- [OpenKubes Konsole und W-JAX Demo](https://github.com/openkubes/ok-console)
- [HITL/HOTL Live-Demo README](https://github.com/openkubes/ok-console/blob/main/demos/ai-thinkers/README.md)
- [Original Düsseldorf Runbook](https://github.com/openkubes/ok-console/blob/main/demos/ai-thinkers/RUNBOOK.md) — historische Timings und Verzweigungen; verwenden Sie das zusammengeführte `main` für dieses Tutorial
- [Architektur: Agentische Operationen](../ai/agentic-operations.md)
- [Forschung: Politik-gebundene Autonomie](../research/security/hitl-hotl-policy-bounded-autonomy.md)

**AI denkt. OpenKubes führt aus. Beweise beweisen – aber nur, wenn die Beweise wirklich den Anspruch unterstützen.**
