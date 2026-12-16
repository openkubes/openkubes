# Umsetzungsrichtlinie: Agentische AI PoC (OpenClaw + Open WebUI)

**Scope:** Dieses Dokument definiert die Implementations-Schienen für OK-14 und
OK-15 — es ist normativ für diese Arbeit. Es tut absichtlich *nicht* neu definieren
Architekturentscheidungen; diese bleiben in der Verantwortung von
[ADR-Platform-015 (Agentische KI)](../architecture/decisions/ADR-Platform-015-agentic-ai.md).
Diese Richtlinie lebt eine Ebene unten: Implementierungsprofil und Anbieterwerte.

*Audience:** Ingenieure, die OK-14 (PoC) und OK-15 (Einsatz) ohne
vorherige Beteiligung an der ADR-015-Überprüfung.

**Quelle der Wahrheit für Aufgaben:** Die Jira-Tickets. Diese Richtlinie nicht
ihre Aufgabenlisten oder Annahmekriterien zu vervielfältigen — es fügt die Leitplanken hinzu und
die Plattform-lokale Kenntnisse, von denen die Tickets ausgehen.

- [OK-14 — PoC: OpenClaw + Open WebUI Tandem Architecture](https://kubernauts.atlassian.net/browse/OK-14)
- [OK-15 — Bereitstellung von OpenClaw auf OpenKubes (Phase 1 Makefile+Helm, Phase 2 Crossplane)](https://kubernauts.atlassian.net/browse/OK-15)

> **Side note — compliance:** DSGVO / EU AI Act Bewertung ist ausdrücklich
> Aufgeschoben durch ADR-015 (Out of Scope). Diese Bereitstellung ist nur PoC; nicht
> sie externen Nutzern offenzulegen oder personenbezogene Daten einzugeben.

---

## Teil A — Was bereits entschieden ist (nicht verhandelbar)

Diese vier Leitplanken stammen aus ADR-Platform-015 (Status: *vorgeschlagen*, anhängig
das Go/No-Go von OK-14). Es sind Vertragsentscheidungen. Sie implementieren
in ihnen, ihr entscheidet nicht über sie; die Formulierung unten ist eine verdichtete
Betriebszusammenfassung — im Zweifelsfall ist ADR-015 maßgeblich.

1. *Agent Interface Contract v1 = OpenAI Chat-Vervollständigung API + Tool Calling.**
   Dies ist das Drahtformat zwischen Open WebUI und dem Agent-Backend.
   Sie müssen dies sagen — das ist es, was sie als eine
   wählbares Modell in Open WebUI und was es austauschbar macht.

2. **Skills sind Verträge, nicht Werkzeuge.** Der Agent erreicht nur die Plattform
   durch benannte, schreibgeschützte Skill Contracts (Cluster Inspection, Log Query,
   Wissensgrafik, Dokumentation). Konkrete Werkzeuge (kubectl, OpenSearch
   client, MCP Server) sind austauschbare Implementierungen hinter ihnen.
   agent instance deklariert seine Fähigkeiten explizit; der deklarierte Satz ist:
   Agent überprüft API Oberfläche.

3. **Standardmäßig nur lesen.** Kein Agent mutiert Clusterzustand. Diagnose,
   Erklärung und *Entwurf* von Artefakten sind im Anwendungsbereich;
   Remediating und Selbstheilung sind nicht. Der Agent ServiceAccount RBAC ist
   abgeleitet von seinen erklärten Skill Contracts — schreibgeschützt, **Secrets Zugriff
   explizit ausgeschlossen**. *AI kann argumentieren; nur Menschen verschmelzen.*

4. **Open WebUI ist die Enterprise Layer; das Agent Backend ist austauschbar.**
   Open WebUI besitzt Multi-User, OIDC (Keycloak), RBAC und Chat Persistenz.
   Das aktuelle Implementierungsprofil verwendet OpenClaw als eine einzige Replizierung,
   Token-authentifiziertes Backend, das als staatenlos behandelt wird — seine bekannten Einschränkungen
   sind hinter dem Vertrag enthalten, und alle Rahmen sprechen Vertrag v1
   (z.B. kagent) kann es ersetzen.

   **Multi-Cluster Klarstellung (ADR-015 Addendum, 2026-07-21; ändert
   ADR-005 dokumentierte Standard-Topologie, Kernentscheidungen unverändert):** Öffnen
   WebUI bleibt die Selbstbedienungsfähigkeit von ADR-005 (jedes Team/Cluster kann
   noch Anspruch auf seine eigene Instanz) — eine dedizierte Instanz pro Workload Cluster
   ist nicht mehr die *nur* unterstützte Topologie. Heute hat nur ok-ai eine
   instance und wird eingesetzt; ok-shared und ok-robotics sollen eine
   kagent-backed ops agent anstelle eines per-team Chats UI, Registrierung in
   die ok-ai-Instanz als Modell, anstatt ihre eigenen zu behaupten — verfolgt als
   In-progress-Arbeit (OK-87, OK-92), noch keine engagierte Bereitstellung.
   WebUI bleibt das Frontend der ersten Tandem-Implementierung
   Profil; das **Agent Backend ist die Hälfte, die verallgemeinert wird** quer
   Cluster: OpenClaw + Ollama auf ok-ai (bereitgestellt), OpenClaw mit einem
   kagent-basiertes Skill Contract Backend für ok-shared und
   ok-robotics. Agent Interface Contract v1 regelt den Laufzeitdraht zwischen
   jede Backend-Instanz und Open WebUI einmal bereitgestellt. Es tut **noch nicht**
   Cover-Backend *Registrierung* (Identität, Endpunkt, Anmeldeinformationen, idempotent)
   Anwendung, Abmeldung) —
   `make connect-openwebui` Env-var-Mechanismus ist der heutige informelle Adapter
   für einen kleinen **Agent Backend Registration Contract** dass dieses Addendum
   Flaggen als Lücke, noch nicht formalisiert.

Wenn ein Schritt, den Sie im Begriff sind, um Konflikte mit einem dieser vier Punkte, stoppen
und lesen Teil C.

> **Umsetzung nach Verträgen.** Wenn die Umsetzung einfacher wird
> durch Verletzung eines Vertrags ist die Umsetzung falsch — nicht der Vertrag.
> (ADR-Platform-001 in einem Satz.)

---

## Teil B — Der PoC-Pfad (wie)

Führen Sie die Implementierung in dieser Reihenfolge aus: **OK-15 Phase 1 zuerst** (Sie benötigen eine
), **dann OK-14** (das PoC bestätigt dagegen), **dann
OK-15 Phase 2** (nur nach einem Go von OK-14 macht Plattformintegration
(Das Parlament nimmt die Entschließung an.)

Die Aufgabenlisten und Annahmekriterien leben in den Tickets.
das plattform-lokale Wissen, von dem die Tickets ausgehen.

### Plattformspezifische Provider-Werte (frei einstellen)

| Gegenstand | Wert | Anmerkung |
|---|---|---|
| Gemeinsames LLM-Backend | Ollama, `http://192.168.100.202:11434` | MetalLB IP auf dem Infra-Cluster, Namespace `ai-services` (ADR-Platform-005) |
| Geladenes Modell | `mistral:latest` | Der `ollama/llama3` in OK-15s Beispielkonfiguration ist illustrativ – ein Provider-Wert, keine Anforderung. Verwenden Sie, was geladen wird, oder laden Sie, was Sie brauchen. |
| GPU | Single RTX 4000 Ada, 20 GB VRAM, geteilt | Siehe ADR-015 AR-2: band die Iterationszahl und Timeouts Ihres Agenten; unbounded Schleifen verhungern jeden anderen Verbraucher. |
| WebUI öffnen | Existiert als Crossplane XRD (Selbstbedienungsanspruch); einzelne feste Instanz (ok-ai), nicht per Cluster | Die Bereitstellung einer neuen Instanz erfordert ~90 s auf einem boottrapped Workload-Cluster. Siehe ADR-015 Addendum (2026-07-21). |
| Bildregister | GHCR (`ghcr.io/openkubes/...`) | Harbor wurde evaluiert, wird aber nicht implementiert; stattdessen standardisierte das Team auf GHCR (OK-15 Verschluss, 2026-07-21). Drücken Sie hier das benutzerdefinierte OpenClaw Bild (OK-15 Phase 1). |

### Bekannte Fallstricke

- **`OLLAMA_BASE_URL` wird vom Open WebUI Chart nicht angewendet.** Nach
  Open WebUI bereitstellen, manuell einstellen:
  `kubectl set env deployment/<open-webui> OLLAMA_BASE_URL=http://192.168.100.202:11434 -n <namespace>`.
  Dies ist ein bekannter Diagrammfehler, kein Netzwerkproblem — check this before
  Konnektivität debuggen.
- **`--bind lan` ist für das OpenClaw Gateway erforderlich**, ansonsten
  Kubernetes Service- und Gesundheitssonden können den Prozess nicht erreichen (siehe OK-15).
  Schlüsselkonfiguration).
- **Die Staatenlosigkeit ist eine Annahme, keine Tatsache.** ADR-015 nimmt OpenClaw an
  kann alle lokalen Zustand auf Pod-Neustart verlieren, weil Open WebUI besitzt Chat
  Persistenz. OK-14 erfordert, dass Sie *verifizieren* dies: töten die Pod Mitte Sitzung
  und bestätigen, dass kein benutzer-sichtbarer Zustand verloren geht. Wenn die Annahme fehlschlägt, ist das
  ein Fund für das Go/No-Go – nicht etwas, um still herum zu flicken.

### Die Kagent-Bewertung ist Teil der PoC

OK-14 ist nicht "OpenClaw Arbeit machen" — die Go/No-Go-Empfehlung muss auswerten
OpenClaw *gegen Kagent* (Solo.io, CNCF Sandbox). Zwei offene Fragen sind
Verfolgt als Kontrollkästchen in OK-14:

1. Kann Kagent als OpenAI-kompatibles Backend hinter Open WebUI dienen oder
   erlegt er sein eigenes Frontend auf (was einen anderen Vertrag erzwingen würde).
   Schnitt)?
2. Was ist Kagents Reife und Freigabekadenz *als Datum der Entscheidung*?
   (Aktuelle Web-Forschung erforderlich — verlassen Sie sich nicht auf gecached Wissen.)

Beantworten Sie beides im PoC-Bericht. Das Ergebnis treibt den Statuswechsel von ADR-015 an
(vorgeschlagen → angenommen/abgelehnt) und ein kagenbegünstigtes Ergebnis tauscht die
Implementierungsprofil *ohne die Verträge zu berühren* — das ist der Punkt
von der Architektur.

### RBAC-Derivation (Phase 1 handgewalzt, Phase 2 generiert)

RBAC wird aus den erklärten Skill Contracts abgeleitet: **der Vertrag bestimmt
die erforderlichen Berechtigungen — nicht die Implementierung.** Unter der aktuellen Qualifikation
Verträge (nur nach Entwurf, ADR-015 Entscheidung 5), dies führt zu gelesenen
nur Verben, wobei Secrets-Zugriff explizit ausgeschlossen ist.

In Phase 1 schreiben Sie den ServiceAccount + Rolle/RolleBinding von Hand in die Helm
Chart; in Phase 2 erzeugt die Crossplane-Komposition sie aus
`spec.parameters.skills`. So oder so ist die Regel die gleiche: die Rolle enthält
genau die gelesenen Verben (`get`, `list`, `watch`) für die Ressourcen der deklarierten
Skill Contracts müssen — und **niemals** `secrets`, in jedem Namensraum, unter jeder
Geschicklichkeit. Wenn eine Fähigkeit scheint Secrets Zugang zu benötigen, fragt die Umsetzung
für mehr als ihre Vertragszuschüsse — Einstellung: Teil C.

---

## Teil C — Die Stop-Regel (eine Eskalationsentscheidung)

Dies ist kein Verbot — es ist Entscheidungslogik: es sagt Ihnen, *welche* von zwei
Pfade gelten für die Veränderung vor Ihnen. Die Grenze zwischen "tu es einfach"
und "eskalieren zuerst" ist die Vertragszeile von ADR-001: **Provider Werte sind
Ihre; Verträge sind nicht.**

**Freisetzen (Provider Werte / Implementierungsdetails):**
- IPs, Endpunkte, Namespaces, Tokens, replica-adjacent Tuning innerhalb der
  Einzelreplikationsbeschränkung
- Welches Modell Ollama dient; Resource Requests / Limits; Timeouts und
  Iterationsgrenzen
- Helm Diagrammstruktur, Makefile-Ziele, Bildaufbau-Details
- Alles, was die Tickets als Aufgabe markieren

**Stoppt und eskaliert (Vertragsberührung → neuer ADR + Drei-Wege-Überprüfung):**
- Jede Fähigkeit, die benötigt **Schreiben Zugriff** jeder Art — einschließlich "nur diese
  eine Anmerkung"
- Jede Geschicklichkeitsimplementierung, die **Secrets** in seinem RBAC benötigt
- Ein **Second Agent Backend läuft parallel** als Plattform
  OK-14 ist im Anwendungsbereich;
  Entscheidung der Plattform)
- Jede Änderung des **Agent Interface Contract** (verschiedenes Drahtformat,
  Versionsstoß, MCP-native Schnittstelle)
- Hinzufügen eines **neuen Skill Contract**, der nicht in ADR-015 aufgeführt ist (neuer benannter Vertrag =
  neue geprüfte API Oberfläche)
- Pro-User Autorisierung / Token Weiterleitung (explizit auf eine
  Vertrag v2 Gegenleistung)

**Wie eskalieren:** Öffnen Sie die Diskussion mit einem kurzen schriftlichen Problem
Anweisung, die auf den ADR-015-Abschnitt verweist, gegen den Sie stoßen, und führen Sie ihn aus
über die Checkliste zur Überprüfung in
[`docs/platform-engineering-method.md`](platform-engineering-method.md).
Die Regel der Plattform gilt für uns genauso wie für die Agenten, die wir bauen:
jeder kann argumentieren; der Vertrag ändert sich nur durch eine überprüfte Entscheidung.

**Der Test:** wenn Ihre Änderung einen Tausch von OpenClaw gegen Kagent überleben würde
ohne dass jemand bemerkt, ist es ein Provider-Wert — gehen Sie fort. Wenn der Swap würde
brechen, Sie berühren einen Vertrag — eskalieren.

---

*Sprachenkonvention: EN-erste (dieses Dokument); DE-Version folgt auf
Zusammenfluss nach Überprüfung. Bewertungen laufen drei-Wege (Arash / Claude / GPT) vor
commit*
