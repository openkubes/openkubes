# OK-14 — OpenClaw + Open WebUI UC-1 Beweise

Dies erfasst die reproduzierbaren PoC-Beweise, die in OK-14 angefordert werden.
wurde auf 2026-07-29 und die Nach-OK-92 Überprüfung auf 2026-07-30 durchgeführt. Beide
läuft verwendet `ok-ai`, das `openclaw`-Modell in Open WebUI und das Profil A
Diagnoseanbieter von OK-92.

## Anfangslauf (2026-07-29)

### Eingesetzte Komponenten

| Bauteil | Beobachtete Fassung |
|---|---|
| OpenClaw | `2026.7.1` |
| Plattform-Diagnostik Fassade | `ghcr.io/openkubes/platform-diagnostics-facade:0.1.3` |
| MCP Adapter | `ghcr.io/openkubes/platform-diagnostics-mcp-adapter:0.1.0` |
| kagent tools server | `ghcr.io/kagent-dev/kagent/tools:0.2.1` |

Alle Bereitstellungen waren während des Laufs auf `ok-ai` verfügbar.

### Szenarien zur Fehlerbehebung

Der automatisierte Evidenz-Läufer wurde aufgerufen mit:

```console
platform/ai/openclaw/scripts/uc1-evidence.sh --skip-restart
```

Es überprüfte die Vertragsform, wiederholbare Beweise Referenzen, Fähigkeit
Deltas und die Abwesenheit von eingebettetem geheimen Material.

| Szenario | Ergebnis | Nachweis |
|---|---|---|
| Plattform Gesundheit | Explizit ungeprüft | Die eingesetzte `0.1.3`-Fassade lieferte `status=unknown`. OK-92 ändert das Entwurfsgerüst, um nur `healthy`, `degraded` oder explizit `unavailable` mit einem Grund zurückzugeben. |
| ImagePullBackOff | Vorübergehen | `uc1-imagepull` erreichte `ImagePullBackOff`; die obere Hypothese nannte das fehlende/nicht vorhandene Bild, alle Hypothesen hatten Vertrauen und Gegenbeweisstatus, und jeder verfügbare Beweisgegenstand hatte eine wiederholbare URI. |
| CrashLoopBackOff | Explizit ungeprüft | `uc1-crashloop` erreichte `CrashLoopBackOff`. Die Antwort des Anbieters wurde abgelehnt, da die Hypothesen anstelle von genauen URIs referenziert wurden und eine Hypothese keine Gegenbeweise prüfte. OK-92 strafft die Prompt des Anbieters und hält die ungeprüfte Ausgabe explizit. |
| Kapazität delta | Vorübergehen | Ereignisse, Protokolle und beschreiben Beweise standen zur Verfügung. `host_journal` wurde mit einem Grund als `unavailable` zurückgegeben; `node_shell=false` wurde auch deklariert statt stillschweigend weggelassen. |

Die maschinenlesbare Laufübersicht war `26 passed, 7 failed, 5 manual`.
Fehler oben wurden als ehrliche Grenze Beweise beibehalten und sind im Besitz von
OK-92; sie führten nicht zu fabrizierten Diagnosen.

Die sieben gescheiterten Maschinenkontrollen waren:

1. Die Plattformgesundheit gab den verbotenen Fallback `status=unknown` zurück;
2. die CrashLoop-Antwort hatte keine gültige nicht leere `probable_causes`;
3. die CrashLoop-Tophypothese den beobachteten Ausfallmodus nicht genannt hat;
4. die CrashLoop-Hypothesen hatten nicht alle ein gültiges Vertrauen;
5. die CrashLoop-Hypothesen nicht alle Berichte überprüften den Gegenbeweis;
6. Die CrashLoop-Beweise waren leer oder fehlten an verfügbaren URIs und
7. die CrashLoop-Antwort hatte keine empfohlenen menschlichen nächsten Schritte.

Die fünf manuellen Items waren der separat ausgeführte Neustart-Test plus die vier
Operator überprüft die OpenClaw-Antwort, serverseitige Provenienz, Symptom
Konsistenz und Fehlen von Cluster-Anmeldeinformationen in OpenClaw.

## Nach-OK-92-Verifikation (2026-07-30)

Die erste Nacherneuerung gegen `0.1.4` hat die strukturellen Behauptungen aber
exponiert ein semantisches Falsch-Positiv: die CrashLoop-Reaktion beanspruchte einen Bild-Pull
Versagen, zitierte einen fabrizierten Pod-Namen und identifizierte nicht die injizierte
`DB_DSN`-Fehler. Dieses Ergebnis wurde abgelehnt, anstatt OK-14 zu schließen.

Die Erdung Fix wurde dann gegen Source-Revision `cb91018` und die
eingesetzte Fassade:

```text
ghcr.io/openkubes/platform-diagnostics-facade:0.1.7
sha256:9babaeb0ebaf49c281d31b9aa184de821d7d0c64d8c60e50a8564e0da94a0cf3
```

Der gestärkte Läufer wurde mit einem isolierten Namensraum aufgerufen:

```console
platform/ai/openclaw/scripts/uc1-evidence.sh \
  --skip-restart \
  --namespace ok14-evidence-grounded-v3 \
  --out /private/tmp/ok14-grounded-evidence-v3
```

Es meldete `39 passed, 0 failed, 5 awaiting operator confirmation`. Die fünf
Manual Items sind von der ersten Ausführung unverändert und haben bereits separate
Hinweise unten.

| Szenario | Automatisiertes Ergebnis | Beobachteter Wert |
|---|---|---|
| Plattform Gesundheit | Vorübergehen | HTTP 200, `status=healthy`, Provider-Fähigkeiten und eine nicht leere Zusammenfassung. |
| ImagePullBackOff | Vorübergehen | Die Fixtur erreichte `ImagePullBackOff`; die oberste Ursache identifizierte das nicht vorhandene Bild, und die Beweise verwendeten die eigentliche Kapsel `uc1-imagepull-95d97d7f8-mnsmb`. |
| CrashLoopBackOff | Vorübergehen | Die Befestigung erreichte `CrashLoopBackOff`; die Hochsicherheits-Top-Ursache identifizierte das fehlende `DB_DSN`, und die Beweise verwendeten den eigentlichen Pod `uc1-crashloop-578d86f786-lff4w`. |
| Kapazität delta | Vorübergehen | Ereignisse, Protokolle und Beschreibungen waren verfügbar; `host_journal` war mit einem Grund explizit nicht verfügbar. |

### Erdungskontrollen und semantisches Ergebnis

Die Fassade erhält jetzt den echten Pod-Inventar, Status, Ereignisse, beschreiben Ausgabe,
und Protokolle vom scoped Read-only-Tools-Server vor dem Aufruf der Diagnose
Modell. Es besitzt den kanonischen Beweiskatalog und liefert nur gesammelte URIs zurück.
Agent-bereitgestellte Ressourcenidentitäten außerhalb dieses Katalogs werden abgelehnt;
nicht referenzierte Sekundärhypothesen werden verworfen, und mindestens eine vollständige
Grund dafür ist erforderlich.

Der Läufer benötigt zusätzlich die CrashLoop Top Ursache, um `DB_DSN` (oder
den fehlenden erforderlichen Konfigurationsschlüssel), weist einen Image-Pull-Anspruch dafür zurück
fixture, und überprüft jede pod-scoped URI gegen die Live-fixture pod Namen.
Die akzeptierte oberste Ursache war:

```text
Missing required environment variable or ConfigMap key (DB_DSN) causing the application to exit on startup.
```

Alle maschinenprüfbaren Folgekriterien passieren nun. Zusammen mit den bestehenden
Wiederaufnahme, Provenienz, Symptom-Konsistenz und Nachweise über die Herkunftsgrenze,
Dies unterstützt die OK-14 **Go** Empfehlung. ADR-015's Statusübergang
bleibt dem in diesem ADR aufgezeichneten menschlichen Drei-Wege-Zeichen unterworfen.

## Open WebUI und MCP Provenienz

Das Open WebUI Gespräch wurde betitelt
`Workload Crash Loop Status — Open WebUI`. Vor dem Neustart, es ausgeübt:

1. `platform-diagnostics/investigate_workload`
2. `platform-diagnostics/collect_diagnostic_evidence`
3. die Fähigkeit-Delta-Antwort für nicht verfügbare Hostdiagnostik

Die Antworten beinhalteten diese folgenden Provenienzlinien:

```text
Source: platform-diagnostics/investigate_workload
Source: platform-diagnostics/collect_diagnostic_evidence
```

Der MCP Adapter hat gleichzeitig `ListToolsRequest` aufgenommen,
`CallToolRequest` und erfolgreiches HTTP 200 ruft an:

```text
/v1/investigate_workload
/v1/collect_diagnostic_evidence
```

Nach dem Neustart des Backends und einer expliziten MCP-Sonde, eine Follow-up-Gesundheitsanforderung
abgeschlossen durch den gleichen Weg und endete mit:

```text
Source: platform-diagnostics/get_platform_health
```

Der Adapter zeichnete die entsprechende `CallToolRequest` und HTTP 200 Reaktion auf.
von `/v1/get_platform_health`.

## Statelessness und Neustart-Test

Vor der Prüfung:

- pod: `openclaw-6bb9b94d8-d6l8k`
- gestartet: `2026-07-28T12:08:55Z`
- Anzahl des Neustarts: `0`
- Persistente Volumenansprüche: `0`

Die genaue Kapsel wurde gelöscht und durch den Einsatz ersetzt. Nach dem Test:

- pod: `openclaw-6bb9b94d8-2nffl`
- gestartet: `2026-07-29T11:53:31Z`
- Anzahl des Neustarts: `0`
- Rollout: erfolgreich

Die gleiche Open WebUI Konversation URL behält seinen Titel und alle drei vollständig
Vor-Neustart Benutzer/Assistenten Austausch. Eine Nach-Wiederaufnahme Follow-up auch abgeschlossen
durch die persistente MCP-Serverdefinition. Dies passiert das OK-14-Kriterium:
OpenClaw kann ersetzt werden, ohne Open WebUI-Konversationszustand zu verlieren.

Die MCP Serverdefinition blieb in der ConfigMap und in
`/home/node/.openclaw/openclaw.json`. `openclaw mcp doctor` lieferte `ok`, und
`openclaw mcp probe platform-diagnostics --json` lieferte alle drei erwarteten
Werkzeuge ohne Diagnose.

## Sicherheitskontrollen

Das erweiterte Profil Eine RBAC-Verifikation wurde an `ok-ai` übergeben:

- deklarierte Verben sind auf `get`, `list` und `watch` begrenzt;
- Geheimnisse und Wildcard-Ressourcen fehlen im ClusterRole;
- die erwartete ServiceAccount-Bindung vorhanden ist;
- `get`, `list` und `watch` auf Hülsen sind zulässig;
- `get`, `list` und `watch` über Geheimnisse werden verweigert;
- `create`, `update`, `patch`, `delete` und `deletecollection` auf Hülsen sind
  abgelehnt.

OpenClaw selbst hat keine Cluster-Kubeconfig oder Cluster-Zertifikat. Cluster liest
bleiben hinter dem Diagnosevertrag und seinem Umfang ServiceAccount.
