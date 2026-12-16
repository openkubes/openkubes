---
description: "Entdecken Sie die providerneutrale OpenKubes Kubernetes Lebenszyklus-Architektur, native Cluster API Sollzustandsabgleich, BYOH, explizite Autorität und Beweise."
---

# OpenKubes Lifecycle Engine

<div class="ok-features-hero">
<p class="ok-features-kicker">ERSTE VERTRÄGE · BEWERBSBEKÄMPFUNG · MENSCHLICHE KONTROLLE</p>
<h2>Ein Motor. Mehrere Schnittstellen. Jede Infrastruktur.</h2>
<p>Aufbau, Betrieb und Weiterentwicklung von Kubernetes-Clustern über kompatible Infrastruktur hinweg – mit deklarativen Verträgen, expliziter Autorität und nachprüfbaren Lebenszyklusoperationen.</p>
<p><strong>Ihre Infrastruktur, Ihre Kontrolle, ein Lebenszyklusmotor.</strong></p>
<div class="ok-features-actions"><a class="ok-features-primary" href="#one-engine-clear-responsibilities">Entdecken Sie die Architektur ↓</a><a href="https://github.com/openkubes/ok-lab">Ansicht auf GitHub</a></div>
</div>

!!! Hinweis "Architektur-Vorschau"
    Diese Seite beschreibt die Ziel-Konsolidierte Lebenszyklusarchitektur, nicht eine Release-Qualifikation oder eine allgemeine Verfügbarkeitserklärung. Der native Make-basierte Multicluster-Workflow bietet seine funktionale Grundlage. Die konsolidierte CLI und signierte Laufzeit erfordern eine eigene Freigabeakzeptanz. Die Verfügbarkeit hängt von der qualifizierten Freigabe und den dokumentierten Betriebsbedingungen ab.

## Kubernetes Lebenszyklus. Reimagiert.

Der Betrieb von Kubernetes über verschiedene Infrastrukturumgebungen hinweg sollte nicht für jeden Anbieter eine separate Lebenszyklus-Engine erfordern. OpenKubes trennt die Bereitstellung der Infrastruktur vom Lebenszyklusmanagement von Kubernetes und kombiniert etablierte Open-Source-Komponenten hinter konsistenten, nachprüfbaren Verträgen.

**Ein Befehl. Ein Plan. Eine Bestätigung** ist die Zielerfahrung für einen autorisierten Lebenszyklusbetrieb, ohne administrative Zuschüsse oder Sicherheitsgrenzen zu umgehen.

## Ein Motor. Klare Verantwortungen.

[![Target-Architektur: OK CLI Dispatches zu OKLab; native CAPI und BYOH versöhnen Clusterressourcen und Hosts; Guard und RBAC durchsetzen Schutz; unabhängige Auditsammlung behält API Beweise. Zukünftige Schnittstellen sind separate Qualifikationsziele.](01-architecture-overview.svg)](01-architecture-overview.svg)

*Ziel-Architektur. Wählen Sie das Diagramm für die volle Größe SVG.*

| Bauteil | Verantwortung |
| --- | --- |
| OK CLI | Bedienerschnittstelle, Versand, Status und Protokolle; keine konkurrierende Lebenszykluszustandsmaschine. |
| OKLab | Canonical Lifecycle Koordination, Validierung, Pläne, Workspace-Bindungen, Ausführung und Beweise. |
| Cluster API (CAPI) | Native kontinuierliche Abstimmung der Cluster-Ressourcen. |
| BYOH | Integration von bestehenden kompatiblen Linux-Hosts. |
| Nicht-Ersatzschutz | Durchsetzung geschützter Lebenszyklusvorschriften, einschließlich der Verhinderung unbefugten Ersatzes. |
| Audit-Beobachter / Sammler | Unabhängige Off-host API-Audit-Retention, die durch den derzeit unterzeichneten Freigabevertrag gefordert wird; nicht der primäre Durchsetzungsmechanismus. |
| Infrastrukturbetreiber | Optionales anbieterspezifisches Maschinen-, Netzwerk- und Infrastruktur-Staatsmanagement außerhalb von OKLab. |

## Von der Absichtserklärung bis zur Verifizierten Operation

Das Ziel konsolidierten Workload-Betrieb validiert deklarative Absicht, überprüft Host-Inventar, pinned Management-Identität und explizite Behörde, bevor der persönliche Betreiber die Genehmigung eines gebundenen Plans.

[![Neun Lebenszyklusstufen: Intent lesen, validieren, genehmigt gebundenen Plan, Bootstrap Scoped Berechtigungen, Reserve-Hosts, registrieren über BYOH, native CAPI Ressourcen anwenden, Guard registrieren, verifizieren und Beweise zurückhalten.](02-lifecycle-flow.svg)](02-lifecycle-flow.svg)

*Eine genehmigte Operation folgt einem überprüften Plan. Ein vorheriger Administrator-Zuschuss bleibt bei Bedarf erforderlich.*

Verifizierte No-Op-Operationen erfordern keine zusätzliche Bestätigung. Diskrepanzen stoppen den Workflow, anstatt abgeschlossene Operationen leise zu wiederholen.

## Sicherheit ohne Abkürzungen

Verwaltungsbehörde und Workload-Operationen nutzen separate private Workspaces. Management verfügt über die Management-Identität, Host-Inventar und Reservation Behörde. Jede Workload hält seine eigene Absicht, Inventar, Autorisierung verbindlich und Lebenszyklus Einnahmen.

[![Separate Verwaltung und Workload A- und B-Workspaces liefern explizite Autorisierung und Live-State-Verifikation; jede Workload hat ihre eigene Identität und Beweise.](03-state-identity-isolation.svg)](03-state-identity-isolation.svg)

**Verifizierte Identität:** Das Eigentum wird gegen den Live-Zustand geprüft und aufgezeichnet, nicht ausschließlich aus Namen oder lokalen Dateien abgeleitet. Eine neue Generation unter demselben Workload-Namen benötigt eine neue Cluster-Identität und bewahrt historische Beweise.

**Geschützter Lebenszyklus:** Wache, scoped Kubernetes RBAC und Lebenszykluskontrollen durchsetzen den Schutz. Unabhängige Audit-Sammlung liefert Beweise, anstatt die Durchsetzung zu ersetzen.

## Ihre Infrastruktur, Ihre Wahl.

Cloud, virtualisierte Infrastruktur und Bare Metal liefern kompatible Linux-Hosts. Die Lifecycle-Engine verbraucht den Hostvertrag, nicht die zugrunde liegende Providerimplementierung.

[![Cloud, Virtualisierung und blanke Metallversorgung kompatible Hosts durch ein überprüftes Inventar und verifizierte Identitäten, Konnektivität und HTTPS Endpunkte. Infrastrukturinformationen und Bereitstellung Zustand bleiben außerhalb des Lebenszyklus-Engine.](04-infrastructure-independence.svg)](04-infrastructure-independence.svg)

Infrastrukturvorbereitung kann bereits bestehende Automatisierung oder anbieterspezifisches Tooling nutzen. Infrastrukturnachweise, Bereitstellung von Zustand und Infrastrukturausriss verbleiben beim Infrastrukturbetreiber.

**Portabilitätsziel:** die gleiche CLI, Triebwerk und signierte Laufzeit über kompatible Umgebungen, vorbehaltlich der Qualifikation auf jedem anwendbaren Infrastrukturprofil.

## Ein Lebenszyklus, der sich entwickeln soll

Die Zielverteilung kombiniert die OKLab-Engine, Pinned-Abhängigkeiten und Go CLI zu einer verifizierten signierten Laufzeit, die über den Universal Installer bereitgestellt wird.

Das Zielfähigkeitsmodell umfasst Management- und Workload-Installation, Multicluster-Betrieb, geschützter Betrieb, verifizierte Idempotenz, unterstützte Unterbrechung und Wiedereintritt, unabhängige Clusterabrisse und Host-Wiederverwendung. Scaling, HA, geschützte Inplace-Upgrades und kontrollierte Freigabeübergänge erfordern ihre jeweiligen Qualifikationsnachweise.

Die Qualifikation basiert auf nativen Regressionstests, verifizierten signierten Artefakten und End-to-End-Ausführung auf realer Infrastruktur. Jeder Annahmelauf verwendet einen unveränderlichen Release-Verdau und eine verifizierte saubere Basislinie. Multicluster-Akzeptierung zeigt Isolation, Schutz, Wiederholbarkeit und einen sauberen Endzustand innerhalb seines getesteten Umfangs. Dedizierte Qualifizierung umfasst HA, Upgrades und Freigabeübergänge; Portabilität muss über Infrastrukturtypen hinweg nachgewiesen werden.

## Ein Motor, mehrere Schnittstellen.

Die OK CLI ist die Bedienerschnittstelle in der zielkonsolidierten Architektur. Die langfristige Schnittstellenstrategie erweitert die gleichen Lebenszyklusverträge auf OpenKubes Console, Kubernautic und autorisierte AI-Agenten. Dies sind zukünftige Integrationsziele, nicht Ansprüche des derzeit implementierten Lifecycle Access.

## Für Plattform-Teams gebaut

<div class="ok-features-grid">
<article class="ok-feature-card"><h3>Plattform-Ingenieure</h3><p>Ein durchgängiges Lebenszyklusmodell über kompatible Infrastruktur hinweg mit weniger anbieterspezifischer Komplexität des Lebenszyklus.</p></article>
<article class="ok-feature-card"><h3>Betreiber &amp; SREs</h3><p>Explizite Ausführungspläne, verifizierter Zustand, kontrollierte Operationen und nachvollziehbare Beweise.</p></article>
<article class="ok-feature-card"><h3>Infrastrukturbetreiber</h3><p>Klare Trennung zwischen Infrastrukturbereitstellung und Kubernetes-Lebenszyklusmanagement.</p></article>
<article class="ok-feature-card"><h3>Unternehmen</h3><p>Infrastruktureigentum und -übertragbarkeit, mit expliziten Sicherheitsgrenzen und nachvollziehbaren operativen Entscheidungen.</p></article>
</div>

## Open Source. Offene Architektur. Offene Infrastruktur.

**Own die Verträge, nicht die Komponenten.**

**Weniger Code. Gleiche Sicherheit. Besseres Produkt.**

[Erkunden Sie die Architektur](../../architecture/index.md) · [Lesen Sie den BYOH Advanced Guide](../../docs/byoh/advanced-guide/index.md) · [Erkunden Sie OKLab auf GitHub](https://github.com/openkubes/ok-lab) · [Join the Community](../../community/index.md)

- Wir tun es.
