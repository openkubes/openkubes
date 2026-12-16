# Die immortale Plattform – Selbstheilende digitale Infrastruktur mit OpenKubes aufbauen

<p class="ok-editorial-dates"><span>Veröffentlicht: <time datetime="2026-07-01">2026-07-01</time></span> <span class="ok-editorial-dates__separator" aria-hidden="true">·</span> <span>Zuletzt aktualisiert: <time datetime="2026-11-27">2026-11-27</time></span></p>

*Von Arash Kaffamanesh · Clouds Sky GmbH & Kubernauts GmbH*

---

Es gibt eine Frage, die jeden Plattform-Ingenieur nachts wach hält.

Nicht "wird meine Anwendung Absturz?" — das wird erwartet, und Kubernetes behandelt es gut.

Die tiefere Frage ist: **"Was passiert, wenn die Infrastruktur, die Kubernetes betreibt, fehlschlägt?"**

Der Server fängt Feuer. Das Rechenzentrum verliert Strom. Ein fehlerhaftes Update nimmt den Management-Cluster auf. Die Netzwerkkarte stirbt um 3 Uhr an einem Freitag.

In den meisten Organisationen ist die Antwort dieselbe: Jemand wird angepiepst. Jemand fährt zum Rechenzentrum. Jemand verbringt Stunden damit, wieder aufzubauen, was vorher dort war.

Wir glauben, dass diese Antwort nicht mehr gut genug ist.

---

## Was wäre, wenn die Plattform sich selbst neu aufbauen könnte?

Stellen Sie sich ein Werksgelände in Stuttgart vor. 40 autonome mobile Roboter navigieren miteinander, geleitet von Echtzeit-Kubernetes-Workloads, die auf nackten Metallservern in einem lokalen Rack laufen.

Ein Stromstoß nimmt zwei der drei Management-Knoten.

In den meisten Setups bedeutet dies Produktionsstopps. Ingenieure werden angepiept. Erholung dauert Stunden.

In der Welt bauen wir mit OpenKubes, das passiert stattdessen:

Der Bare Metal Controller – Metal3 – erkennt den Ausfall über die Managementschnittstelle des Servers. Er sendet ein PXE-Bootsignal. Die Knoten imitieren sich von Grund auf neu. Cluster API bemerkt die fehlenden Maschinen und beginnt Ersatzlieferungen. ArgoCD zieht den letzten bekannten guten Zustand aus Git heraus und versöhnt alles wieder ins Dasein.

Bestehende Roboter-Operationen werden ununterbrochen fortgesetzt.

Kein menschliches Eingreifen, kein Runbook, kein 3-Uhr-Telefonat.

**Die Plattform heilte sich.**

---

## Die beiden Wege zur Unsterblichkeit

Nach Jahren des Kubernetes in der Produktion über Automobilwerke, Finanzinstitute und Behörden hinweg haben wir zwei grundlegend unterschiedliche Ansätze zur Selbstheilungsinfrastruktur identifiziert – und die richtige Antwort hängt von Ihrer Umwelt ab.

### Pfad Eins: Metal3 und die Kraft des BMC

In wirklich souveränen Umgebungen – luftgesprengte Fabriken, Militäranlagen, Industriestandorte – ist Cloud keine Option. Die Infrastruktur muss sich selbst heilen und nur das nutzen, was sie hat.

Hier wird Metal3 bemerkenswert.

Metal3 ist ein CNCF-Projekt, das nackte Metallserver so behandelt, wie Kubernetes Container behandelt. Jeder physische Server wird zu einer `BareMetalHost`-Ressource. Seine Leistung, seine Firmware, seine Bootsequenz – alle als YAML deklariert, alle durch einen Controller versöhnt.

Wenn ein Knoten fehlschlägt, wartet Metal3 nicht auf einen Menschen. Er spricht mit der Management-Schnittstelle des Servers – IPMI, Redfish, iDRAC, iLO – macht es aus, wischt es ab und bootet ein neues Betriebssystem über das Netzwerk. Cluster API schließt es dann wieder an den Management-Cluster an. ArgoCD stellt jeden Arbeitsaufwand wieder her.

Zielwiederherstellungszeit: unter zehn Minuten. Keine Menschen erforderlich.

Das ist keine Science-Fiction. Dafür wurde die Kombination aus Metal3, Cluster API, ArgoCD und GitOps gebaut – jede Schicht behandelt ein Stück der Erholung und liefert zusammen etwas, das sich wie Magie anfühlt.

### Pfad zwei: Der Schattenhaufen

Nicht jede Umgebung braucht volle souveräne Selbstheilung. Einige Organisationen betreiben hybride Umgebungen — bloßes Metall auf dem Fabrikboden, Wolke für alles andere.

Für diese Fälle bauen wir etwas, das wir **Shadow Management Cluster** nennen.

Die Idee ist einfach: Führen Sie zwei Management-Cluster gleichzeitig aus – einen on-premises, einen in der Cloud (EKS, AKS oder GKE). Beide beobachten das gleiche Git-Repository. Beide sind jederzeit bereit, das Projekt zu übernehmen.

Wenn der primäre Management-Cluster fehlschlägt, übernimmt der Schatten in Sekunden. Workload-Cluster laufen ununterbrochen weiter. Wenn sich der primäre erholt, gibt er die Kontrolle anmutig zurück.

```
Git (Source of Truth)
       │
  ┌────┴────┐
  ▼         ▼
MGMT      MGMT Shadow
Primary   (Cloud)
  │
Workload Clusters
```

Die Workload-Cluster wissen nie, dass etwas passiert ist.

---

## Git ist die Quelle der Wahrheit

Beide Ansätze teilen sich eine Grundlage: **Git**.

Alles, was die OpenKubes-Plattform ausmacht – die Clusterdefinitionen, die VM-Vorlagen, die Ingress-Konfigurationen, die TLS-Zertifikate, die Monitoring-Dashboards –, wird in einem Git-Repository gespeichert.

Das ist nicht nur eine gute Hygiene, sondern das macht Unsterblichkeit möglich.

Wenn ein Cluster sich von Grund auf neu aufbauen muss, braucht er keinen Menschen, um ihm zu sagen, was zu tun ist. Er liest aus Git. Er gilt. Er versöhnt sich. Er heilt.

Der gewünschte Zustand der Plattform ändert sich nie, unabhängig davon, was die Infrastruktur zu einem bestimmten Zeitpunkt tut.

> **Git ist der Vertrag. Kubernetes ist der Vollstrecker.**

Dies ist der Satz, der die Architektur definiert. Nicht nur für Anwendungen – für die Plattform selbst.

Genau so sieht GitOps aus – nicht nur Anwendungen von Git bereitstellen, sondern ganze Infrastrukturschichten davon zurückgewinnen.

---

## Die Checkliste der Unsterblichkeit

Wir haben acht Kriterien für eine wirklich selbstheilende Plattform definiert:

**RPO = 0.** Recovery Point Ziel Null bedeutet, dass keine Daten oder Konfiguration verloren gehen. Git ist immer aktuell.

**RTO < 10 Minuten on-prem (Target).** Frühe Tests zeigen, dass Metal3 einen bloßen Metallknoten reprovisioniert und in weniger als zehn Minuten wieder an den Cluster angeschlossen hat.

**RTO < 60 seconds cloud shadow (target).** Ein cloud shadow cluster, der von einem fehlgeschlagenen primären übernommen wird, sollte für Workload-Benutzer unsichtbar sein.

**Keine menschliche Intervention erforderlich.** Die Plattform heilt sich selbst. Ingenieure schlafen durch Ausfälle.

**Workload-Kontinuität.** Anwendungen, die auf Workload-Clustern laufen, sollten nicht durch Management-Clusterausfälle beeinflusst werden.

**Voller deklarativer Zustand.** Jede Komponente – nicht nur Anwendungen, sondern die Plattform selbst – wird in Git deklariert.

** Regelmäßig getestet.** Selbstheilung ist nur dann real, wenn es getestet wird. Wir führen Chaosexperimente gegen unsere eigene Management-Infrastruktur durch.

**Air-Gap kompatibel.** Für souveräne Umgebungen muss der gesamte Wiederherstellungsprozess ohne Internet-Zugang funktionieren.

---

## Warum dies jenseits der Technologie von Bedeutung ist

Die Organisationen, mit denen wir zusammenarbeiten – Automobilhersteller, Industrieautomationsunternehmen, Behörden – laufen nicht nur Kubernetes, weil es modern ist. Sie betreiben es, weil ihre kritischsten Prozesse davon abhängen.

Eine Autofabrik, die ihre autonomen mobilen Roboter nicht vier Stunden lang betreiben kann, verliert Millionen Euro. Ein Netzbetreiber, der 30 Minuten lang die Sicht in seine verteilten Energiesysteme verliert, hat regulatorische Konsequenzen. Eine Verteidigungsagentur, die während eines Netzwerkereignisses nicht auf ihre Workload-Infrastruktur zugreifen kann, droht Risiken, die nicht mit Geld quantifiziert werden können.

Für diese Kunden ist **Verfügbarkeit kein Feature. Es ist eine Anforderung.**

Selbstheilende Infrastruktur ist, wie wir diese Anforderung erfüllen.

---

## Warum OpenKubes?

An dieser Stelle ist eine vernünftige Frage: warum nicht Rancher? Warum nicht Anthos? Warum nicht OpenShift?

All dies sind fähige Plattformen. Sie führen jedoch typischerweise zusätzliche herstellerspezifische Ebenen, Betriebsmodelle oder Plattformabhängigkeiten ein, die Organisationen übernehmen und pflegen müssen. Wenn diese Schichten sich ändern, brechen oder erworben werden, passen Sie sich an.

OpenKubes ist anders aufgebaut.

Jede Komponente in OpenKubes ist ein vorgelagertes CNCF-Projekt — Cluster API, Crossplane, KubeVirt, Metal3, Traefik, Cert-Manager. Es gibt keinen proprietären Agenten, kein herstellerspezifisches CRD, keinen Closed-Source-Versöhner. Sie besitzen Ihre Infrastruktur. Sie verstehen jede Ebene.

Dies ist am wichtigsten in den Umgebungen, in denen selbstheilende Infrastruktur am wichtigsten ist: souveräne Wolken, die nicht von externen Anbietern abhängen können, Fabrikböden, die keine Bedingungen akzeptieren können, Änderungen der Dienstleistungsbedingungen, Regierungsbehörden, die jede Linie ihres Stapels prüfen müssen.

OpenKubes kombiniert Cluster API, GitOps, die reine Metallautomation und souveräne Infrastrukturmuster zu einem einheitlichen Betriebsmodell. Dieselben fünf `make`-Befehle arbeiten an Bare Metal, KubeVirt, EKS, AKS und GKE.

* Offen. Souverän. Upstream-first.**

---

## Wo wir heute sind

OpenKubes v1.0.4 bietet Ihnen eine produktionsfähige Kubernetes-Plattform, die in vier Minuten zur Verfügung steht:

```bash
make deploy         cluster=ok1   # Kubernetes cluster
make kubeconfig     cluster=ok1   # kubeconfig
make manager-deploy cluster=ok1   # Headlamp UI
make ingress-setup  cluster=ok1   # Traefik + INFRA LB
make cert-setup     cluster=ok1   # Let's Encrypt TLS
```

Das ist die Grundlage.

Die Selbstheilungsinfrastruktur ist das nächste Kapitel. Wir evaluieren Metal3 für die reine Metallknotenreprovisionierung (OK-19), bauen OpenKubes Anywhere für Cloud-Schattencluster (OK-24) und entwerfen die komplette Selbstheilungsarchitektur (OK-30).

---

## Von der unsterblichen Plattform zum unsterblichen Geist

Infrastruktur kann aus Git wieder aufgebaut werden. Ingenieurwissen kann auch durch seine dokumentierten Beziehungen erhalten und erforscht werden.

<a href="/knowledge-graph/" aria-label="Entdecken Sie den OpenKubes Living Knowledge Graph"><img src="/knowledge-graph/brain-preview.svg" alt="Gehirnförmiges OpenKubes Knowledge Graph zeigt Architekturentscheidungen, Komponenten, Fähigkeiten und Problemreferenzen" style="display:block;width:100%;max-width:620px;height:auto;margin:1rem auto"></a>

**[Erkunden Sie den Living Knowledge Graph](/knowledge-graph/)** – entdecken Sie die Architekturentscheidungen und ihre textbasierten Beziehungen. Die Illustration ist eine statische Ansicht des öffentlichen Graphen, nicht eine Karte der Laufzeitabhängigkeiten.

## Eine Einladung

Wenn Sie Infrastruktur bauen, die es sich nicht leisten kann, zu scheitern — Fabriken, Randgebiete, souveräne Wolken, kritische Systeme —, dann möchten wir von Ihnen hören.

Nicht, um dir etwas zu verkaufen, um etwas zusammen aufzubauen.

Die unsterbliche Plattform ist kein Produkt, das Sie kaufen. Es ist eine Architektur, die Sie bauen, testen, brechen und verbessern – kontinuierlich, im Freien, mit einer Gemeinschaft, die dieselben Werte teilt.

Wir glauben, dass Infrastruktur wie Software behandelt werden sollte, wie Container umgebaut und wie Code wiederhergestellt. Die Zukunft ist keine hochverfügbare Infrastruktur. Die Zukunft ist Infrastruktur, die verschwinden kann und wieder auf eigene Faust kommen.

*Kubernetes überall. Machen Sie es. Für immer.**

---

[github.com/openkubes/openkubes](https://github.com/openkubes/openkubes)
[blog.kubernauts.io](https://blog.kubernauts.io)

---

**Wo der Code lebt.** Die Crossplane und Cluster API Kompositionen hinter diesem selbstheilenden Modell, die ADR-Serie, die sie regelt, und die Plattformmethode leben alle im öffentlichen [`openkubes/openkubes`](https://github.com/openkubes/openkubes) Repository — beginnen mit den [Architektur Entscheidungen](https://github.com/openkubes/openkubes/tree/main/architecture/decisions) und die [Plattform Engineering Methode](https://github.com/openkubes/openkubes/blob/main/docs/platform-engineering-method.md).

---

*Arash Kaffamanesh ist Gründer der Clouds Sky GmbH & Kubernauts GmbH und baut und betreibt seit über zehn Jahren Kubernetes-Plattformen in den Bereichen Automotive, Industrie, Finanzen und Healthcare.*
