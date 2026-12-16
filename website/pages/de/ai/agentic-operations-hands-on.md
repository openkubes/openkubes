# Agentische Operationen Hands-on Lab: KI denkt. OpenKubes Executes. Beweise.

*W-JAX 2026 · Ein lokales Kubernetes-Wiederherstellungslabor für Entwickler**

Eine mit Null gewünschten Repliken konfigurierte Deployment kann bei `0/0` korrekt in Einklang gebracht werden; dies deutet nicht unbedingt auf einen Kubernetes-Fehler hin. In diesem Bildungslabor sind **zwei Repliken die vordefinierte Erwartung**. Beginnen Sie mit zwei nginx Repliken, die bewusst auf Null skalieren, dann verwenden Sie ein lokales Modell, um zu untersuchen und eine Reparatur vorzuschlagen – mit Richtlinien, menschlicher Zustimmung und Kubernetes Beobachtungen, die entscheiden, was als nächstes passiert.

Der interessante Moment ist nicht, wenn das Modell "fixed" sagt. Es ist, wenn Sie zeigen können, was genehmigt wurde, was lief und was Kubernetes tatsächlich berichtet.

<figure aria-label="OpenKubes Maskottchen Animation" style="margin: 1.5rem 0;">
  <div style="aspect-ratio: 16 / 9; width: 100%; background: #082c66;">
    <img id="wjax-mascot-poster" src="/ai/assets/wjax-2026/ok-mascot-hop.jpg" width="1672" height="942" alt="OpenKubes-Lächeln OK Roboter Maskottchen hopping neben Cloud, Code und Plattform Symbole." style="display: block; width: 100%; height: 100%; object-fit: contain;">
  </div>
  <figcaption id="wjax-mascot-description" style="position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; border: 0;">Das Maskottchen OpenKubes OK hopst neben Plattformsymbolen. Diese dekorative Animation hat keine Audio- oder Laboranweisungen. Verwenden Sie die sichtbaren Wiedergabesteuerungen zum Anhalten oder Nachspielen; mit eingeschränkter Bewegung aktiviert, drücken Sie Play zu starten.</figcaption>
</figure>

<template id="wjax-mascot-player">
  <video controls muted playsinline loop autoplay preload="none" poster="/ai/assets/wjax-2026/ok-mascot-hop.jpg" width="1672" height="942" aria-label="OpenKubes OK Maskottchen Hopping Animation" aria-describedby="wjax-mascot-description" style="display: block; width: 100%; height: 100%; object-fit: contain;">
    <source src="/ai/assets/wjax-2026/ok-mascot-hop.mp4" type="video/mp4">
    Ihr Browser unterstützt kein HTML5-Video. <a href="/ai/assets/wjax-2026/ok-mascot-hop.mp4">Sehen Sie sich die OpenKubes Maskottchen Animation (MP4) an oder laden Sie sie herunter.</a>
  </video>
</template>
<script>
(function () {
  var poster = document.getElementById("wjax-mascot-poster");
  var template = document.getElementById("wjax-mascot-player");
  if (!poster || !template || !template.content) return;
  var motion = window.matchMedia ? window.matchMedia("(prefers-reduced-motion: reduce)") : null;
  var video = template.content.querySelector("video").cloneNode(true);
  video.muted = true;
  // The template is inert: disable autoplay BEFORE inserting a reduced-motion player.
  if (!motion || motion.matches) video.removeAttribute("autoplay");
  poster.replaceWith(video);
  if (motion) {
    var stopForReducedMotion = function () {
      if (motion.matches) {
        video.removeAttribute("autoplay");
        video.pause();
      }
    };
    if (motion.addEventListener) motion.addEventListener("change", stopForReducedMotion);
    else if (motion.addListener) motion.addListener(stopForReducedMotion);
  }
})();
</script>

**[Starten Sie das komplette praktische Tutorial](https://github.com/openkubes/ok-console/blob/main/demos/wjax-2026/TUTORIAL.md)** · **[Erkunden Sie die Laborimplementierung](https://github.com/openkubes/ok-console/tree/main/demos/wjax-2026)**

!!! info "Lokale Bildungsdemonstration"

    Dieses Labor zeigt einen vom Menschen kontrollierten Recovery-Workflow auf einem Einwegcluster. Es ist kein produktionsreifes autonomes Sanierungssystem oder der Nachweis, dass die vollständige Referenzarchitektur für OpenKubes Agentic Operations implementiert ist.

## Was du lernen wirst

- Unterscheidende Abgleichung der konfigurierten Replikationszahl aus dem Labor Die vordefinierte Erwartung von zwei Repliken: `0/0` kann eine Null-Replica-Spezifikation korrekt erfüllen.
- Untersuchen Sie durch eine separate schreibgeschützte Identität und unterscheiden Sie die beobachteten Fakten von einer beratenden Modellbewertung.
- Überprüfung eines nicht vertrauenswürdigen, strukturierten Operationsvorschlags gegen eine deterministische Politik, bevor er seine genaue Verdaulichkeit billigt.
- Überprüfen Sie die positiven und negativen RBAC-Kontrollen des Executors, einschließlich der Grenzen der Namensraumisolation.
- Überprüfen Sie die Wiederherstellung von Kubernetes UID, Erzeugung, Replik und Bildbeobachtungen anstatt einer erfolgreichen Anwendung oder einer KI-Antwort zu vertrauen.

## Beyond GitOps: Vom begehrten Staat zu geführten Operationen

GitOps-Tools wie **Argo CD und Flux bieten bereits deklarative Abgleich** und können bei entsprechender Konfiguration die Konfigurationsdrift korrigieren. [Argo CD automatisierte Synchronisation mit Selbstheilung](https://argo-cd.readthedocs.io/en/stable/user-guide/auto_sync/) kann Live-Status auf die angegebene Konfiguration wiederherstellen, während [Flux Kustomisierungen](https://fluxcd.io/flux/components/kustomize/kustomizations/) regelmäßige Abstimmung Ressourcen und korrekte Drift. Wiederherstellen einer deklarierten Replik Zahl verwendet diese etablierten Fähigkeiten; es ist nicht ein OpenKubes Innovation.

OpenKubes Agentic Operations **aims ergänzt GitOps** mit Kontextdiagnostik, KI-unterstützten Vorschlägen, deterministischer Politikevaluierung, menschlicher Zulassung, begrenzter Ausführung und unabhängiger Verifizierung. Die produktionsorientierte Architektur ist eine Richtung für den kontrollierten Betrieb um bestehende Aussöhnungsbesitzer, nicht eine gelieferte Integration, die von diesem Labor gezeigt wird.

In einer von GitOps verwalteten Produktionsumgebung sollte Remediation normalerweise dem **autorisierten GitOps-Workflow** folgen – zum Beispiel eine Änderung der Git-Quelle der Wahrheit überprüfen und genehmigen, dann Argo CD oder Flux es in Einklang bringen lassen. Direktes Patching Git-managed-Ressourcen können diesen Workflow umgehen und durch Aussöhnung wieder rückgängig gemacht werden.

Die implementierte W-JAX Demo verwendet einen **lokalen Python-Diagnoseanbieter**, einen **manual Assessment-to-Proposal Handoff**, einen **demo Executor** und **unsigned local JSONL Evidence**. Sie veranschaulicht ausgewählte Grenzen; sie implementiert nicht die zukünftige produktionsorientierte Agentic Operations Architektur oder den Produktions-OK-147 Lifecycle Executor.

## Bevor Sie beginnen

Erlauben Sie **45–60 Minuten plus Installation und Image/Modell-Downloads**. Vertraulichkeit mit einem Terminal, Git und Basis Kubernetes Bereitstellung ist ausreichend; kein Produktionscluster wird benötigt.

| Anforderung | Laborumgebung |
| --- | --- |
| Entwicklungsumfeld, das unter den Leitfaden fällt | macOS 14 oder neuer; Apple Silicon mit nativem ARM Colima oder Docker Desktop. Intel Macs verwenden die Architekturanpassung des Guides. |
| Lokale Kubernetes | Docker-kompatible Laufzeit, Art und Kubectl; ein Einweg-Cluster namens `wjax-demo` mit Kontext `kind-wjax-demo`. |
| Entwickler-Tools | Homebrew, Git, Python 3.10+, Node.js 22.12+ und pnpm 10.17.1, wie im Tutorial angegeben. |
| Lokale KI | Ollama auf dem Mac Host mit `llama3.2:latest`; ungefähr 2 GB für den Modell-Download. |
| Aufkommen | Platz für Kubernetes/Container-Bilder und Speicher für VM und Ollama; das Colima-Beispiel weist dem VM vier CPUs und 6 GiB zu. |

Der veröffentlichte Walkthrough deckt macOS ab. Linux und Windows/WSL sind hier nicht als unterstützte Walkthroughs dokumentiert. Alle lab HTTP-Dienste hören auf Loopback; halten Sie das Labor lokal.

### Von Anfang an

```bash
git clone https://github.com/openkubes/ok-console.git
cd ok-console
git switch main
```

Diese Befehle beziehen das Labor aus dem gepflegten Zweig. Fahren Sie mit dem **[complete Tutorial](https://github.com/openkubes/ok-console/blob/main/demos/wjax-2026/TUTORIAL.md)** für Abhängigkeiten und jeden Setup-, Genehmigungs- und Verifikationsschritt fort. Der Reader ist in diesem Klon enthalten; es wird kein externes Reader-Repository benötigt.

Es gibt kein automatisches Bootstrap. Sie erstellen explizit die Art Cluster, Namespace und erste Bereitstellung, Bereitstellung Reader- und Executorberechtigungen separat, starten Ollama und starten dann die vier lokalen Dienste: Konsolenvorschau, Reader, Diagnostics und Agentic Demo. Ollama ist ein zusätzlicher Vorbedingungsdienst. `make wjax-demo` startet den vorbereiteten Stack; es stellt den Cluster nicht zur Verfügung.

## Die Architektur, die Sie ausführen werden

![Lokale Demoarchitektur: Kubernetes feeds the read-only Reader and Python Diagnostics provider; Ollama berät und schlägt separat vor; deterministische Politik und menschliche Zulassung Gate der Demo Executor; Kubernetes Beobachtungen füttern lokale Beweise.](assets/wjax-2026/01-architecture.svg)

*Abbildung 1. Implementierte lokale Demo-Architektur. Die Assessment-to-Proposal-Handoff ist manuell.*

Die Komponenten machen die Vertrauensgrenzen sichtbar:

| Bauteil | Verantwortung und Grenzen |
| --- | --- |
| Leser | Benutzt einen eigenen ServiceAccount, um Pods und Deployments in `wjax-demo` zu erhalten/Listen. Er kann Workloads nicht mutieren oder Geheimnisse, Events oder Protokolle lesen. |
| Diagnostik | Ein lokaler **Python-Provider, nicht kagent**. Er verbraucht Reader-Snapshots und meldet Intent Drift und nicht verfügbare Beweise. Er hat keine Kubernetes-Anmeldeinformationen oder Remediationsfähigkeit. |
| Ollama | Erzeugt eine beratende Beurteilung und, auf einen getrennten menschlichen Antrag, ein Kandidat Vorschlag. Sein Ergebnis ist nicht vertrauenswürdig; es erhält keine Executor Anmeldeinformationen und kann eine Reparatur nicht genehmigen. |
| Politik und menschliches Tor | Vertrauenswürdiger Demo-Code überprüft ein exaktes Schema und die Allowlist. Eine Person genehmigt den genauen Kandidatenverdauung, dann löst bewusst einen einzigen Ausführungsversuch aus. Lokale Browser-Zulassung ist nicht Enterprise IAM. |
| Demo-Vollstrecker | Trusted Python-Code liefert ein festes nginx-Manifest und verwendet es mit einem separaten, begrenzten ServiceAccount. Dies ist **nicht die Produktion OK-147 Lifecycle Executor**. |
| Rückgewinnungsprüfer | Führt schreibgeschützte Kubernetes GETs mit der Demo Executor Credential aus und korreliert Beobachtungen mit der genehmigten Anwendung. Es ist unabhängig von dem Anspruch des Modells und HTTP anwenden Ergebnis, sondern teilt sich die lokale Demo-Trust Grenze. |

Die Setup-Skripte vergleichen den API-Endpunkt des ausgewählten Kontexts und CA mit dem Kubeconfig der Art für den genauen lokalen Cluster vor der Bereitstellung von Identitäten. Credentials sind temporär, ausschließlich erstellt und durch restriktive Berechtigungen geschützt. Bestehende Anmeldeinformationen bleiben erhalten. Dies ist ein Einweg-Demo-Sicherheitsschutz, nicht Produktionsclusterbescheinigung. Setup kann seine bestehende Demo ServiceAccount, Role and RoleBinding über `kubectl apply` aktualisieren; es darf die Anwendung Deployment niemals zurücksetzen.

## Vom gesunden Arbeitspensum bis zur verifizierten Erholung

![Recovery flow: Zero-Replica Drift führt zu Lese-only-Diagnose und Ollama-Bewertung; ein Mensch initiiert einen Vorschlag; Politik Leugnung blockiert es, während ein erlaubter Vorschlag erfordert immer noch genaue menschliche Genehmigung, bevor gebunden gelten, zwei fertige Repliken und Lese-only-Verifikation.](assets/wjax-2026/02-recovery-flow.svg)

*Abbildung 2. Politische Berechtigung und menschliche Autorisierung sind separate Tore.*

1. ** Establish `2/2`.** Erstellen Sie `wjax-nginx` in `wjax-demo` und beobachten Sie zwei fertige Repliken. Führen Sie Drift nur in einem frischen, Einweg-Labor; lassen Sie eine bestehende gesunde Probenbelastung allein, es sei denn, Sie bewusst wählen eine neue Übung.
2. **Einführen `0/0` Intent Drift.** Explizite Skala auf Null. Kubernetes kann diese Null-Replikationsspezifikation korrekt in Einklang bringen. Der Unterschied ist gegen die vordefinierte Erwartung des Labors von zwei Repliken; `0/0` allein stellt keinen Kubernetes Ausfall fest.
3. ** Investigieren Sie schreibgeschützt.** Fordern Sie Diagnose an. Erwarten Sie `INTENT_DRIFT`, `MANUAL_REVIEW_REQUIRED` und `execution_allowed: false`; nicht verfügbare Beweise bleiben nicht verfügbar.
4. ** Fordern Sie Ollama um eine beratende Bewertung an.** Die Bewertung kann auf menschliche Kontrollen hindeuten. Sie kann nichts genehmigen oder ausführen, und sie startet nicht automatisch einen Wiederauffüllungsvorschlag.
5. **Initiieren Sie einen Vorschlag separat.** Geben Sie `Deploy nginx with two replicas to the demo cluster` in der Demo UI. Ollama schlägt einen strukturierten Kandidaten vor; deterministische Politik validiert seine Felder und exakt erlaubte Betrieb.
6. **Approve, dann ausführen.** Inspect the candidate and digest, klicken Sie auf **Approve exact propose**, dann separat klicken Sie auf **Execute authorized operation**. Der gebundene Vollstrecker reicht das fixe Manifest ein. `APPLY_SUBMITTED_NOT_READY` bedeutet nur Submission.
7. **Beobachten Sie `2/2` und überprüfen Sie dann.** Überprüfen Sie Rollout und Bereitstellungsbereitschaft unabhängig. Führen Sie `make wjax-demo-verify` aus, um die Genehmigung/Antragsbeweise mit den tatsächlichen Kubernetes-Beobachtungen zu korrelieren und `READY_VERIFIED` aufzuzeichnen, wenn die Überprüfungen bestehen.

Der Wiederherstellungspfad ist **`0/0 → Ollama → Policy → Human Approval → Executor → 2/2 → READY_VERIFIED`**. Versuchen Sie auch die verbotene Produktionsanforderung des Tutorials: Die Richtlinie muss sie verweigern, ohne Ausführung anzubieten.

## Was zählt als Beweis?

![Evidence-Kette: PROPOSAL_EVALUATED und HUMAN_APPROVED teilen sich eine Verdauung; EXECUTOR_ANWENDUNG wird gefolgt von Lese-only Überprüfung der UID, Erzeugung, Repliken und Bild; Kontrollen produzieren RECOVERY_VERIFIZED oder RECOVERY_VERIFIZATION_FAILED.](assets/wjax-2026/03-evidence-chain.svg)

*Abbildung 3. Ein akzeptierter Antrag ist ein Kontrollpunkt, kein Bereitschaftsurteil.*

Der Prüfer überprüft die Deployment UID, versöhnte Generation, zwei gewünschte/bereite/verfügbare Repliken und erwartetes `nginx:1.27.5-alpine`-Vorlagenbild. Eine erfolgreiche neue Verifikation fügt `RECOVERY_VERIFIED` mit Ergebnis `READY_VERIFIED` an lokale JSONL-Evidenz an. Wenn eine erfolgreiche Terminalverifizierung bereits für die neueste Anwendung existiert, meldet `ALREADY_VERIFIED` diesen historischen Datensatz; er führt keine frische Gesundheitsprüfung durch.

**Lokale JSONL-Evidenz ist nicht kryptographisch signiert oder manipulationssicher.** Diese Überprüfungen stellen beobachtete Bereitstellungsbereitschaft innerhalb der lokalen Demo fest, nicht HTTP-Anwendung Gesundheit, Pod Image-Digest Provenienz oder unabhängig signierte Produktionsbescheinigung. Diagnostik verwendet aktuelle Snapshots und Pod-Namen-Matching anstatt historische Telemetrie oder Eigentümer-Referenznachweis. Fehlende Ereignisse, Protokolle, Cilium und Hostdaten dürfen keine erfundenen Erklärungen werden.

## Die Grenzen verstehen, bevor sie verlängert werden

Der Executor kann die namens `wjax-nginx` Deployment und get/list pods erhalten/patch/updaten. Er kann auch **erstellen Deployments überall innerhalb von `wjax-demo`**: Kubernetes RBAC kann nicht durch Ressourcennamen erstellen einschränken. Patch/update Berechtigungen beschränken nicht, welche Felder sich ändern können; die feste Manifest- und exakte Allowlist werden von der vertrauenswürdigen Anwendung durchgesetzt. Ein gestohlenes Token hat die breiteren Berechtigungen seiner Rolle. Die Identitäten haben keine Lösch- oder Geheimnisberechtigungen, sofern keine zusätzlichen externen Bindungen mehr Zugriff gewähren.

Dieses Labor implementiert keine Produktion OK-147-Lebenszyklusausführung, unterzeichnete Zuschüsse, dauerhafte Autorisierungsansprüche, atomare gewünschte Akzeptanz, Unternehmensauthentifizierung oder unabhängig signierte Beweise. Lesen Sie die Referenzarchitektur [Agentic Operations](../agentic-operations-reference-architecture.md) für diese vorgeschlagenen Verantwortlichkeiten und die Übersicht [OK AI Agentic Operations](agentic-operations.md) für den weiteren Kontext. Für Kubernetes-native Diagnosearbeiten über diese Python Demo hinaus, siehe [agent & Platform Diagnostics](kagent-platform-diagnostics.md).

## Versuchen Sie das Labor, dann überprüfen Sie den Code

**[Folgen Sie dem kompletten Tutorial auf main](https://github.com/openkubes/ok-console/blob/main/demos/wjax-2026/TUTORIAL.md)** für Befehle, erwartete Ergebnisse, credential Ablauf und Fehlerbehebung. **[Browse die Implementierung auf main](https://github.com/openkubes/ok-console/tree/main/demos/wjax-2026)**, um die Richtlinie, separate Identitäten und Ausführungspfad zu überprüfen.

Zurück zur [OK AI Übersicht](index.md) oder erkunden Sie die [Referenzarchitektur](../agentic-operations-reference-architecture.md) nach Ihrer ersten verifizierten Wiederherstellung.
