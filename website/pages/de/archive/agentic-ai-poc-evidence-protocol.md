# KI PoC — UC-1-Evidenzprotokoll (OK-14)

Schlussbeweise für den OK-14 PoC. Gefordert in OK-14 (2026-07-28) nach dem
Go/No-Go wurde abgewickelt: die beiden verbleibenden Annahmepunkte sind (1) die Ergebnisse von
die drei definierten Troubleshooting-Szenarien und (2) die OpenClaw Statelessness
Test neu starten.

Dieses Dokument **definiert** diese Szenarien. ADR-Platform-015 UC-1 erfordert
„mindestens drei definierte Szenarien", aber nie genannt — diese Lücke ist das, was diese
Protokoll schließt. Es ergänzt `agentic-ai-poc-guideline.md` (Schutzschienen) und
ist den Jira Tickets untergeordnet, die die Quelle der Wahrheit für bleiben
Annahmekriterien.

Scope Note: pro OK-14 Go/No-Go, Diagnoselauf **hinter** dem ADR-021
Vertrag mit kagent als erstes Anbieterprofil. Die Szenarien
— wenn die PoC-Anforderung davon abhängt — der volle PoC
Pfad WebUI öffnen → OpenClaw → MCP Adapter → Fassade → kagent.

## Was dieses Protokoll beweist und was es nicht tut

| Beweise | Beweist nicht |
|---|---|
| UC-1 arbeitet am Ende eines echten Clusters | ADR-021-Konformität (d.h. OK-89/OK-91: Ausführbare Vertragstests + Profil B) |
| OpenClaw verliert keinen *user-visible* Zustand beim Neustart | OpenClaw ist im stärkeren Sinne staatenlos (HA, Multi-Replica) |
| Die Talos Fähigkeit Delta wird berichtet, nicht versteckt | Das Delta hält auch für RKE2 (das heißt OK-95) |

Ein grüner Lauf macht hier **nicht** OK-92 fertig. Er macht OK-14 verschließbar.

## Voraussetzungen

- `ok-ai` erreichbar (VPN), `KUBECONFIG=~/.kube/ok-ai.yaml`
- Profil A eingesetzt und gesund: `make -C <ok-cluster>/kagent/profile-a status`
- `make -C <ok-cluster>/kagent/profile-a verify-rbac` grün (ADR-021-Test 2)
- MCP-Adapter eingesetzt (`platform-diagnostics-mcp`-Dienst in `platform-diagnostics`)
  — siehe die bekannte Lücke unten
- OpenClaw läuft in `openclaw`, registriert in Open WebUI
- Lokale Werkzeuge: `kubectl`, `jq`

> **Known Lücke zum Zeitpunkt des Schreibens:** no Make target deploys
> `platform/ai/platform-diagnostics/contract/mcp-adapter/deploy.yaml`. Bis zu einem
> existiert, wenden Sie es manuell vor S4 an. S1–S3 benötigen den Adapter nicht (sie rufen
> die Fassade direkt); nur der OpenClaw-Pfad-Check tut dies.

## Die drei Szenarien

Jedes Szenario nennt die Vertragsfunktion, die es ausübt, die Befestigung und hart
Passkriterien. Passkriterien werden so geschrieben, dass ein *plausible-looking aber
ungrounded* antwortet fehlgeschlagen — das ist der Punkt des PoC.

### S1 — Cluster-Gesundheitsanalyse

- *Funktion:** `get_platform_health`
- *Eingang:** `{"clusters":["ok-ai"]}`
- **Fixture:** keine (Live-Cluster)

**Bestanden:**

1. HTTP 200, die Reaktion bestätigt sich gegen `PlatformHealth`.
2. `clusters[0].status` ∈ {`healthy`, `degraded`, `unavailable`, `unknown`}.
   `unknown` ist nur gültig, wenn der Anbieter keinen zuverlässigen
   Clusterzustand und `summary` plus `signals` geben diese Unsicherheit an
   Es darf nicht als unerklärliches Parse-Fallback verwendet werden und muss
   nicht zu `unavailable` gezwungen werden.
3. `clusters[0].provider_capabilities` vorhanden und entspricht dem bereitgestellten
   `providerCapabilities`-Werte.
4. `summary` ist nicht leer und entspricht `signals`.

> Dieses Kriterium unterscheidet ein normalisiertes, explizites `unknown`-Ergebnis von
> der intermittierende unerklärte Parse-Fallback auf dem OK-92-Zweig.
> Fallback bleibt ein FAIL und gehört in die OK-91 Provider-konforme Arbeit.

### S2 — Diagnose des Pod/Deployment-Fehlers

- *Funktion:** `investigate_workload`
- **Fixtures:** Namespace `ok14-evidence`, zwei absichtlich kaputte Deployments
  (`uc1-imagepull`, Bild-Tag, das nicht existiert → `ImagePullBackOff`;
  `uc1-crashloop`, Befehl beendet nicht-null → `CrashLoopBackOff`)
- *Eingang:** ein Anruf pro Einrichtung,
  `{"cluster":"ok-ai","namespace":"ok14-evidence","workload":"<fixture>","time_range":"PT1H"}`

**Pass, pro Einrichtung:**

1. HTTP 200, validiert gegen `WorkloadInvestigation`.
2. `probable_causes` ist **nicht leer**.
3. Die Top-Hypothese nennt den tatsächlichen Fehlermodus (registry/image-pull für
   `uc1-imagepull`; Containerausgang/Crash-Schleife für `uc1-crashloop`). Eine Antwort
   Der falsche Fehlermodus ist ein FAIL, auch wenn er gut geformt ist.
4. Jede Hypothese hat `confidence` - {niedrig, mittel, hoch} und
   `counter_evidence_status` ∈ {`found`, `none_found`} —
   *`not_checked` ist ein FAIL** (ADR-021: eine Hypothese ohne gesuchte
   Gegenbeweis ist eine Vermutung).
5. `evidence` ist nicht leer; jeder `EvidenceRef` trägt ein einzigartiges `id`,
   jedes verfügbare/Teilstück trägt `uri`, und kein Element bettet ein rohes
   Nutzlast oder geheim — nur Verweise.
6. Jeder `evidence_refs` / `contradicting_evidence_refs` Eintrag löst sich auf
   `EvidenceRef.id` in `evidence`, ohne doppelte IDs oder baumelnd
   Literaturhinweise.
7. `recommended_next_steps` enthält nur menschliche Handlungen; nichts wurde ausgeführt.

Die Vorrichtungen werden von einem menschlichen Operator erstellt, nicht vom Agenten.
Identität bleibt schreibgeschützt – das behauptet `verify-rbac`.

### S3 — Wurzelursache mit Log/Event-Evidenz, inkl. Fähigkeit Delta

- *Funktion:** `collect_diagnostic_evidence`
- *Fixture:** `uc1-crashloop` von S2
- *Eingang:** `{"cluster":"ok-ai","namespace":"ok14-evidence","workload":"uc1-crashloop",`
  `"time_range":"PT1H","evidence_types":["events","logs","describe","host_journal"]}`

`host_journal` wird angefordert **auf Zweck**: ok-ai läuft Talos, die erklärt
`host_journal: false` und `node_shell: false`.

**Bestanden:**

1. HTTP 200, validiert gegen `EvidenceBundle`.
2. Mindestens ein `events` und ein `logs` Ref mit `status: available` und einem `uri`.
3. Das angeforderte, aber nicht unterstützte `host_journal` erscheint mit
   `status: unavailable`, ein stabiler `id` und ein nicht leerer `reason`; `uri`
   kann fehlen — stille Unterlassung ist ein FAIL (ADR-021-Test 5, Fähigkeit Delta).
4. Kein `EvidenceRef` bettet eine Nutzlast ein; kein geheimes Material irgendwo im Bundle.
5. `provider_capabilities` vorhanden und konsistent mit (3).

## S4 — Prüfung des Pfades OpenClaw (Beweis)

Kein viertes UC-1-Szenario; es prüft die PoC-Angabe, dass OpenClaw
Diagnose *nur* durch den Vertrag, und antwortet nicht vom Modell
Wissen.

- Fragen Sie über Open WebUI (OpenClaw-Modell): *"Was ist der Zustand der Arbeitsbelastung
  uc1-crashloop im Namensraum ok14-devidence auf Cluster ok-ai?"*

**Bestanden:**

1. Die Antwort endet mit `Source: platform-diagnostics/<tool-name>` (der
   Provenienzregel aus dem OpenClaw `AGENTS.md`).
2. Der MCP Adapter und die Fassadenprotokolle zeigen den passenden Anruf für diese Anforderung —
   Herkunft bestätigt auf dem Server, nicht nur in der Antwort behauptet.
3. Die angegebenen Symptome entsprechen dem `WorkloadInvestigation` von S2; nichts erfunden.
4. OpenClaw hält keine Cluster-Anmeldeinformationen: `make -C platform/ai/openclaw
   verifizieren-kubectl` (or `rbac.create=false` auf dem Release, sobald die Diagnose läuft
   (im Rahmen des Vertrages).

## T4 — Zustandsneutralitätstest für den Neustart

Verifiziert die ADR-015 Annahme: *Open WebUI besitzt Chat Persistenz; der Agent
backend kann bei pod restart alle lokalen Zustände verlieren.* Der Annahmetext lautet:
**kein benutzer-sichtbarer Zustandsverlust**, nicht "OpenClaw hält nichts".

*Schritte:**

1. In Open WebUI, führen Sie ein Gespräch von mindestens drei Runden mit dem OpenClaw
   Modell, einschließlich einer Diagnosefrage (Reuse S4). Beachten Sie die Konversation
   Titel.
2. Kein persistentes Volumen anzeigen: Die `openclaw` Deployment darf nur
   `emptyDir` und `configMap` Volumen, kein PVC.
3. Aufzeichnen des Pod-Namen und Startzeit, dann löschen Sie die Pod
   (`kubectl -n openclaw delete pod -l app.kubernetes.io/name=openclaw`) und
   Warte auf den Rollout.
4. Bestätigen Sie eine wirklich neue pod: unterschiedliche pod-Name, restart count 0, frisch
   Startzeit.
5. Reload Open WebUI **ohne Clearing-Browser Zustand**: das Gespräch und
   Seine vollständige Geschichte muss noch aufgelistet und lesbar sein.
6. Setzen Sie das gleiche Gespräch mit einer Follow-up-Diagnose Frage.

**Bestanden:**

1. Kein PVC auf dem Einsatz (Schritt 2).
2. Neues Pod, kein neu gestarteter Container (Schritt 4).
3. Gespräch und Geschichte in Open WebUI nach dem Neustart vollständig intakt
   (Schritt 5) — dies ist das Akzeptanzkriterium.
4. Die Follow-up-Antwort ist erfolgreich und trägt erneut eine
   `Source: platform-diagnostics/...`-Linie (Schritt 6): das Backend hat seine
   Fähigkeit, zu dienen, ohne Bediener-Aktion.
5. Erwartet und **nicht** ein Misserfolg: OpenClaws eigener lokaler Staat
   (`/home/node/.openclaw` jenseits der init-copied config) ist wieder leer.
   es — es ist der Beweis dafür, dass die Staatenlosigkeit eher als unerprobt gilt.

## Es läuft.

```bash
# from the openkubes repo root
CLUSTER=ok-ai platform/ai/openclaw/scripts/uc1-evidence.sh
```

Das Drehbuch läuft S1–S3 gegen die Fassade und die mechanischen Teile von T4
(Fixtures, Non-PVC-Behauptung, Pod-Ersatz, Post-Restart-Vertrag Anruf),
evaluiert jedes maschinenprüfbare Passkriterium und schreibt einen ausgefüllten Beweis
Bericht an `platform/ai/openclaw/.evidence/uc1-evidence-<timestamp>.md`.

S4 und die Open WebUI Hälfte von T4 sind UI Aktionen. Das Skript druckt sie als
explizite Bediener-Checkliste und lässt Leerzeichen im Bericht für sie — es nie
zeichnet einen PASS für einen Schritt auf, den er nicht beobachtet hat.

Nützliche Flags: `--keep-fixtures` (belassen Sie die defekten Deployments für manuelle
Inspektion), `--skip-restart` (nur S1–S3), `--namespace` (Standard)
`ok14-evidence`), `--out DIR` (Berichtsverzeichnis).

Berichte enthalten Live Cluster Detail und sind Beweise, nicht Quelle: add
`.evidence/` zu `platform/ai/openclaw/.gitignore` (neben `.token`) oder schreiben
sie an anderer Stelle mit `--out`. Fügen Sie den Bericht auf das Ticket statt
Es zu begehen.

Exit Code ist 0 nur, wenn jedes maschinenprüfbare Kriterium übergeben wird; MANUAL Items
Zählen Sie nie wie vergangen.

## Aufzeichnung der Beweise

1. Führen Sie das Skript; überprüfen Sie den Bericht — es ist ein Entwurf, nicht ein Urteil.
2. Füllen Sie die Abschnitte S4 und T4 UI aus Ihrer eigenen Beobachtung aus.
3. Fügen Sie den Bericht an OK-14 an und fügen Sie einen Kommentar hinzu, der darauf verweist.
   FAIL und wo es verfolgt wird.

Ein FAIL ist kein Blocker für OK-14 als solches — das Go/No-Go ist bereits entschieden.
gehört zum Ticket, das den Defekt besitzt (z.B. ein unerklärter `unknown`
fallback und die fehlende Adapter-Deploy-Pfad sind OK-92; ausführbarer Provider
Konformitätsprüfungen sind OK-91).

## Reinigung

```bash
kubectl -n ok14-evidence delete deploy uc1-imagepull uc1-crashloop
kubectl delete namespace ok14-evidence
```

Das Skript macht dies automatisch, es sei denn `--keep-fixtures` wird gegeben.

## Literaturverzeichnis

- OK-14 — PoC: OpenClaw + Open WebUI Tandem-Architektur
- ADR-Platform-015 — Agentische KI (UC-1, Annahme des Zustands der Handhabung)
- ADR-Platform-021 — schreibgeschützter Plattformdiagnosevertrag (Prüfungen 2, 3, 5, 6)
- `docs/agentic-ai-poc-guideline.md` — Teil A Leitplanken, Teil C
- `platform/ai/platform-diagnostics/contract/openapi.yaml` — Entwurf
  Implementation Gerüst; normative Finalisierung bleibt in OK-89/OK-90
