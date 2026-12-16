# Kubernetes überall. Machen Sie es. — Wie wir gebaut OpenKubes mit Crossplane und Cluster API

<p class="ok-editorial-dates"><span>Veröffentlicht: <time datetime="2026-07-01">2026-07-01</time></span> <span class="ok-editorial-dates__separator" aria-hidden="true">·</span> <span>Zuletzt aktualisiert: <time datetime="2026-07-27">2026-07-27</time></span></p>

* Von Arash Kaffamanesh · Kubernauts GmbH*

---

Die meisten Kubernetes Geschichten beginnen auf dieselbe Weise.

Ein Team setzt seinen ersten Cluster ein. Alles funktioniert. Dann kommt der zweite Cluster. Und der dritte. Dann eine Anfrage des industriellen IoT-Teams. Dann die Edge-Bereitstellungen. Dann fragt jemand nach AWS. Plötzlich managen Sie acht verschiedene Tools, zwölf unterschiedliche Workflows, und niemand weiß wirklich, was wo läuft.

Wir leben diese Geschichte seit zehn Jahren in Automobil-, Industrie-, Finanz- und Gesundheitsumgebungen. Und vor ein paar Monaten haben wir uns entschieden, etwas dagegen zu tun.

Wir haben **OpenKubes** gebaut.

---

## Das Problem, das wir gelöst haben

Die Frage, die wir hörten, war nicht "können wir Kubernetes laufen lassen?" — jeder kann heute Kubernetes laufen lassen.

Die eigentliche Frage war: **"Können wir es überall auf die gleiche Weise laufen lassen?"**

Gleiches Verfahren für On-Premises-Blane Metal und AWS. Am selben Tag zwei Operationen für eine Randwerkstätte und eine Cloud-native Microservices-Plattform. Gleiches Team, gleiche Werkzeuge, gleiche mentale Modell - unabhängig davon, wo die Arbeitsbelastung läuft.

Das ist ein viel schwierigeres Problem.

---

## Was wir aufgebaut haben

OpenKubes ist keine neue Kubernetes-Distribution. Es handelt sich um ein **Plattform Engineering Toolkit** – eine dünne, oppositionelle Schicht über bewährte Open-Source-Projekte, die Ihr Team bereits kennt.

Im Kern vereint OpenKubes drei Ideen:

**Einer:** Alles ist eine Kubernetes-Ressource. Cluster, virtuelle Maschinen, Ingress Controller, TLS-Zertifikate — alle als YAML deklariert, alle durch Crossplane versöhnt. Keine manuellen Schritte, keine zwingenden Skripte, die nur der leitende Ingenieur versteht.

**Zwei:** Alles wird über `make` betrieben. Nicht weil Make glamourös ist, sondern weil es universell ist. Jeder Ingenieur auf jeder Maschine kann `make deploy cluster=ok1` ausführen, ohne zuerst ein 40-Seitenlaufbuch zu lesen.

**Drei:** Die Plattform abstrahiert den Anbieter, nicht den Betreiber. Sie besitzen immer noch Ihre Infrastruktur. OpenKubes stellt nur sicher, dass Sie es einmal beschreiben und überall anwenden können.

---

## Die Technologie dahinter

Als Stiftung haben wir uns für zwei CNCF-Projekte entschieden:

**Crossplane** fungiert als Plattform API-Schicht. Es erweitert Kubernetes mit benutzerdefinierten Ressourcendefinitionen, die Ihre Infrastruktur als erstklassige Objekte darstellen. Möchten Sie eine virtuelle Maschine erstellen? Wenden Sie einen `OpenKubesVMClaim` an. Möchten Sie einen kompletten Kubernetes-Cluster mit CNI, Load Balancer und Ingress? Wenden Sie einen `KubeVirtClusterClaim` an. Crossplane behandelt den Rest.

**Cluster API (CAPI)** übernimmt den Kubernetes-Clusterlebenszyklus. Es modelliert Cluster, Control Planes und Worker-Knoten als Kubernetes-Objekte – das heißt GitOps, Driftdetektion und Sollzustandsabgleich funktionieren aus dem Kasten heraus.

Zusammen geben sie dir etwas Bemerkenswertes: **Infrastruktur, die sich selbst heilt**. Wenn ein Knoten verschwindet, erzeugt Cluster API ihn neu. Wenn ein Helm-Release aus seinem gewünschten Zustand driftet, versöhnt Crossplane ihn. Die Plattform bewegt sich immer zu dem Zustand, den du deklariert hast, nicht zu dem Zustand, in dem er sich befindet.

---

## Wie es in der Praxis aussieht

Hier ist, wie die Bereitstellung eines produktionsfähigen Kubernetes-Clusters heute mit OpenKubes aussieht:

```bash
make deploy         cluster=ok1   # ~2 minutes → Kubernetes cluster
make kubeconfig     cluster=ok1   # ~5 seconds  → kubeconfig saved
make manager-deploy cluster=ok1   # ~30 seconds → Headlamp UI
make ingress-setup  cluster=ok1   # ~30 seconds → Traefik ingress
make cert-setup     cluster=ok1   # ~90 seconds → Let's Encrypt TLS
```

Vier Minuten später gibt `https://headlamp.openkubes.ai` HTTP/2 200 mit einem gültigen TLS-Zertifikat zurück.

Keine manuellen Schritte. Keine YAML von Hand geschrieben. Keine undokumentierten Stammeskenntnisse.

So sieht die Plattformtechnik aus, wenn sie funktioniert.

---

## Die Lehren, die wir gelernt haben

**Abstracts funktionieren nur, wenn sie konsistent sind.** Sobald Sie zwei Möglichkeiten haben, dasselbe zu tun, werden Ingenieure beide finden und sie auf eine Weise kombinieren, die Sie nicht vorhergesehen haben. Jede Operation in OpenKubes geht durch `make`. Diese Einschränkung ist ein Feature.

**Crossplane Kompositionen sind kraftvoll, aber unverzeihlich.** Eine Go-Template-Komposition zu schreiben, die atomar über zwei Cluster hinweg ein KubeVirt DataVolume, Service und VirtualMachine erzeugt, dauerte länger als erwartet.

**Nested Virtualization hat Grenzen.** Running KubeVirt inside KubeVirt VMs (unser Labor-Setup) bedeutet, dass MetalLB Layer 2 Werbung sich nicht in das physische Netzwerk propagiert. Wir haben dies durch Routing durch den bestehenden MetalLB LoadBalancer des INFRA Clusters gelöst – kein MetalLB auf Workload-Clustern überhaupt. Manchmal ist die pragmatische Lösung besser als die theoretisch korrekte.

**Platform Engineering ist Product Engineering.** Die Makefile ist nicht nur eine Bequemlichkeit. Es ist die Benutzeroberfläche der Plattform. Jedes Ziel ist eine Funktion. Jede Fehlermeldung ist UX-Kopie. Jeder `✅` am Ende eines Befehls ist ein winziger Moment der Freude. Behandeln Sie es so.

---

## Wohin wir gehen

OpenKubes v1.0.4 ist heute verfügbar auf GitHub — Community Preview, Apache 2.0.

Der Fahrplan weist drei klare Richtungen auf:

**OpenKubes Anywhere** — die gleiche `make deploy`-Schnittstelle für EKS, AKS und GKE. Eine Plattform API, mehrere Cloud-Provider. Der Benutzer sollte nie wissen müssen, welcher Cluster API-Provider darunter läuft.

**OpenKubesMetal** — blanke Metal Lifecycle Management via Metal3. Für die Fabrikböden, Industriestandorte und souveräne Cloud-Umgebungen, in denen Virtualisierung keine Option ist.

**OpenKubes Robotics** — Kubernetes für autonome Systeme. Open-RMF, ROS2, Flotten-Orchestrierung und industrielle KI – alle verwaltet durch das gleiche Plattformmodell.

Die Vision ist einfach:

> **Bereitstellung einer kompletten Roboterfabrik von Git.**

Wir sind noch nicht da, aber wir wissen genau, wohin wir gehen.

---

## Versuch es.

OpenKubes ist Open Source und heute verfügbar:

[github.com/openkubes/openkubes](https://github.com/openkubes/openkubes)

[OpenKubes Plattform Präsentation](https://kubernauts.de/en/openkubes/OpenKubes-Presentation.html)

Wenn Sie Kubernetes in der Produktion ausführen – vor allem über gemischte Umgebungen hinweg – würden wir gerne von Ihnen hören.

**Wo der Code lebt.** Das hier beschriebene Vertrags-erste Framework – Crossplane und Cluster API Kompositionen, die Fähigkeits-/Vertrags-/Profilkette und die ADRs, die ihn regeln – ist in [`openkubes/openkubes`](https://github.com/openkubes/openkubes) öffentlich: siehe [Architekturentscheidungen](https://github.com/openkubes/openkubes/tree/main/architecture/decisions) und [Plattform-Engineering-Methode](https://github.com/openkubes/openkubes/blob/main/docs/platform-engineering-method.md).

* Plattform Engineering. Sovereign Infrastructure. Kubernetes Anywhere.*

---

*Arash Kaffamanesh ist Gründer der Kubernauts GmbH und baut und betreibt seit über zehn Jahren Kubernetes-Plattformen im Automobil-, Industrie-, Finanz- und Gesundheitsbereich.*
