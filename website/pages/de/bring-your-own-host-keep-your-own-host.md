---
title: "Bringen Sie Ihren eigenen Gastgeber. Behalten Sie Ihren eigenen Gastgeber."
description: "Vom Cluster API bis zum souveränen Kubernetes-Lebenszyklusmanagement: Native Inplace Hooks, der OpenKubes No-Replacement Guard und ein 5-Host E2E-Experiment."
---

# Bringen Sie Ihren eigenen Gastgeber. Behalten Sie Ihren eigenen Gastgeber.

<p class="ok-editorial-dates"><span>Veröffentlicht: <time datetime="2026-12-01">2026-12-01</time></span> <span class="ok-editorial-dates__separator" aria-hidden="true">·</span> <span>Zuletzt aktualisiert: <time datetime="2026-12-01">2026-12-01</time></span></p>

*Vom Cluster API zum Souveränen Kubernetes Lebenszyklusmanagement mit OpenKubes*

Kubernetes machte Anwendungen portabel. Cluster API machte Kubernetes Cluster deklarativ. Aber was passiert, wenn die Infrastruktur selbst nicht verfügbar ist?

In einer elastischen Cloud kann der Austausch einer virtuellen Maschine während eines Kubernetes-Upgrades eine sinnvolle Strategie sein. Eine industrielle Edge Site mit genau fünf Servern, ein souveränes Rechenzentrum mit strengen Betriebsgrenzen oder eine KI-Plattform mit knappen GPU-Hosts können unterschiedliche Anforderungen haben.

Aktualisieren Sie Kubernetes. Behalten Sie die Infrastruktur. Bewahren Sie die Identitäten. Genehmigen Sie niemals implizit eine destruktive Operation.

Dieser Artikel folgt [Why We Built the OpenKubes BYOH Controller](/openkubes-byoh-controller/) with a concrete engineering result: Am November haben wir 24, 2026, einen Fünf-Host-Cluster mit nativen CAPI Haken und unseren zusätzlichen Sicherheits- und Ausführungskomponenten aufgerüstet.

## 1. Was ist Cluster API?

[Cluster API](https://cluster-api.sigs.k8s.io/) (CAPI) wendet Kubernetes-ähnliche deklarative APIs und Controllerabgleich auf den Kubernetes Cluster-Lebenszyklus selbst an. Operatoren beschreiben gewünschte Topologie, Kubernetes-Versionen und Infrastrukturkonfiguration; Controller arbeiten in diesem Zustand.

Ein Management-Cluster führt die Controller aus und speichert den gewünschten Zustand. Ein Workload-Cluster führt Anwendungen aus. Infrastrukturanbieter implementieren infrastrukturspezifische Operationen; Bootstrap-Anbieter liefern die Konfiguration, die für die Initialisierung oder Verbindung von Knoten benötigt wird.

| Ressourcen | Verantwortung |
| --- | --- |
| Cluster | Stellt einen verwalteten Cluster dar |
| KubeadmControlPlane | Verwaltet eine Kubeadm-basierte Control Plane |
| MachineDeployment | Verwaltet Worker-Machines und Rollouts durch MachineSets |
| MachineSet | Aufrechterhaltung von Maschinen für eine Vorlagenrevision |
| Maschine | Stellt einen individuellen Kubernetes Maschinenlebenszyklus dar |
| Infrastrukturmaschine | Anbieterspezifische Infrastrukturdarstellung |
| Bootstrap-Konfiguration | Supplies node initialisierung oder join-Konfiguration |

[![Management-Cluster, CAPI-Controller, Infrastruktur- und Bootstrap-Anbieter und Workload-Cluster](bring-your-own-host-keep-your-own-host-capi.svg)](bring-your-own-host-keep-your-own-host-capi.svg)

[Open-Diagramm in voller Größe](bring-your-own-host-keep-your-own-host-capi.svg)


Zu den Anbietern gehören CAPD für Docker-basierte Entwicklung, CAPA für AWS, CAPZ für Azure, CAPV für vSphere, CAPK für KubeVirt und CAPM3 für Metal3. BYOH verbindet bestehende Linux-Hosts. Siehe unser [CAPD Tutorial](/tutorials/capd-local-dev-environment/) und [Kubernetes Anywhere](/openkubes-blog-post/) für verwandte Einführungen.

## 2. Unveränderliche Infrastruktur trifft auf feste Infrastruktur

Traditionelle CAPI Rollouts können veraltete Maschinen durch neue ersetzen. Dies ist nützlich für eine erfrischende Infrastruktur und die Reduzierung der Konfigurationsdrift. Es ist nicht unbedingt geeignet für einen endlichen Pool von bereits bereitgestellten Hosts.

Eine neue Maschine erzeugt keinen magischen neuen physischen Server. Selbst bei Ersatzhostern kann der Austausch Reset und Reprovisionierung auslösen, anstatt die bestehende Kubernetes-Installation zu aktualisieren.

[![Machine-Ersatz ändert die Maschine UID; an Ort und Stelle Update bewahrt die ursprüngliche Maschine UID](bring-your-own-host-keep-your-own-host-replacement.svg)](bring-your-own-host-keep-your-own-host-replacement.svg)

[Open-Diagramm in voller Größe](bring-your-own-host-keep-your-own-host-replacement.svg)


Die Frage ist nicht, ob eine unveränderliche Infrastruktur gut oder schlecht ist, sondern ob ein Ersatz für die Umwelt angemessen und zulässig ist.

## 3. BYOH: Entkopplung der Infrastruktur von Kubernetes

Der [OpenKubes BYOH-Anbieter](https://github.com/openkubes/ok-baremetal-byoh) ist eine nachgelagerte Gabelung des Projekts superbrothers BYOH, selbst abgeleitet von VMware Tanzu BYOH. Wir bewahren die Vorgeschichte, Attribution und Lizenzierung.

Hosts werden unabhängig von Cluster API bereitgestellt. Ein Hostagent registriert einen Linux-Host als ByoHost-Ressource im Management-Cluster. Eine ByoMachine assoziiert einen verfügbaren Host mit der CAPI Maschine, und der Agent installiert die Kubernetes Komponenten und bootet den Knoten.

Die zugrunde liegende Infrastruktur existiert bereits, ob physisch oder virtuell. Kubernetes Provisioning und Infrastructure Provisioning sind separate Operationen. Der Anbieter ist nicht abhängig von der Infrastruktur-Dienst verwendet, um die Hosts zu erstellen.

## 4. Native in-place updates und Rollout Budgets

CAPI führte in v1.12 native an Ort und Stelle Update-Erweiterungspunkte ein. Unser aufgezeichnetes Experiment benutzte CAPI v1.14.4 mit dem Runtime SDK und InPlaceUpdates Feature Gates, die ggf. aktiviert sind.

| Einheimischer Haken | Zweck |
| --- | --- |
| Kann die Maschine aktualisieren | Beurteilen Sie Maschine in-place Förderfähigkeit |
| Kann MachineSet aktualisieren | Bewertung der Berechtigung für von MachineSet verwaltete Updates |
| AktualisierungMachine | Die Aktualisierung und Fertigstellung der Erweiterung koordinieren |

CAPI koordiniert Abstimmungs- und Rollout-Entscheidungen. Diese Erweiterungspunkte implementieren selbst keine Hostpaket-Upgrades, eine hostspezifische Autorisierung oder eine No-Replacement-Eintrittsgrenze.

MachineDeployment Rolling updates expose maxSurge (extra Maschinenkapazität) und maxUnavailable (erlaubte Nichtverfügbarkeit im Vergleich zu gewünschten Repliken). KubeadmControlPlane hat eine eigene Rolling-Update-Strategie mit maxSurge und steuerungs-plane-spezifischen Kontrollen; es zeigt nicht die gleiche maxUnavailable Einstellung.

Ein konzeptuelles Rollout-Fixed-Capacity Worker-Fragment ist:

```yaml
rollingUpdate:
  maxSurge: 0
  maxUnavailable: 1
```

Dies ist ein illustratives Fragment, nicht eine Behauptung über die genaue MaschineBereitstellung manifestiert im Experiment. Die dokumentierte Control Planeskonfiguration hat maxSurge auf Null gesetzt. Ob ein Rollout weitergehen kann, hängt von der Eignung, Verfügbarkeitsrechnung und den Gesundheitsbedingungen ab.

**Zero surge bedeutet nicht Null-Ersatz.** Ein Controller kann immer noch versuchen, Löschen und anschließende Erstellung. Auch eine Maschinenverfügbarkeit Budget garantieren Workload Verfügbarkeit: Replikate, PodDisruptionBudgets, Ressourcen, Speicher und Netzwerkabhängigkeiten Materie.

Siehe die [upstream an Ort und Stelle Update-Dokumentation](https://cluster-api.sigs.k8s.io/tasks/experimental-features/runtime-sdk/implement-in-place-update-hooks.html).

## 5. Sollzustandsabgleich ist keine Genehmigung

Wenn eine Erweiterung einen Übergang an Ort und Stelle ablehnt, kann ein Ersatzfallback eine gültige Wahl für einen Allzweck-Versöhner sein. In einer geschützten Fixed-Host-Umgebung kann er die Absicht des Betreibers verletzen.

Eine Autorisierung zum Upgrade von Kubernetes darf nicht stillschweigend autorisieren Maschinenlöschung, Host-Reset, Neuzuweisung, Topologie-Änderung oder -Ersatz.

Unsere vorgeschlagene [BYOH No-Replacement Safety Contract](https://github.com/openkubes/ok-baremetal-byoh/blob/main/docs/adr/ADR-001-byoh-no-replacement-safety.md) macht diese Grenzen explizit. Es erfordert die ursprüngliche Maschine, Infrastruktur Maschine, Host-Identität und erwartete Topologie erhalten bleiben, oder der Betrieb zu stoppen.

## 6. Was OpenKubes hinzugefügt hat

Das sind Engineering-Komponenten, nicht nur die CAPI-Konfiguration.

[![Das OpenKubes BYOH Lebenszyklusarchitektur: vorgelagerte CAPI, unabhängige Zulassungssicherheit, OpenKubes-Erweiterungen, bestehende Hosts und Evidence](bring-your-own-host-keep-your-own-host-architecture.svg)](bring-your-own-host-keep-your-own-host-architecture.svg)

[Open-Diagramm in voller Größe](bring-your-own-host-keep-your-own-host-architecture.svg)

*Conceptual Overview: Der Guard erzwungen geschützte API-Mutationen unabhängig von der Runtime Extension, nicht als sequentieller Ausführungsschritt. Blau identifiziert vorgelagertes CAPI, grün erkennt OpenKubes Engineering und Bernstein identifiziert die unabhängige Sicherheitsgrenze.*

| Upstream-Stiftung | Zusätzliche OpenKubes Implementierung |
| --- | --- |
| CAPI-Abgleich | Expliziter Vertrag über die Sicherheit des Lebenszyklus |
| Laufzeit-SDK-Haken | BYOH-spezifische Verlängerung der Laufzeit |
| Aufnahme von Kubernetes | Unabhängiger No-Replacement Guard |
| Kubernetes RBAC | Umfangreiche, zeitgebundene Upgrade-Zuschüsse und unterschiedliche Serviceidentitäten |
| Rollout-Koordinierung | Per-host Genehmigung und Gesundheit Tore |
| BYOH-Agent | Checkpoint-basierte Host-Upgrade-Executor |
| Paketinfrastruktur | Verzinkte Paketschlösser und Kontrollsummenverifizierung |
| Aussöhnung und Retries | Kontrollierte Vorwärtsrückgewinnung und anhaltender Betriebszustand |
| Kubernetes-Status | Unabhängiger Host, Knoten, Identitäts- und Konnektivitätsverifizierung |
| Protokolle und Ereignisse | Strukturierte Evidenz- und Artefaktprovenienzwerkzeuge |

### Unabhängige Zulassungsermächtigung

Der [No-Replacement Guard](https://github.com/openkubes/ok-baremetal-byoh/tree/main/internal/safety/noreplacement) wertet geschützte API Mutationen unabhängig von der Runtime Extension aus. Der geschützte Geltungsbereich nutzt den Namensraumschutz und eine vertrauenswürdige Registry, die an Clusteridentität gebunden ist.

Es lehnt unbefugte Maschinenerstellung und -löschung, relevante identitätsverändernde Übergänge und Änderungen der nicht autorisierten Controller-Intention ab. Es überprüft auch relevante BYOH-Übergänge. Ein Versions-Upgrade ist nicht berechtigt, eine geschützte Maschine zu skalieren oder zu ersetzen.

[![Unabhängige Kubernetes API-Eingangsgrenze, die Ersatz abweist und autorisierte Übergänge erlaubt](bring-your-own-host-keep-your-own-host-guard.svg)](bring-your-own-host-keep-your-own-host-guard.svg)

[Open-Diagramm in voller Größe](bring-your-own-host-keep-your-own-host-guard.svg)


Die Wache ist kein universeller Host-Sicherheitsmechanismus. Privilegierter administrativer Bypass, direkter Host-Zugang und externe Infrastrukturkontrollflugzeuge erfordern separate Schutzsysteme.

### Explizite Upgrade-Zuschüsse

Unser Grant-Modell bindet eine Änderung an die KubeadmControlPlane oder MachineDeployment UID, die genauen Quell- und Zielversionen sowie ein begrenztes Autorisierungsfenster. Im historischen Workflow wurden separate Genehmigungs- und Initiator-ServiceAccounts und explizite Per-Host-Freigabe verwendet. Der gleiche Mensch hat beide Serviceidentitäten im Labor betrieben; dies ist kein Beweis für die Zwei-Personen-Zulassung.

### BYOH Verlängerung der Laufzeit

Unsere [Runtime Extension](https://github.com/openkubes/ok-baremetal-byoh/tree/main/internal/inplace/extension) verarbeitet unterstützte, nur versionsgebundene Übergänge mit einem gepinnten Paketziel. Es löst Live Machine-, ByoMachine- und ByoHost-Beziehungen auf, überprüft, ob ein anderer Host aktualisiert wird, wartet auf Host-Freigabe und verschiebt die Mitarbeiter, bis das Control Plane das Ziel erreicht.

Die Erweiterung entleert Knoten mit Kubernetes Räumungsmechanismen unter Beachtung von PodDisruptionBudgets und fordert dann den Hostbetrieb über ByoHost auf. Sie überprüft unabhängig die beobachtete Version des Node, bevor sie Erfolg meldet.

Die ursprüngliche Concurrency-Kontrolle war keine Atomsperre. Explizite one-at-a-time-Bediener-Zulassung war das verbindliche Progressionstor im Experiment.

### Checkpoint-basierter Host-Executor

Der [Host Upgrade Executor](https://github.com/openkubes/ok-baremetal-byoh/tree/main/agent/inplaceupgrade) erhält eine Anfrage über ByoHost.spec.inPlaceUpgrade und berichtet über ByoHost.status.inPlaceUpgrade.

Es überprüft die Voraussetzungen und das Schlüsselmaterial des Repositorys, lädt angeheftete Pakete herunter und prüft SHA-256-Werte, aktualisiert kubeadm, führt den entsprechenden Kubeadm-Upgrade-Betrieb aus, aktualisiert kubelet und kubectl und überprüft Host und Knoten. Die erste Control Plane verwendet kubeadm-Upgrade; nachfolgende Control Planes und Arbeiter verwenden kubeadm-Upgrade-Node. Der Executor ruft während des Upgrades keinen kubeadm-Reset auf.

[![Native Hooks, OpenKubes-Zulassungs- und Genehmigungstore, Laufzeitverlängerung, ByoHost-Anfrage, Host-Executor und Verifikation](bring-your-own-host-keep-your-own-host-execution.svg)](bring-your-own-host-keep-your-own-host-execution.svg)

[Open-Diagramm in voller Größe](bring-your-own-host-keep-your-own-host-execution.svg)


### Kontrolle der Rückgewinnung nach vorn

Persistente Checkpoints binden abgeschlossene Schritte an die Maschinenidentität, Version und Rolle. Kritische Paket- und Kubeadm-Operationen laufen in transienten systemd-Einheiten, die zum Überleben von Agent-Neustarts entwickelt wurden. Eine Wartezeit bedeutet nicht, dass der zugrunde liegende Host-Prozess gestoppt wird.

Fehlerhafte Operationen werden diagnostiziert und nach vorne zurückgewonnen, wobei bei Bedarf separat autorisierte Versuche durchgeführt werden. Wir versprechen keine Herabstufung von Kubernetes an Ort und Stelle. Disaster Recovery aus einem etcd Snapshot ist eine separate Operation.

## 7. Fünf Hosts, Nullersatz.

Am November 24, 2026, führte unser isolierter Scaleway E2E Cluster ein CAPI-getriebenes Kubernetes-Upgrade von v1.36.6 auf v1.37.2 durch. Der Cluster bestand aus drei gestapelten Control Planes und zwei Workern auf bestehenden Hosts. <!-- provider-neutrality: allow (historical E2E lab evidence) -->

Die eigentliche Sequenz war Control Plane 1, Control Plane 3, Control Plane 2, Worker 1, Worker 2. Jeder Host wurde vor dem nächsten genehmigt und verifiziert.

| Beobachtete Metrik | Ergebnis |
| --- | --- |
| Hosts aktualisiert | 5 / 5 |
| Zusätzliche Hosts | 0 |
| Maschine, ByoMachine, ByoHost, Knotenersatz | 0 |
| Ursprüngliche UIDs der Ressource | 20 / 20 erhalten |
| etcd-Mitgliederidentitäten | 3 / 3 erhalten |
| Connectivity und NetworkPolicy überprüft | 70 / 70 |
| Endgültige Kubernetes Version | v1.37.2 |

Das [public E2E Protokoll](https://github.com/openkubes/ok-baremetal-byoh/blob/main/docs/scaleway-kubeadm-e2e/inplace-upgrade-testprotocol.md) zeichnet Komponentenrevisionen, Beweise, Abweichungen und Einschränkungen auf. <!-- provider-neutrality: allow (historical E2E lab evidence) -->

## 8. Der 54-Minute-Sicherheitstest, den wir nicht geplant haben

Während des Worker Rollouts verursachte ein Erweiterungsfehler, dass CanUpdateMachineSet den Übergang ablehnte. CAPI versuchte eine vorhandene Worker Machine zu ersetzen. Von 17:08:51 UTC zu 18:02:26 UTC lehnte der Wächter die aufgezeichneten DELETE-Versuche ab.

[![Observierte 54-Minute Ersatz-Denial Fenster und endgültige Identitätserhaltung Ergebnisse](bring-your-own-host-keep-your-own-host-evidence.svg)](bring-your-own-host-keep-your-own-host-evidence.svg)

[Open-Diagramm in voller Größe](bring-your-own-host-keep-your-own-host-evidence.svg)


Die unabhängige Sicherheitsgrenze hielt, obwohl die Erweiterung eine falsche Entscheidung über die Berechtigung traf. Wir korrigierten die Erweiterung, adressierten einen Schutzfehler, der legitime MachineSet-bezogene Metadatenänderungen betrifft, und schlossen den autorisierten Betrieb ab.

Dieser Vorfall zeigt, warum die Wache unabhängig vom Update-Mechanismus ist. Ein blockierter Ersatz ist ein erfolgreicher Sicherheitsnachweis, nicht von selbst ein erfolgreiches Upgrade.

**Aussöhnung ist keine Genehmigung.**

## 9. Verifizierung: Ready reicht nicht aus

Ein Ersatz-Rollout kann auch einen gesunden Cluster erzeugen. Ready beweist nicht, dass die ursprüngliche Infrastruktur und Identitäten überlebt haben.

Unsere Verifikations-Tooling zeichnet vor und nach Maschine, ByoMachine, ByoHost und Knoten UIDs; beobachtete Versionen; etcd Gesundheit und Mitglieder-IDs; Bereitschaft Sonden; Konnektivität und NetworkPolicy Ergebnisse; Zulassung Denials; Protokolle; Paket Prüfsummen und Artefakt Herkunft.

Das Experiment zeichnete unabhängig wieder aufgebaute Artefakte im Vergleich zu Byte mit ihren veröffentlichten Gegenstücken auf, aber die Artefakte wurden nicht unterzeichnet. Das Protokoll identifiziert auch Lücken in der Pro-Kommand-Provenienz. Beweise müssen unterscheiden, was beobachtet wurde von dem, was abgeleitet wurde.

## 10. Jenseits von Upgrades: ein souveräner Host-Lebenszyklus

[![Registrierung, Bereitstellung, Betrieb, autorisiertes Upgrade, separates Reset und Bereinigung und Host-Wiederverwendung](bring-your-own-host-keep-your-own-host-lifecycle.svg)](bring-your-own-host-keep-your-own-host-lifecycle.svg)

[Open-Diagramm in voller Größe](bring-your-own-host-keep-your-own-host-lifecycle.svg)


Unser breiteres Engineering umfasst Container-Laufzeit-Upgrades, native BYOH-Reset, Netzwerk- und Laufzeitreinigung, Host-Wiederverwendung, Reprovisionierung, Stilllegung und reproduzierbare Artefaktlieferung. Jeder Betrieb hat seinen eigenen Qualifikationsspielraum.

In-place upgrade bewahrt Kubernetes-Identitäten. Explizite Reset- und Reprovisionierung kann diese Identitäten legitim ändern, während der Infrastrukturhost beibehalten wird. Ein Upgrade-Zuschuss gewährt keine stillschweigende Stilllegungsbehörde.

## 11. Was wir bewiesen haben — und was wir nicht haben

Das historische Experiment zeigt ein erfolgreiches Fünf-Host-Upgrade mit allen zwanzig Ressourcen UIDs erhalten und beobachtet Ersatzversuche verweigert. Vier Produktfehler wurden während des Laufs korrigiert, so dass das Ergebnis für die dokumentierten Komponentenrevisionen gilt, nicht nur für den Starteinsatz.

Das Protokoll zeichnet 13 fehlgeschlagene API Bereitschaftssonden auf, 11 während der Control-Plane-Upgrades. Wir behaupten keinen unterbrechungsfreien Betrieb. Die ursprüngliche Sicherheitsüberprüfung war NO-GO für die Produktion, einschließlich verzögerter atomarer Serialisierung, Autorisierungswiedergabe und Zulassungsverhärtung. Das Labor verwendet eine ausdrücklich genehmigte Cilium-Vorabfreigabe. Eine Wiederherstellung in den laufenden Cluster und der Schutzausfallbohrer wurden in diesem Lauf nicht ausgeübt.

Die breitere GA-Qualifikation ist getrennt. Dieser Artikel behauptet nicht, dass später Release-Kandidaten ihre Aufnahmetore überschritten haben.

## 12. Souveränität durch Verträge

Cluster API liefert deklarative Sollzustandsabgleich. BYOH trennt die Bereitstellung von Kubernetes von der Bereitstellung von Infrastruktur. OpenKubes fügt explizite Autorisierung, unabhängigen Zulassungsschutz, kontrollierte Host-Ausführung, Wiederherstellung und Beweise hinzu.

Wir haben Cluster API nicht neu erfunden. Wir haben es dort erweitert, wo die Anforderungen an bestehende, endliche, unabhängig verwaltete Infrastruktur zusätzliche Fähigkeiten erforderten.

**Bringen Sie Ihren eigenen Host. Halten Sie Ihren eigenen Host. Upgrade Ihrer eigenen Host.**

Ihre Infrastruktur, Ihr Lebenszyklus, Ihre Regeln.

## Untersuchung der Umsetzung

- [OpenKubes BYOH Quelle](https://github.com/openkubes/ok-baremetal-byoh)
- [In-Place-Upgrade-Runbook](https://github.com/openkubes/ok-baremetal-byoh/blob/main/docs/inplace-upgrade.md)
- [Ausgeführter Rollout-Plan](https://github.com/openkubes/ok-baremetal-byoh/blob/main/docs/scaleway-kubeadm-e2e/inplace-upgrade-ha1-rollout.md) <!-- provider-neutrality: allow (historical E2E lab evidence) -->
- [E2E Prüfprotokoll](https://github.com/openkubes/ok-baremetal-byoh/blob/main/docs/scaleway-kubeadm-e2e/inplace-upgrade-testprotocol.md) <!-- provider-neutrality: allow (historical E2E lab evidence) -->
- [BYOH Advanced Guide](/docs/byoh/advanced-guide/)
- [Der Vertrag ist der Guardrail](/the-contract-is-the-guardrail-blog-post/)
- [Der Souveräne Kubernetes Stack](/architecture/series/sovereign-kubernetes-stack/)
