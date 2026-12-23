# Die OpenKubes Familie

> Die Mutter besitzt die Verträge, nicht die Komponenten. Die Kinder machen die Arbeit.

![Die OpenKubes-Familie](openkubes-family.svg)

## Wie man dieses Diagramm liest

OpenKubes ist nicht ein Repository — es ist eine **Familie von Repositories**, jedes besitzt genau einen Fähigkeitsvertrag.

### Die Mutter: `openkubes/openkubes`

Die Mutter setzt nichts um. Sie hält die Familie zusammen, indem sie alles besitzt, was geteilt ist*:

- ** Verträge & Verfassung** — jede architektonische Entscheidung lebt hier als ADR
  ([ADR-Platform-001](../architecture/decisions/ADR-Platform-001-contracts-not-components.md)
  ist die Familie Regel selbst), zusammen mit den Fähigkeiten Verträge zwischen der
  Schichten und die Crossplane XRDs & Compositions, die sie verbrauchbar machen.
- ** Speicher** — Der [Wissensgraph](knowledge-graph.html) wird direkt abgeleitet
  von Git: ADRs, Komponenten, Fähigkeiten, Probleme und Commits, rekonstruierbar bei
  jederzeit mit `okgraph.py build`. Dies ist die erste Implementierung von
  *Unsterblicher Geist, Ebene 1*: Speicher lebt in Git; Werkzeuge und Modelle sind Einweg.
- **Bootstrap** — die Plattformreferenzimplementierung, einschließlich des 8-Schritts
  `bootstrap-mgmt.sh`, das einen Management-Cluster von Null aufruft.

### Die Kinder: je eine Fähigkeit

| Repository | Kapazität | Laufende Durchführung |
|---|---|---|
| [`ok-linux`](https://github.com/openkubes/ok-linux) | **Host OS** — sagt jedem Knoten, welches Betriebssystem es läuft | Talos Linux und Flatcar Linux (OS-Fähigkeitsprofile); Ubuntu über den kubeadm-basierten Clusterpfad |
| [`ok-cluster`](https://github.com/openkubes/ok-cluster) | **Cluster Lifecycle** — erstellt und betreibt Cluster | CAPI · CAPK · Crossplane · Cilium · Traefik |
| `ok-storage` | **Lagerung** — persistente Volumes als Plattformfähigkeit | Longhorn, drei Lagerklassen |
| `ok-gitops` | **GitOps** – Sollzustandsabgleich des gewünschten Zustandes | Argo-CD |
| `ok-apps` | **Anwendungen** — wofür die Plattform steht | Öffnen Sie WebUI, Ollama, Ihre Workloads |

### Die beiden Arten von Pfeilen

- ** Gold, gestrichelt (Mutter → Kind):** die Mutter *bestimmt den Vertrag* jeweils
  Kind muss ehren. Das Kind wählt, wie.
- **Grau, fest (Kind → Kind):** jede Schicht *beinhaltet nur den Vertrag von
  die Ebene direkt darunter* — nie ihre Implementierung. Beispiel: `ok-cluster`
  verbraucht Informationen über die OS-Fähigkeit von `ok-linux` für Talos und Flatcar;
  Ubuntu folgt einem separaten Kubeadm-basierten Clusterprofil.
  keine Angaben zur OS-Implementierung.

### Warum eine Familie, keine Monorepo?

Denn Verträge überleben Implementierungen. Talos, Flatcar, Ubuntu, CAPI, Longhorn und Argo CD
sind alle austauschbar — solange der Ersatz den gleichen Vertrag erfüllt,
andere Familienmitglieder ändern. Die Mutter macht dies möglich, indem sie der eine ist
Ort, an dem die Verträge (und ihre Entscheidungen) erfasst und überprüft werden;
und erinnerte sich.

Bare Metal sitzt *außerhalb* der Familie: Der Infrastrukturanbieter beherbergt die
Familie, ist aber selbst nur ein weiteres swapable Implementierung Detail.

---

*Siehe auch: [die Pizza Analogie](pizza-capability-contracts-explained.md) für eine
Newcomer-freundliche Übernahme von Kompetenzverträgen und
[die Plattform Architektur Diagramm](openkubes_platform_architecture.svg) für
die Ansicht der technischen Systeme.*
