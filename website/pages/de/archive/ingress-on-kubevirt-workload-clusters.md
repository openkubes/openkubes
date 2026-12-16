# Eintreten auf KubeVirt Workload Clusters

**Status:** Dokumentiertes Lernen (OK-56) · Ergänzungen [ADR-Platform-010](../architecture/decisions/ADR-Platform-010-ingress-contract.md)
** Gilt für:** Talos Workload-Cluster, die als KubeVirt VMs bereitgestellt werden (CAPI + CAPK)

---

## 1. Problemstellung

Cilium L2 Ankündigungen sind die Lehrmethode, um `LoadBalancer` Services freizulegen
auf Bare Metal ohne BGP: der Cilium Agent beantwortet ARP Anfragen für die
Service-IP auf der physischen Schnittstelle des Hosts.

Auf OpenKubes Workload-Clustern funktioniert das nicht – die angekündigte IP ist niemals
erreichbar von außerhalb des Clusters. Dieses Dokument erklärt, warum auf zwei Ebenen,
und zeichnet stattdessen den Traffic-Pfad auf, den OpenKubes verwendet.

## 2. Hauptursache — Architekturebene

Die Workload-Cluster-Knoten sind **KubeVirt VMs**, nicht bloße Metall-Hosts. Ihre
Netzwerk ist eine *nested*-Domäne: VM-Traffic verlässt den `virt-launcher`
pods Netzwerknamespace auf dem Infrastrukturcluster.

Eine ARP Ankündigung innerhalb dieser verschachtelten Domain nie erscheint auf der
physisches L2-Segment (`enp6s0.4000`, VLAN 4000), bei dem externe Clients auflösen
Die beiden L2-Domains sind getrennt; die angekündigte LoadBalancer IP ist
nur im VM-Netzwerk sichtbar.

## 3. Hauptursache — Umsetzungsgrad

Die intuitive Fixierung – mit dem Cilium-Agenten mit `hostNetwork: true` – macht
nicht zu helfen, und zu verstehen, warum das wichtigste Lernen ist:

> In einem KubeVirt VM bedeutet "Host" ** den Netzwerknamensraum des VM**, nicht den
> Die von Bare-Metal Hosts.

Die Schichtung:

```
Bare metal NIC (enp6s0.4000, VLAN 4000)   ← where ARP would need to happen
        │
virt-launcher pod (infra cluster)
        │
VM eth0 (10.44.x.x)                        ← what "hostNetwork" actually exposes
        │
Talos node
        │
Cilium agent (hostNetwork: true)
```

Der Agent sieht nur `eth0`. Das physische NIC existiert nicht in seinem Namensraum,
so kann er die Service-IP auf dem externen VLAN niemals ankündigen — unabhängig von
Konfiguration. Dies ist keine Cilium-Begrenzung oder Fehlkonfiguration; es ist eine
strukturelle Eigenschaft der verschachtelten Virtualisierung.

## 4. Richtiger Verkehrsweg

Externe Erreichbarkeit endet auf dem **Infrastructure Cluster** (der Ebene
das tatsächlich das physische Netzwerk besitzt), dann weiter in die VM:

```
Client
   │
MetalLB (infra cluster, ok-pool)
   │
LoadBalancer Service — selects the workload cluster's
   │                    worker virt-launcher pods
virt-launcher pod
   │
VM eth0
   │
Talos node
   │
Ingress controller (Traefik, NodePort)
   │
Application Service / Pod
```

Dies spiegelt das Muster CAPI selbst für die Steuerungsebene wider
(`<cluster>-lb` Service): der gleiche Mechanismus, der auf die Arbeitnehmer angewendet wird.

## 5. Entscheidung

- **Keine Cilium L2 Ankündigungen in KubeVirt Workload-Clustern.** Strukturell
  unmöglich; nicht mit unterschiedlichen Konfigurationen wiederholen.
- **Eintritts-IPs werden vom Infrastrukturcluster** ausgeschrieben (MetalLB,
  Der dedizierte IP-Block des Clusters) über einen `LoadBalancer` Service, der die
  Workload Cluster's Worker `virt-launcher` Pods.
- Innerhalb des Workload-Clusters liegt der Ingress-Vertrag von ADR-Platform-010
  gilt unverändert: `ingressClassName: ok-ingress`, Traefik als v1
  Implementation, `<app>.<cluster>.internal` Hostnamen.

Redundanz und externe Erreichbarkeit leben auf genau einer Ebene — die
Infrastruktur Cluster. Dies ist das gleiche Prinzip für die Speicherung
(ADR-Platform-009): die verschachtelte Schicht verbraucht die Fähigkeit, es nicht
Um-implementieren.

---

*Geschichte: Dieses Lernen wurde in [OK-56](https://kubernauts.atlassian.net/browse/OK-56) produziert
nachdem Cilium L2 Ankündigungen auf ok1-talos fehlgeschlagen sind.
(Arash / Claude / GPT) vor der Dokumentation.*
