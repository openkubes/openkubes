---
title: "Warum wir den OpenKubes BYOH Controller gebaut haben"
description: "Eine praktische Engineering-Geschichte darüber, bestehende Linux-Hosts in einen konsistenten Kubernetes-Lebenszyklus zu bringen – und warum die Lebenszyklussicherheit ebenso wichtig ist wie die Bereitstellung."
---

# Warum wir den OpenKubes BYOH Controller gebaut haben

<p class="ok-editorial-dates"><span>Veröffentlicht: <time datetime="2026-11-20">2026-11-20</time></span> <span class="ok-editorial-dates__separator" aria-hidden="true">·</span> <span>Zuletzt aktualisiert: <time datetime="2026-11-24">2026-11-24</time></span></p>

*Bare-Metal und virtuelle Infrastruktur in einen konsistenten Kubernetes Lebenszyklus zu bringen.*

![OpenKubes BYOH Controller Architektur](openkubes-byoh-controller-overview.svg)

Die Kubernetes-Infrastruktur beginnt und endet nicht mit Cloud-Instanzen. Viele Teams betreiben bereits eigene physische Server, private Infrastruktur und virtuelle Maschinen. Sie wollen die Vorteile von Kubernetes, ohne jede Arbeitsbelastung auf einen einzigen Infrastrukturservice verschieben zu müssen.

Das ist die Umgebung, die hinter unserer Arbeit am OpenKubes-maintained Bring Your Own Host (BYOH) Anbieter steckt.

Unser Ziel war es nicht, eine weitere Kubernetes-Distribution aufzubauen oder das Cluster API-Ökosystem zu ersetzen. Wir wollten bestehende Linux-Hosts zu erstklassigen Teilnehmern in einem deklarativen Kubernetes-Lebenszyklus machen – und darüber nachdenken, was mit diesen Hosts passiert, nachdem ein Cluster erstellt wurde.

## Beginnen Sie mit der Infrastruktur Menschen haben bereits

Cluster API (CAPI) bietet Kubernetes-Betreibern eine deklarative Möglichkeit, den Cluster-Lebenszyklus zu verwalten. Durch das Modell des Infrastrukturanbieters ist es möglich, diesen Lebenszyklus mit verschiedenen Infrastrukturumgebungen zu verbinden.

BYOH verfolgt einen nützlichen Ansatz: Der Linux-Host wird außerhalb von CAPI bereitgestellt, dann registriert, so dass CAPI seine Rolle als Kubernetes-Node verwalten kann. Diese Trennung zählt. Hardwarebeschaffung, Serverinstallation, Netzwerkdesign und Virtual Machine Provisioning können beim Infrastrukturteam verbleiben, während Kubernetes-Node-Lebenszyklus durch bekannte Kubernetes-APIs ausgedrückt wird.

OpenKubes unterhält eine nachgelagerte Gabel des BYOH-Anbieters und baut auf den bestehenden Arbeiten im Kubernetes-Ökosystem auf. Wir bewahren diese Grundlage auf, anstatt einen konkurrierenden Provisionsmotor zu schaffen.

Das Ergebnis ist eine praktische Brücke zwischen bereits vorhandener Infrastruktur und einem durchgängigen Kubernetes-Betriebsmodell.

## Die Provisionierung ist erst der Anfang

Das Erstellen eines Clusters ist ein sichtbarer Meilenstein. Der Betrieb im Laufe der Zeit ist die härtere, länger andauernde Verantwortung.

Hosts müssen registriert, vorbereitet und mit Kubernetes Maschinen assoziiert werden. Versionen ändern sich. Knoten benötigen Wartung. Und die Bedeutung eines Betriebs kann je nach Infrastruktur darunter variieren.

Für eine elastische Cloud-Umgebung kann der Austausch einer Maschine ein normaler und nützlicher Lebenszyklusbetrieb sein. Für einen dedizierten Bare-Metal-Server kann der Austausch ein ganz anderes Angebot sein: Die Hardware kann knapp, an eine bestimmte Arbeitsbelastung gebunden oder einfach nicht verfügbar sein, um nach Bedarf neu zu erstellen.

Diese Unterscheidung führte uns zu einer breiteren technischen Frage:

**Wie können wir den Lebenszyklus der Infrastruktur explizit, berechenbar und für die von ihnen betroffene Umwelt geeignet machen?**

Wir behandeln dies als ein Lebenszyklus-Design-Problem, nicht als einen Grund, das Kubernetes-Ökosystem aufzugeben.

## Aufbauen Sie auf CAPI, besitzen Sie die Lebenszyklusgrenzen

Der BYOH-Provider ist nach wie vor eine Implementierung des CAPI-Infrastrukturanbietermodells. CAPI koordiniert Cluster und Maschinenlebenszyklus weiterhin über seine APIs und Controller. Der BYOH-Provider verbindet diese Ressourcen mit bereits bereitgestellten Hosts, während hostseitige Komponenten an der Registrierung und Node Bootstrap teilnehmen.

OpenKubes konzentriert sich auf die Verträge rund um diese Integration: welche Übergänge erlaubt sind, welche Identität stabil bleiben muss und welche Beweise benötigt werden, bevor eine Operation als erfolgreich angesehen werden kann.

Aus diesem Grund unterscheiden wir auch ein Upgrade von einem Ersatz. Sie können beide zu einem Kubernetes-Knoten führen, der eine neuere Version betreibt, aber sie sind nicht der gleiche Infrastrukturbetrieb.

## Den Unterschied zwischen Upgrade und Austausch explizit machen

Für Umgebungen, in denen der vorhandene Host der Host bleiben muss, macht unsere vorgeschlagene `InPlaceOnly`-Lifecycle-Strategie diese Erwartung explizit. Ein Upgrade an Ort und Stelle muss die Identität der vorhandenen CAPI-Maschine und des dahinter liegenden physischen Hosts wahren. Eine Upgrade-Autorisierung darf nicht stillschweigend zur Berechtigung werden, eine Maschine zu erstellen oder zu löschen.

Für Umgebungen mit geeigneter elastischer Kapazität kann eine separate `RollingReplacement`-Strategie geeignet sein. In diesem Fall muss der Austausch über eine eigene Autorisierung und einen nachweislich zufriedenen Kapazitäts- und Bereitschaftsvertrag verfügen. Die Tatsache, dass ein Anbieter eine andere Maschine erstellen kann, ist allein nicht berechtigt, dies zu tun.

Diese Grenzen haben wir in zwei vorgeschlagenen Plattform-Architekturentscheidungen festgehalten:

- **ADR-Platform-047 — No-Replacement Protection and In-Place Upgrade Authorization** beschreibt Identitätsbindung, die Trennung von Upgrade- und Ersatzbehörde und die Sicherheitsanforderungen für die Zulassung.
- **ADR-Platform-048 — Infrastructure Lifecycle Strategies** beschreibt `InPlaceOnly` und `RollingReplacement`, einschließlich der unterschiedlichen Verfügbarkeitserwartungen für Control Planes und Arbeiter.

Diese ADRs sind vorgeschlagene Entscheidungen und eine architektonische Richtung – nicht die Behauptung, dass jede Durchsetzungs- und Ausführungskomponente bereits vollständig ist.

## Die Prinzipien in Ingenieurarbeit verwandeln

Das aktuelle BYOH Werk bringt mehrere Stücke zusammen:

- ein schreibgeschützter Upgrade-Planer, der die Identität von Clustern, die Gesundheit von CAPI, das Hostinventar, die Verfügbarkeit von Paketen und die Gesundheit von Workloads überprüft, bevor ein Betreiber eine Aktualisierung in Betracht zieht;
- eine anfängliche Richtlinie über die Nichtersetzung und einen Maschinenzulassungs-Handler, die darauf ausgelegt ist, bei geschütztem Anwendungsbereich nicht geschlossen zu werden;
- Regressionstests und Multi-Architektur-Bauabdeckung für den Anbieter und seinen Agenten;
- Runbooks, die die aktuelle E2E-Laborbasis und die Grenzen früherer Experimente explizit machen.

Die Unterscheidung zwischen Planung und Ausführung ist beabsichtigt. Ein erfolgreicher Preflight ist ein nützlicher Beweis, aber es ist kein Upgrade. Ebenso ist ein Zulassungs-Handler oder ein bebaubares Guard-Image nicht dasselbe wie eine vollständig eingesetzte, nicht durchführbare Produktionsdurchsetzungsgrenze.

Wir halten diese Reifegrenzen im Zuge der Weiterentwicklung der Umsetzung sichtbar.

## Ein Lebenszyklusmodell, unterschiedliche Infrastruktur

Längerfristig geht es darum, verschiedene Infrastrukturprofile zu unterstützen, ohne vorzugeben, dass sich alle Infrastrukturen gleich verhalten.

Bare Metal kann einen ersten Lebenszyklus an Ort und Stelle mit starker Identitätserhaltung erfordern. Cloud- und OpenStack-Umgebungen können kontrollierten Rollwechsel unterstützen, wenn die Anforderungen an Kapazität, Bereitschaft, Lagerung und Verfügbarkeit erfüllt sind. Virtuelle Maschinen können einen anderen nützlichen Hosttyp bereitstellen, während die Infrastruktur, die diese VMs erzeugt und betreibt, nach wie vor ein separates Anliegen ist.

Der Anbieter sollte den Infrastrukturvertrag, den er besitzt, miteinander in Einklang bringen. Die Lebenszyklusstrategie soll die Akzeptanz von Übergängen einschränken. Die Autorisierung sollte entscheiden, ob ein bestimmter Übergang zulässig ist.

Diese Trennung hält die Architektur verständlich, wenn sich Infrastrukturentscheidungen entwickeln.

## Was als nächstes kommt

Unser sofortiger Engineering Meilenstein ist die Validierung eines CAPI-managed, same-management-plane in-place upgrade auf realen BYOH-Hosts. Der Test muss mehr als eine neue Kubernetes-Version zeigen: CAPI gewünschten Zustand und die laufenden Knoten müssen zustimmen, die ursprüngliche Maschine und Host-Identitäten müssen intakt bleiben, und der Workflow darf nicht zurück zum Austausch fallen.

Dieser Beweis ist noch nicht abgeschlossen. Wir werden das Ergebnis veröffentlichen, wenn die Umsetzung und die Beweise es unterstützen.

Von dort aus können wir die Arbeit auf zusätzliche Lebenszyklusstrategien und Testmanagement-Cluster-Pivoting als separate Operation erweitern.

## Die größere Idee

Wir glauben, dass die Infrastrukturplattformen Teams entscheiden lassen sollten, wo Kubernetes läuft, ohne auf eine kohärente Art und Weise zu verwalten.

BYOH bietet OpenKubes eine Grundlage, um bestehende Linux-Hosts mit CAPI zu verbinden. Unsere Engineering-Arbeit fügt explizite Lebenszyklusgrenzen um diese Grundlage hinzu – so dass Bereitstellungen, Upgrades und Austausch als unterschiedliche Operationen mit klaren Erwartungen behandelt werden.

**Provisioning schafft Infrastruktur. Lifecycle Management macht es nachhaltig.**

Deshalb bauen wir auf dem Kubernetes-Ökosystem auf und übernehmen gleichzeitig den Besitz der Verträge, die Infrastruktur über Umgebungen hinweg vorhersehbar machen.

---

*Dieser Artikel beschreibt die aktuelle Engineering-Richtung ab November 2026. Der eingebaute Upgrade-Executor, der komplette Produktions Guard-Deployment und der Realhost-Upgrade-Proof bleiben in Arbeit. Der BYOH-Provider hängt nicht von einem bestimmten Infrastrukturanbieter ab: er läuft auf bloßem Metall, virtuellen Maschinen und unterstützten Clouds.*


**Dokumentationsaktualisierung:** Siehe [BYOH Advanced Guide](docs/byoh/advanced-guide/index.md) für die späteren laborvalidierten Aufrüstungsergebnisse und Restbeschränkungen.


*Engineering Follow-up:** [Bring Your Own Host. Behalten Sie Ihren eigenen Host.](/bring-your-own-host-keep-your-own-host/) dokumentiert das November 24 fünf-Host in-place Upgrade und seine Einschränkungen.
