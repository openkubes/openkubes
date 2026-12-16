# 06 – Clusterbereitstellung

## Topologie planen

Eine Entwicklungsreferenz verwendet einen Control Plane und einen Worker. Eine HA-Referenz nutzt drei gestapelte etcd Control Planes und zwei Workers, mit einem stabilen API-Endpunkt. Dies sind die Hostzahlen für Workloads, ohne das Management-Cluster und ohne einen externen Load Balancer. Weisen Sie eindeutige Hosts und überprüfte Rollenlabels zu; reservieren Sie überschüssige Kapazität, falls Ersatz oder Überlast absichtlich aktiviert ist. Ein geschützter In-Place-Only-Cluster erfordert eine andere Betriebsrichtlinie als ein ersetzungsfähiger Cluster.

## Native Ressourcenmodell

Das Workload-Manifest enthält Cluster, ByoCluster, KubeadmControlPlane, ByoMachineTemplate-Ressourcen sowie Worker MachineDeployment und KubeadmConfigTemplate-Ressourcen, plus Installer-Templates bei Bedarf. Verwenden Sie die Templates der exakt genehmigten Provider‑Revision. Mischen Sie keine API-Versionen oder Template‑Referenzen aus nicht verwandten Releases.

| Eingabe | Anforderungsüberprüfung |
|---|---|
| Namespace und Clustername | Expliziter, eindeutiger Betriebsbereich |
| Kubernetes-Version | Kompatible, gepinnte Patch‑Release |
| Control Plane / Worker-Replikate | Entsprechende verfügbare, qualifizierte Hosts |
| API-Endpunkt | Stabiler Host und Port, TLS SAN-Abdeckung |
| Pod- und Service-CIDRs | Keine Überschneidung mit Unterlay- oder Management‑Netzwerken |
| Host‑Selektoren | Entsprechende, namespace‑spezifische Kapazität |
| Installer‑Referenzen | Kompatible Paket- und Laufzeitkonfiguration |
| Rollout‑Strategie | Explizit ausgewählt; vermeiden Sie unbeabsichtigte Rücksetzung oder Ersetzung |

Verwenden Sie `clusterctl generate cluster` ausschließlich gegen das verifizierte Provider‑Repository und seine unterstützten Template‑Variablen. Bis die downstream‑Provider‑Paketierung und die Template‑Argumente verifiziert sind, veröffentlicht die Anleitung keinen Copy‑Paste‑Generierungsbefehl. Holen Sie das genehmigte Template ein und rendern Sie es in `cluster.yaml`, behalten Sie dessen Hash bei und prüfen Sie jede Ressource und Referenz. Verwenden Sie niemals ein nicht überprüftes Upstream‑Fallback.

## Validieren und bereitstellen

Mit der expliziten Managementfunktion `mg` aus Kapitel 5 und dem vorgesehenen Namespace:

```bash
mg -n "$NS" get byohosts
mg -n "$NS" apply --dry-run=server -f cluster.yaml
```

Überprüfen Sie das gerenderte Manifest und den Namespace jedes Objekts. Bestätigen Sie, dass keine bestehenden Ressourcen unerwartet geändert werden. Nach der Autorisierung wenden Sie es mit demselben Kontext und Namespace an. Server‑Dry‑Run dient nur als Validierungswerkzeug, nicht als Nachweis einer erfolgreichen Rekonfiguration.

```bash
mg -n "$NS" get clusters,kubeadmcontrolplanes,machinedeployments,machines
mg -n "$NS" get byomachines,byohosts
mg -n "$NS" get events --sort-by=.metadata.creationTimestamp
```

Der BYOH‑Controller wählt einen freien, passenden Host aus und schreibt Zuordnungs‑, Bootstrap‑ und Installer‑Referenzen. Der Agent installiert die erforderlichen Komponenten und bootstrapt den Knoten. Beobachten Sie Zustände, anstatt controller‑geführte Felder manuell zu bearbeiten.

## Zugriff auf den Workload‑Cluster

Rufen Sie dessen kubeconfig über den verifizierten Cluster‑API‑Workflow oder das `<cluster>-kubeconfig` Secret ab und speichern Sie es in einer geschützten Datei. Beispiel unter Verwendung der dokumentierten Secret‑Konvention (Bash):

```bash
umask 077
mg -n "$NS" get secret "${CLUSTER}-kubeconfig" -o jsonpath='{.data.value}' | base64 -d > workload.conf
test -s workload.conf
```

Validieren Sie den Workload‑Endpunkt und die CA unabhängig gegen den vorgesehenen Cluster. Verwenden Sie `kubectl --kubeconfig workload.conf get nodes -o wide` erst nach Identitätsverifikation. Installieren Sie die überprüfte CNI‑Konfiguration (Kapitel 7); ein Knoten kann NotReady bleiben, bis das Netzwerk eingerichtet ist. Halten Sie Anmeldeinformationen außerhalb von Git und Beweis‑Bundles.

## Akzeptanzkriterien

Alle erwarteten Machines und Nodes existieren; Zuordnungen sind eindeutig und entsprechen den geplanten Rollen; API‑Endpunkt und Netzwerk funktionieren; Control Plane und etcd sind gesund; Workloads können geplant werden; Komponenten‑Versionen und UIDs sind erfasst. Erfassen Sie den gerenderten Sollzustand und die tatsächlichen Identitäten. Eine HA‑Behauptung ist nicht allein durch drei Replikate gerechtfertigt: validieren Sie Load Balancer und Ausfalldomänen separat.

Referenzen: [Getting Started](https://github.com/openkubes/ok-baremetal-byoh/blob/562f7e4cbaee6cdf935a17107e9bfce75b9d8d46/docs/getting_started.md), [Host lifecycle](https://github.com/openkubes/ok-baremetal-byoh/blob/562f7e4cbaee6cdf935a17107e9bfce75b9d8d46/docs/host_lifecycle.md).
