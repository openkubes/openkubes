# OK AI Roadmap — Vier Agenten. Eine Trusted Platform.

**Vier spezialisierte KI-Agenten. Unabhängige Autorität. Menschlich kontrollierte Operationen. Überprüfbare Ergebnisse.**

OpenKubes entwickelt vier optionale Agentenfunktionen auf einer gemeinsamen **Security-by-Contract**-Stiftung. Sie sind **parallele Tracks, keine Weiterentwicklung vom Assistenten zur uneingeschränkten Autonomie**. Core OpenKubes muss weiterhin ohne AI-Agenten arbeiten.

## Architektur auf einen Blick

[![Vier OpenKubes KI-Agenten, zwei menschliche Aufsichtsmodi und unabhängige policy-bounded Ausführung, mit zukünftigen HOTL gekennzeichnet Forschung nur.](ai-four-agents-security-architecture.svg)](ai-four-agents-security-architecture.svg)

*Konzeptuelle Zielarchitektur, kein implementiertes Vier-Agenten-System. Wählen Sie das native SVG aus, um es auf dieser Seite zu vergrößern.*

## Treffen Sie die vier Agenten

<div class="ok-ai-roadmap" aria-label="Vier spezialisierte OpenKubes AI-Agent Fähigkeit Tracks">
  <article class="ok-ai-roadmap__card ok-ai-roadmap__card--docs">
    <div class="ok-ai-roadmap__top"><span class="ok-ai-roadmap__icon" aria-hidden="true">📖</span><span class="ok-ai-roadmap__status">Experimentelle Validierung</span></div>
    <p class="ok-ai-roadmap__phase">Wissen &amp;-Anleitung</p>
    <h3>Assistent für KI</h3>
    <p>Beantwortet Dokumentationsfragen und führt Benutzer zu OpenKubes Architektur und Tutorials.</p>
    <p class="ok-ai-roadmap__boundary"><strong>Grenzen:</strong> Kein Cluster-Zugriff oder Befehlsausführung.</p>
    <a href="/ai/chat-preview/">Entdecken Sie den Chat-Prototyp →</a>
  </article>
  <article class="ok-ai-roadmap__card ok-ai-roadmap__card--diagnostics">
    <div class="ok-ai-roadmap__top"><span class="ok-ai-roadmap__icon" aria-hidden="true">🔎</span><span class="ok-ai-roadmap__status ok-ai-roadmap__status--planned">Implementierung</span></div>
    <p class="ok-ai-roadmap__phase">&amp; Untersuchung beobachten</p>
    <h3>KI-Diagnostika</h3>
    <p>Korreliert scoped Kubernetes Gesundheits-, Workload- und Beobachtungsdaten, um Vorfälle zu erklären.</p>
    <p class="ok-ai-roadmap__boundary"><strong>Grenzen:</strong> Read-only Werkzeuge; keine Geheimnisse oder Mutationen.</p>
    <a href="/ai/kagent-platform-diagnostics/">Untersuchung von Diagnoseverträgen →</a>
  </article>
  <article class="ok-ai-roadmap__card ok-ai-roadmap__card--operations">
    <div class="ok-ai-roadmap__top"><span class="ok-ai-roadmap__icon" aria-hidden="true">🛠️</span><span class="ok-ai-roadmap__status ok-ai-roadmap__status--planned">Vorgeschlagene · HOTL-Forschung</span></div>
    <p class="ok-ai-roadmap__phase">Wiederherstellung von &amp; beheben</p>
    <h3>KI SRE Agent</h3>
    <p>Pläne Kubernetes Sanierung, Upgrades und Wiederherstellung mit <strong>HITL</strong> und Zukunft, begrenzt <strong>HOTL</strong>.</p>
    <p class="ok-ai-roadmap__boundary"><strong>Grenzen:</strong> Kein direkter Schreibzugriff; unabhängig autorisierte Übergänge.</p>
    <a href="/ai/agentic-operations/">Entdecken Sie SRE-Operationen →</a>
  </article>
  <article class="ok-ai-roadmap__card ok-ai-roadmap__card--security">
    <div class="ok-ai-roadmap__top"><span class="ok-ai-roadmap__icon" aria-hidden="true">🛡️</span><span class="ok-ai-roadmap__status ok-ai-roadmap__status--planned">Forschung</span></div>
    <p class="ok-ai-roadmap__phase">&amp; bewerten empfehlen</p>
    <h3>KI-Sicherheitsagent</h3>
    <p>Untersucht RBAC, Policy Drift, Privileg-Risiken und Agent-Operation-Sicherheitsbeweise.</p>
    <p class="ok-ai-roadmap__boundary"><strong>Grenzen:</strong> Genehmigungen können nicht erteilt oder die Policy Authority ersetzt werden.</p>
    <a href="/architecture/security-first/">Erkunden Sie zuerst Sicherheit →</a>
  </article>
</div>

!!! info "Kapazität Reife, nicht Verfügbarkeit"
    **Experimentelle Validierung** bedeutet beschränkte private Lab-Evidenz (der Assistent hat ein Format/Quell-ID-Check bestanden, keine Erdung oder Public-Beta-Zertifizierung). **Umsetzung** bedeutet einen dokumentierten Vertrag und Komponenten, nicht einen verifizierten Produktionsdienst. **Vorgeschlagen** bedeutet einen entworfenen, nicht genehmigten Ausführungspfad. **Forschung** bedeutet Hypothesen, die neue Architekturentscheidungen und -tests erfordern. Keines dieser Labels bedeutet, dass ein Produktions-Vieragent-System oder Agent-originiertes HOTL verfügbar ist.

## KI SRE — HITL und HOTL

Es handelt sich dabei um **menschliche Aufsichtsmodelle**, nicht um aufeinander folgende Autonomieebenen. Beide müssen unabhängig durchgesetzte policy-bounded Execution verwenden.

<div class="ok-ai-oversight">
  <section class="ok-ai-oversight__item">
    <h3>HITL · Genaue menschliche Zulassung</h3>
    <p>Für die <strong>derzeitiger Vorschlag</strong> agent-originierte Mutationspfad, eine Person genehmigt den genauen kanonischen Übergang vor unabhängiger Autorisierung und begrenzter Ausführung.</p>
    <p class="ok-ai-oversight__example">Beispiele: spezifisches BYOH-Upgrade, Austausch einer Machine, Übergabe oder Clusterlöschung.</p>
  </section>
  <section class="ok-ai-oversight__item ok-ai-oversight__item--future">
    <h3>HOTL · Beaufsichtigte beschränkte Autonomie</h3>
    <p><strong>Künftige Forschung nur:</strong> Menschen setzen schmale, widerrufliche Berechtigungsmandate, überwachen die Ausführung und behalten Stop- und Recovery-Kontrollen. Ein ständiges Mandat ist niemals der permanente Agent RBAC.</p>
    <p class="ok-ai-oversight__example">Anwärter: Arbeitszeitsanierung im festen Feld unter Anwendungsbereich, Budgets und unabhängige Autorisierung.</p>
  </section>
</div>

**HOTL ist noch nicht zugelassen:** es erfordert einen neuen akzeptierten normativen ADR über die aktuelle ADR-035 Exact-Genehmigungsbasis hinaus und validierte Widerrufsbestellung, Budgets, Fechten, Wiedergewinnung und unabhängige Beweise. Selbst ein gültiger Vorschlag des SRE Agents ist **unvertrauenswürdige Kandidateneingabe**, keine kanonische Übergang oder eine Autorisierung.

[Lesen Sie Forschungspapier 001 — HITL, HOTL und Policy-Bounded Autonomy](../research/security/hitl-hotl-policy-bounded-autonomy.md).

## Capability Roadmap und Beweistore

| Beauftragter | Nächster Meilenstein | Nachweise, die vor der Weiterentwicklung erforderlich sind |
| --- | --- | --- |
| **AI-Assistent** | Auswerten von quellengestützten Antworten und sichere Installationsführung | Dokumentierter Korpus, Korrektheits- und Promptinjektionstests; kein Werkzeugprivileg |
| **AI-Diagnose** | Provider-neutrale Read-Only-Integration bestätigen | RBAC Denial-, Tool-Server-Identitätsisolation, Redaktion und scoped diagnostische Beweise |
| **KI-gestütztes SRE** | Validieren Sie geschützt exakte HITL Bewertung → Erteilung → Annahme → beobachtetes Ergebnis | Kanonikalisierung, negative Mutationstests, Versagen und Rückgewinnungsnachweise |
| **KI-Sicherheit** | Definieren Sie schreibgeschützten Bewertungsvertrag und Ergebnisschema | Rückführbare RBAC/Policy-Ergebnisse, falsch-positive Tests und kontrollierte Übergabe an SRE |

**Separates HOTL-Forschungstor für den AI SRE Agent:** Standing Mandment Lifecycle, Atomrisikoreservierungen, zuverlässiger Vorab-Akzeptanz-Widerruf, effektives Stop/Fencing, wiederherstellensichere Behörde und unabhängig geprüfte E2E-Ausfälle müssen entworfen, getestet und genehmigt werden, bevor ein agenteninitiierter HOTL-Execution Claim erstellt wird.

## Sicherheit durch Vertrag — gemeinsame Leitplanken

1. **Agent Identity is never execution authority.** AI-Agenten schlagen vor, vertrauenswürdige Aufnahme authentifiziert Provenienz und kanonischisiert den genauen Übergang. Ein gemeinsam privilegierter Toolserver ServiceAccount darf es einem Agenten nicht erlauben, diesen Pfad zu umgehen.
2. **Unabhängige Policy Authority und Vertragsvollstrecker** überprüfen Umfang, geschützte menschliche Zulassung bei Bedarf, Einzelnutzungszuschüsse und Feldbeschränkungen. Die Zulassung muss die tatsächliche Operation gegen den genehmigten Kontext durchsetzen.
3. **Die Controller besitzen eine eigene Aussöhnung.** Ein erfolgreicher Antrag, eine akzeptierte gewünschte Revision und ein gesunder Endzustand sind eindeutige Ergebnisse; unabhängige Beweise erfassen diese Unterscheidungen.
4. **Fail geschlossen ohne Sperrung legitime Verwertung.** Unüberprüfbare Autorisierung wird verweigert; Notfallwiederherstellung folgt einem gesondert geschützten Verfahren. Widerrufs- oder Wiederherstellungsgarantien sind Ansprüche erst nach profilspezifischen Tests.

Der **AI Security Agent bewertet Risiken, genehmigt aber niemals eigene Erkenntnisse oder gewährt SRE-Execution Authority**. Trusted Policy Evaluation bleibt unabhängig von allen vier Agenten. Trusted Deterministic Controller Recovery ist ein separates, explizit autorisiertes Modell und kein Shortcut rund um die HOTL-Forschungsanforderung.

## Entdecken Sie OpenKubes AI und Sicherheit

- [OK AI Übersicht](index.md) — Plattformkomponenten, Backends und Integrationsstartpunkte
- [kagent & Platform Diagnostics](kagent-platform-diagnostics.md) — schreibgeschützter Providervertrag und aktuelle Integrationsbeschränkungen
- [Agentic Operations](agentic-operations.md) — SRE - Modell für die Zuständigkeit für den Nachweis
- [Security First](../architecture/security-first.md) — gemeinsame akzeptierte Sicherheitsgrundsätze
- [Security & Trust Research](../research/security/index.md) — Forschung, Überprüfungen und offene Nachweispflichten

**Menschen regieren. Richtlinien beschränken. Maschinen ausführen. Beweise überprüfen.**
