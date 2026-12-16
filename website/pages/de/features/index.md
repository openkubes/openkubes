---
title: OpenKubes-Funktionen
description: Funktionen, Bereitstellungsmodelle und dokumentierter Reifegrad der OpenKubes-Plattform.
---

# OpenKubes-Funktionen

<div class="ok-features-hero">
<p class="ok-features-kicker">OPEN SOURCE · SOUVERÄN · VERTRAGSBASIERT</p>
<h2>Ihre Infrastruktur. Ihre Plattform.</h2>
<p>Bauen, betreiben und entwickeln Sie souveräne Kubernetes-Plattformen auf physischer, virtueller oder Cloud-Infrastruktur. Explizite Lebenszyklusverträge, Sicherheitsgrenzen und überprüfbare Ergebnisse geben Ihnen die Kontrolle.</p>
<div class="ok-features-actions"><a class="ok-features-primary" href="/architecture/" hreflang="en">Architektur entdecken (EN)</a><a href="/tutorials/" hreflang="en">Erste Schritte (EN)</a></div>
</div>

## Plattformfunktionen im Überblick

[![OpenKubes-Funktionsmodell mit CLI, Console und KI, Plattformverträgen, Lebenszyklus, Observability und Entwicklungsumgebungen. Sicherheitsprinzipien bilden das Fundament.](platform-capabilities.svg)](platform-capabilities.svg)

*Konzeptionelles Modell. Die dargestellten Funktionen haben unterschiedliche Reifegrade.*

## Plattformfunktionen entdecken

<div class="ok-features-grid">
<article class="ok-feature-card"><h3>Infrastruktur frei wählen</h3><p>Betreiben Sie Kubernetes mit BYOH auf vorhandenen physischen oder virtuellen Hosts. Die Wahl der Infrastruktur bleibt vom Lebenszyklusvertrag getrennt.</p><a href="/docs/byoh/advanced-guide/" hreflang="en">BYOH Advanced Guide (EN)</a><p><a href="/infrastructure/lifecycle-engine/" hreflang="en">Lifecycle Engine (EN)</a></p></article>
<article class="ok-feature-card"><h3>Kubernetes-Lebenszyklus verwalten</h3><p>Steuern Sie den Sollzustand mit nativen Cluster-API-Ressourcen. Das Modell umfasst kontrollierte In-Place-Upgrades, explizite Freigaben und definierte Wiederherstellungsgrenzen.</p><a href="/architecture/capi/" hreflang="en">Cluster-API-Architektur (EN)</a><p><a href="/infrastructure/lifecycle-engine/" hreflang="en">Lifecycle Engine (EN)</a></p></article>
<article class="ok-feature-card"><h3>Deklarative CLI</h3><p>Deklarieren Sie Cluster-Anforderungen, prüfen Sie Pläne und starten Sie unterstützte Lebenszyklusabläufe mit der Community-Vorschau der OK CLI.</p><a href="/tutorials/ok-cli-v1.0.1-getting-started/" hreflang="en">Erste Schritte mit der OK CLI (EN)</a></article>
<article class="ok-feature-card"><h3>OpenKubes Console</h3><p>Behalten Sie Cluster im Blick und erproben Sie abgesicherte Betriebsabläufe mit überprüfbaren Nachweisen in einer lokalen Evaluierungsumgebung.</p><a href="/console/" hreflang="en">OpenKubes Console entdecken (EN)</a></article>
<article class="ok-feature-card"><h3>KI und agentengestützter Betrieb</h3><p>Integrieren Sie selbst betriebene KI-Dienste und Agenten mit begrenzten Befugnissen. Die Autorisierung sensibler Maßnahmen bleibt unabhängig vom Sprachmodell.</p><a href="/ai/" hreflang="en">OK AI entdecken (EN)</a></article>
<article class="ok-feature-card"><h3>Observability per Vertrag</h3><p>Definieren Sie Metriken, Dashboards, durchsuchbare Logs, Alarmierung und Cluster-Autonomie als prüfbare Zusagen. Netzwerk- und Zustellvoraussetzungen werden ausdrücklich festgelegt.</p><a href="/observability/" hreflang="en">OK Observability (EN)</a></article>
<article class="ok-feature-card"><h3>Entwicklungsumgebungen</h3><p>Erproben Sie Kubernetes-native, KI-gestützte Entwicklung mit klaren Grenzen für Identität, Ressourcen, Konnektivität und Lebenszyklus.</p><a href="/developer-workspace/" hreflang="en">Developer Workspace (EN)</a></article>
<article class="ok-feature-card"><h3>Sicherheit und Vertrauen</h3><p>Trennen Sie Absicht, Autorisierung, Ausführung und Überprüfung. Die Wiederherstellung darf entzogene Befugnisse nicht erneut erteilen.</p><a href="/architecture/security-first/" hreflang="en">Security First (EN)</a></article>
</div>

## Kubernetes-Bereitstellungsmodelle

<div class="ok-features-grid ok-features-models">
<article class="ok-feature-model"><h3>BYOH</h3><p><strong>Bring Your Own Host</strong></p><p>Natives Kubernetes auf vorhandenen physischen oder virtuellen Hosts.</p></article>
<article class="ok-feature-model"><h3>vCluster</h3><p><strong>Virtual Kubernetes Clusters</strong></p><p>Virtuelle Control Planes auf gemeinsamer Infrastruktur.</p></article>
<article class="ok-feature-model"><h3>VNC</h3><p><strong>Virtual Nested Clusters</strong></p><p>Verschachtelte Kubernetes-Umgebungen mit eigenen Grenzen für Gastcluster.</p></article>
<article class="ok-feature-model"><h3>HCP</h3><p><strong>Hosted Control Planes</strong></p><p>Control Planes und Workload-Infrastruktur werden getrennt platziert.</p></article>
</div>

Die vier Architekturmodelle folgen gemeinsamen Prinzipien und erfordern jeweils eigene Validierung. Reife und Unterstützung unterscheiden sich je Modell. Mehr dazu in [Security First (EN)](/architecture/security-first/) und [Kubeception V2 (EN)](/kubeception-v2/).

## Was zeichnet OpenKubes aus?

| Prinzip | Bedeutung |
| --- | --- |
| Verträge vor Komponenten | Implementierungen austauschen, ohne die Plattformfunktion neu zu definieren. |
| Infrastruktursouveränität | Über Standort und Betrieb der Infrastruktur selbst entscheiden. |
| Native Kubernetes-APIs | Auf deklarative Ressourcen und etablierte Schnittstellen aufbauen. |
| Der gesamte Lebenszyklus | Auch Upgrades, Wiederherstellung, Außerbetriebnahme und Wiederverwendung berücksichtigen. |
| Autonomie innerhalb von Richtlinien | Agenten unterstützen und machen Vorschläge. Vertrauenswürdige Instanzen kontrollieren sensible Maßnahmen. |
| Nachweise statt Behauptungen | Betriebsergebnisse unabhängig von Erfolgsmeldungen überprüfen. |
| Open Source als Grundprinzip | Implementierung, Architekturentscheidungen und Validierung transparent dokumentieren. |

## Reifegrad und Validierung

Die Tabelle beschreibt den dokumentierten Umfang. Sie stellt keine Produktionszertifizierung oder allgemeine Kompatibilitätsmatrix dar. Die verlinkten Nachweise nennen die geprüften Versionen, Umgebungen und Grenzen.

| Funktion | Dokumentierter Reifegrad und Umfang |
| --- | --- |
| BYOH-Provisionierung | Provisionierung auf realen Hosts im Labor nachgewiesen. [Leitfaden (EN)](/docs/byoh/advanced-guide/) |
| Kubernetes-In-Place-Upgrade | Alpha. Ein durchgängiger Test in einem HA-Labor mit fünf Hosts. Keine Sicherheitsfreigabe für Produktion und keine Zusage unterbrechungsfreien Betriebs. [Validierung und Grenzen (EN)](/docs/byoh/advanced-guide/12-validation-limitations/) |
| OK CLI | Community-Vorschau v1.0.1 mit unsignierten Artefakten und einem vorbereiteten Management-Cluster als Voraussetzung. [Tutorial (EN)](/tutorials/ok-cli-v1.0.1-getting-started/) |
| OK Console | Entwicklung und Evaluierung. Lokaler Nachweis mit Testdaten. [Lokale Installation (EN)](/console/) |
| OK Observability | Vertragstests der Referenzimplementierung in dokumentierten Umgebungen. Netzwerkzustand und Zustellung der Alarme müssen unabhängig geprüft werden. [Vertrag (EN)](/observability/contract/) |
| Selbst betriebene KI-Dienste | Interne Nutzung und Integration. Agentenbefugnisse sind separat begrenzt. [OK AI (EN)](/ai/) |
| Developer Workspace | Begrenzte Referenznachweise auf kurzlebigen Clustern. Die Voraussetzungen für den Produktiveinsatz sind noch offen. [Validierung (EN)](/developer-workspace/status/) |
| Autonomer SRE-Betrieb | Forschung und Entwicklung. Eine allgemeine Freigabe für von Agenten ausgelöste HOTL-Maßnahmen in Produktion steht aus. [Agentic Operations (EN)](/ai/agentic-operations/) |
| Wechsel des Management-Clusters und Disaster Recovery | Architektur definiert. Ein durchgängiger Nachweis für dieses Szenario steht aus. [Blueprint (EN)](/architecture/capi/blueprint/) |
| Automatisierte Host-Wiederverwendung | In Entwicklung. Eine durchgängige Validierung des gesamten Lebenszyklus steht aus. [Lebenszyklus (EN)](/docs/byoh/advanced-guide/11-cluster-lifecycle/) |

## Offenes Ökosystem

<div class="ok-features-ecosystem">
<h3>Auf offenen Schnittstellen aufgebaut</h3>
<p>OpenKubes integriert etablierte Open-Source-Technologien über explizite Plattformverträge.</p>
<div class="ok-features-tech"><span>Kubernetes</span><span>Cluster API</span><span>OpenTofu</span><span>Crossplane</span><span>Cilium</span><span>Prometheus</span><span>Grafana</span><span>OpenSearch</span><span>OpenCode</span><span>Open WebUI</span><span>OpenClaw</span><span>kagent</span></div>
<p>Die Übersicht nennt ausgewählte Technologien aus Implementierungs- und Evaluierungsprofilen. Eine Nennung beinhaltet keine Support- oder Zertifizierungszusage.</p>
<a href="/open-universe/family/" hreflang="en">Open Universe und Technologieübersicht (EN)</a>
</div>

[Plattformarchitektur (EN)](/architecture/) · [BYOH Advanced Guide (EN)](/docs/byoh/advanced-guide/) · [CAPD lokal ausprobieren (EN)](/tutorials/capd-local-dev-environment/)
