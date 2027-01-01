# 07 – Netzwerk

Entwerfen Sie den Management‑Control‑Path, den Workload‑API‑Path, das Node‑Underlay und den Pod‑Datapath unabhängig voneinander. Ein BYOH‑Agent initiiert authentifizierten TLS‑Zugriff auf die Management‑API; der Workload‑Knoten benötigt ebenfalls eigene Cluster‑API‑Verbindung. Verwechseln Sie diese Endpunkte nicht.

[![Netzwerk‑Verbindungsdomänen](images/networking.svg)](images/networking.svg)

## Management‑Verbindung

Verwenden Sie private, geroutete Netzwerke, ein vertrauenswürdiges VPN oder ein anderes authentifiziertes Verbindungsdesign. Prüfen Sie Routing, DNS, CA‑Vertrauen und Endpunkt‑SANs von jedem Host. Eine ausschließlich Loopback‑basierte API kann nicht direkt von externen Hosts erreicht werden. Exponieren Sie keinen ungeschützten Management‑Endpunkt oder deaktivieren Sie TLS‑Checks, um Routing‑Probleme zu umgehen.

## Workload‑API und Hochverfügbarkeit

Stellen Sie einen stabilen Endpunkt für das Cluster‑controlPlaneEndpoint bereit. Ein TCP‑Load‑Balancer wie HAProxy ist eine mögliche Implementierung. Validieren Sie Listener, Backend‑Health‑Checks, Erreichbarkeit, DNS und TLS‑Zertifikat‑SANs. Ein einzelner Load‑Balancer kann ein Single‑Point‑of‑Failure sein. Gestapeltes etcd benötigt zuverlässige, latenzarme Peer‑Kommunikation und persistente Speicherung. Testen Sie das API‑Verhalten während einzelner Control‑Plane‑Wartungen, anstatt uneingeschränkten Service zu versprechen.

## CNI und Adressplanung

Wählen Sie ein Kubernetes‑kompatibles CNI, sperren Sie das Chart/Manifeste und die Image‑Digests, und prüfen Sie den ausgewählten Datapath‑Modus, die Encapsulation, Verschlüsselung, MTU, kube‑proxy‑Verhalten und Netzwerk‑Policy. Pod‑ und Service‑CIDRs dürfen sich nicht mit dem Underlay, VPN oder einander überschneiden. Das Referenzlabor verwendet Cilium; das historische Upgrade nutzte 1.21.0-pre.4 unter einer expliziten lab‑only‑Ausnahme. Replizieren Sie diese Ausnahme nicht als Standard. Verifizieren Sie eine stabile, kompatible Version und die aktuelle Repository‑Kompatibilitäts‑Lock, bevor Sie fortfahren; die Verfügbarkeit von 1.21 GA wurde hier nicht geprüft.

## Verbindungs‑Matrix

| Quelle | Ziel | Anforderung |
|---|---|---|
| Host‑Agent | Management‑API | Konfigurierter HTTPS‑Endpunkt |
| Nodes und Clients | Workload‑API | Konfigurierter Endpunkt, typischerweise TCP 6443 |
| Control‑Planes | etcd | TCP 2379/2380 wie erforderlich |
| Control‑Plane | kubelet | TCP 10250 wie erforderlich |
| Nodes | Nodes | CNI‑spezifische Ports und Protokolle |
| Hosts und Pods | DNS und Artefaktquellen | Genehmigte Auflösung und Ausgehender Datenverkehr |
| Clients | Anwendungsdienste | Nur explizit autorisierter Ingress |

Der Installer konfiguriert keine Firewalls. Beschränken Sie den Zugriff auf vertrauenswürdige Pfade und berücksichtigen Sie den tatsächlichen CNI-Modus. Öffnen Sie nicht alle Ports global.

## Verifikation

Untersuchen Sie `ip -brief address`, `ip route`, `getent hosts <endpoint>` und den konfigurierten TLS-Endpunkt unter Verwendung vertrauenswürdiger CA-Materialien. Aus dem verifizierten Workload-Kontext prüfen Sie `kubectl get nodes -o wide`, `kubectl get pods -A` und `kubectl get networkpolicy -A`. Validieren Sie den Quell-zu-Quell-Pod-Verkehr, Service-Routing, DNS, Policy erlauben/verweigern, API-Zugriff und MTU-sensible Pfade mithilfe genehmigter Test-Workloads. Das Repository `hack/inplace/netcheck.sh` bietet Referenzprüfungen; prüfen Sie dessen Anforderungen und Identitäts-Gates vor der Ausführung. Dokumentieren Sie die Ergebnisse vor und nach Upgrades.

Referenzen: [Installer](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/installer.md), [In-place tooling](https://github.com/openkubes/ok-baremetal-byoh/tree/80755cca5dda827e99347701d8950489d146c337/hack/inplace), [Kubernetes ports](https://kubernetes.io/docs/reference/networking/ports-and-protocols/).
