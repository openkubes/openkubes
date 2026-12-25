# 04 – Management Cluster

Das Management‑Cluster beherbergt CAPI, BYOH und optionale Lifecycle‑Erweiterungen. Seine Platzierung ist unabhängig von der Workload‑Infrastruktur. kind ist eine lokale Test‑Bootstrap‑Option; ein dedizierter, langfristig laufender Management‑Plane ist ein architektonisches Ziel, keine Aussage zur Produktionsreife.

[![Management bootstrap](images/management-bootstrap.svg)](images/management-bootstrap.svg)

## Kompatibilität und Herkunft

Referenz: kind mit Kubernetes v1.36.4, CAPI v1.14.4, passende kubeadm‑Provider, BYOH v1beta1‑Vertrag. Der dokumentierte CAPI v1.14 Management‑Kubernetes‑Bereich ist v1.33–v1.37. Der Provider selbst ist gegen das Cluster API v1.14.3 Go‑Modul gebaut und implementiert den v1beta1‑Vertrag; die v1.14.4 Versionen darüber sind die Management‑Plane‑ und `clusterctl` Laufzeit‑Versionen. Verifizieren Sie alle ausgewählten Versionen, einschließlich cert‑manager. Fixieren Sie Quell‑Commits, Image‑Digests, Agent‑Artefakt‑SHA‑256, Paket‑Checksummen und Manifeste. Protokollieren Sie die tatsächlich laufenden Identitäten und die tatsächlich ausgeführten Skript‑Hashes; allein die Hash‑Verifikation stellt keine Authentizität oder Sicherheit sicher. Automatisierte Skript‑Nachweis‑Abdeckung bleibt ein Folgemaßnahme‑Anforderung.

[![Artifact provenance](images/artifact-provenance.svg)](images/artifact-provenance.svg)

## Bootstrap‑Beispiel (Überprüfung erforderlich)

Installieren Sie verifizierte Versionen von kubectl, clusterctl, kind, Docker, Git, OpenSSL und Rendering‑Tools. Beispiel‑Lokale Konfiguration:

```yaml
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
name: ok-management
networking:
  apiServerAddress: "127.0.0.1"
  apiServerPort: 6443
nodes:
  - role: control-plane
```

Speichern Sie als `management-kind.yaml`. Wählen Sie ein genehmigtes, unveränderliches Node‑Image vor Gebrauch. Loopback ist nur lokal; externe Hosts benötigen einen erreichbaren, eingeschränkten Endpunkt mit gültiger TLS‑Identität.

```bash
kind create cluster --config management-kind.yaml --image "${VERIFIED_KIND_NODE_IMAGE:?approved image required}"
export MGMT_KUBECONFIG="$HOME/.kube/config"
export MGMT_CONTEXT=kind-ok-management
kubectl --kubeconfig "$MGMT_KUBECONFIG" --context "$MGMT_CONTEXT" get nodes -o wide
kubectl --kubeconfig "$MGMT_KUBECONFIG" --context "$MGMT_CONTEXT" get --raw='/readyz?verbose'
```

Expliziter Kontext ist notwendig, aber nicht ausreichend: Verifizieren Sie den API‑Endpunkt und den CA‑Fingerabdruck gegen vertrauenswürdige erwartete Werte. Sobald erstellt, binden Sie geschützte Operationen an die Workload‑Cluster‑UID und den Namespace, und verifizieren Sie die Workload‑kubeconfig unabhängig.

## Native Provider

Illustratives, festgepinntes CAPI‑Initialisierung, pending exakte CLI‑ und Artefakt‑Validierung:

```bash
clusterctl init --kubeconfig "$MGMT_KUBECONFIG" --kubeconfig-context "$MGMT_CONTEXT" \
  --core cluster-api:v1.14.4 --bootstrap kubeadm:v1.14.4 --control-plane kubeadm:v1.14.4
```

Untersuchen Sie Deployments, CRDs, Zertifikate, Provider‑Inventar und laufende Image‑IDs. Das verifizierte OpenKubes BYOH‑Provider‑Manifest und die Metadaten müssen aus einer genehmigten Revision stammen. Installieren Sie nicht stillschweigend upstream Superbrothers‑Assets, wenn OpenKubes‑Erweiterungen erforderlich sind. Release‑basierte und verifizierte‑Manifest‑Installationspfade bleiben Packaging‑Review‑Items; keine Release‑URL wird erfunden. Aktivieren Sie manuelle CSR‑Genehmigung (`MANUAL_CSR_APPROVAL=enable`) über die verifizierte Installationskonfiguration.

## Optionale In‑Place‑Erweiterungen

Native initial provisioning erfordert keine Upgrade‑Erweiterung. Geschützte Upgrades erfordern kompatible BYOH‑CRDs/Controller/Agents, genehmigte Autorisierungs‑Identitäten, namespace‑scope‑Ausführungs‑RBAC, Guard‑Registry und Policies, festgepinntes Extension‑ und Paket‑Lock, RuntimeSDK/InPlaceUpdates‑Gates bei anwendbaren CAPI‑Controllern und ExtensionConfig‑Entdeckung. Befolgen Sie die überprüfte Rollout‑Sequenz und Genehmigungen, insbesondere für bestehende Cluster.

`config/inplace/base` enthält Namespace, Guard, Extension, Webhooks, Hardening, ExtensionConfig und Paket‑Lock. Es ist keine eigenständige Bereitstellung: Images sind absichtlich unpinned und ein überprüfter Overlay muss Digests, vertrauenswürdige Registry, geschützte Namespaces und RBAC bereitstellen. Wenden Sie die Basis nicht direkt an.

Verifizieren Sie entdeckte Handler und tatsächliche Hook‑Antworten, fail‑closed‑Verhalten und negative Tests in einer dedizierten Testumgebung. Ready‑Deployments allein sind nicht ausreichend. Halten Sie Management‑ und Workload‑Credentials getrennt und etablieren Sie unabhängige Backup‑ und Restore‑Tests. Guard‑Produktions‑Sicherheit bleibt NO-GO.

## Bereitschafts‑Checkliste

- [ ] Management‑Endpoint, CA, Kontext und Kubernetes‑Kompatibilität verifiziert
- [ ] CAPI und kubeadm‑Provider, BYOH‑CRDs/Controller und Zertifikatsdienste bereit
- [ ] Genehmigte Bilder und Agenten überprüft; CSR-Richtlinie konfiguriert
- [ ] Externe Host-Konnektivität überprüft; Anmeldeinformationen geschützt
- [ ] Backup- und Wiederherstellungsstrategie etabliert
- [ ] Falls Erweiterungen aktiviert sind: Overlay, Feature-Gates, Registry, Grants/RBAC, Hooks und negative Tests überprüft

Management-Move/Pivoting, Same-Plane und Disaster Recovery bleiben separate Validierungsmeilensteine.

Referenzen: [Getting Started](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/getting_started.md), [Upgrade runbook](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/inplace-upgrade.md), [Base manifests](https://github.com/openkubes/ok-baremetal-byoh/tree/80755cca5dda827e99347701d8950489d146c337/config/inplace/base).
