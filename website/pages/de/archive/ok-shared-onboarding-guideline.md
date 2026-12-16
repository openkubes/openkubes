# Leitlinien für das Onboarding: ok-shared Cluster — Provisioning und Central Grafana

> **Language convention:** Dies ist die maßgebliche EN-Version für das Repository (`docs/ok-shared-onboarding-guideline.md`). Eine deutsche Übersetzung wird in Confluence veröffentlicht.

**Scope:** Dieses Dokument definiert die implementation guardrails für die Bereitstellung des `ok-shared`-Clusters und den Einsatz von Central Grafana als ersten gemeinsamen Plattformservice. Es trifft keine neuen architektonischen Entscheidungen – diese bleiben in **ADR-Platform-020 (Shared Platform Services)** und **ADR-Platform-018 (Observability Capability)**. Diese Richtlinie lebt eine Ebene darunter: Implementierungsprofil und Providerwerte.

*Audience:** Engineers onboarding to ok-shared, ohne Teil der ADR-020 Review gewesen zu sein.

**Wahrheitsquelle für Aufgaben:** Jira-Ticket OK-81. Diese Richtlinie dupliziert nicht ihre Aufgabenliste oder Annahmekriterien – sie fügt die Leitplanken und Plattform-lokales Wissen hinzu, von dem das Ticket ausgeht.

> **Compliance note:** ok-shared ist ein interner Plattformcluster. Nicht extern ohne explizite Ingressentscheidung pro ADR-010 aussetzen.

---

## Teil A — Was bereits entschieden wurde (nicht verhandelbar)

Diese Entscheidungen stammen von ADR-Platform-020 (Status: *Accepted*, 2026-07-15) und ADR-Platform-018 (Status: *Accepted*). Es sind Vertragsentscheidungen. Sie implementieren innerhalb dieser Leitplanken; Sie besuchen sie nicht erneut. Wenn irgendetwas in Ihrem Implementierungspfad mit einem dieser Punkte zusammenfällt, stoppen und lesen Sie Teil C.

1. **ok-shared dient Clustern; ok-mgmt steuert sie.** ok-mgmt besitzt Crossplane, CAPI und XRDs — es bietet und verwaltet Clusterlebenszyklus. ok-shared Hosts Dienste, die von allen registrierten Clustern verbraucht werden: Identität, Speicher, Registrierung und Beobachtungsfähigkeit Föderation. nie gemeinsame Dienste auf ok-mgmt bereitstellen und niemals Clusterkontrolllogik auf ok-shared ausführen.

2. **Central Grafana ist streng additiv.** Jeder Cluster behält seinen eigenen Pro-Cluster-Beobachtbarkeitsstack und alle fünf ADR-018 Garantien. Central Grafana fügt eine globale Ansicht über pro-Cluster Prometheus via Thanos hinzu – es ersetzt nichts. Abwesenheit oder Nichtverfügbarkeit von ok-shared muss alle Pro-Cluster-Stacks voll funktionsfähig lassen. Entfernen oder deaktivieren Sie keine Pro-Cluster Grafana Instanz.

3. **Alle Ok-Shared Integration Hooks sind Opt-In pro Implementierungsprofil.** Thanos sidecar/agent und Log Forwarding sind niemals Standard-On-Änderungen am per-Cluster Stack. Sie werden explizit pro Profil konfiguriert. Für dieses Onboarding stellen Sie das empfangende Ende (Central Grafana + Thanos Query) auf ok-shared ein – die Konfiguration pro-Cluster Sidecar ist ein separates Follow-up.

4. **ok-shared wird als Workload-Cluster unter ADR-013 registriert.** Es folgt dem gleichen Registrierungsvertrag wie alle anderen Cluster: ein Cluster, ein Name, eine Credential-Quelle. Das `ok-shared-kubeconfig` Secret lebt in `crossplane-system` auf ok-mgmt durch idempotent ersetzen Semantik.

5. **Der v1-Dienstsatz wird vom ersten echten Verbraucher festgelegt.** Für dieses Onboarding ist der erste Dienst Central Grafana (mit Thanos Query als Datenquelle). Der volle v1-Bereich (Keycloak, MinIO, Harbor, Secret Backend, Thanos, Central Grafana, Central OpenSearch/Loki) ist in ADR-020 definiert – aber Sie implementieren nur das, was jetzt benötigt wird.

---

## Teil B — Der Umsetzungspfad

Execute in dieser Reihenfolge: **provision the cluster first**, dann **bootstrap**, dann **register**, dann **install storage**, dann **deploy Central Grafana**. Grafana ohne laufenden Cluster ist kein nützlicher Ausgangspunkt.

### Plattform-lokaler Kontext (Providerwerte — frei einstellbar)

| Gegenstand | Wert | Anmerkung |
|---|---|---|
| Name des Clusters | `ok-shared` | Behoben durch ADR-020 Namensentscheidung |
| Hostknoten | `ok-infra` | Nur CPU-Knoten, ausreichend Kopffreiheit |
| API Server IP | automatisch zugewiesen | `make new` fragt live MetalLB-Zuweisungen ab und wählt die nächste freie IP (OK-83, fix); bei Bedarf mit `START_IP=` überschreiben |
| IP-Eingang | von der MetalLB automatisch zugewiesen | MetalLB findet die nächste freie IP; keine manuelle Konfiguration erforderlich |
| vSwitch | VLAN 4000, `192.168.100.0/24` | Aktiver vSwitch |
| KUBECONFIG (ok-infra) | `~/.kube/ok-infra.yaml` | Verwenden Sie `export KUBECONFIG=~/.kube/ok-infra.yaml` oder den `okb` Alias (Anm.: `okb` exportiert KUBECONFIG UND führt `kubectl get nodes` aus — führen Sie keine Argumente hinein) |
| KUBECONFIG (ok-shared) | `~/.kube/ok-shared.yaml` | Generiert von `make bootstrap`; nach dem Bootstrapping explizit gesetzt |
| Typ des Clusters | `TYPE=talos` (Interim) | `TYPE=shared` ist bei der Abnahme per ADR-020 definiert §5 — noch nicht im Ok-Cluster implementiert |
| Topologie | 1 CP + 3 Arbeitnehmer, HA=false | Ausreichend für v1 Dienstleistungen; HA ist eine Folgeentscheidung |
| Speicherklasse | `local-path` | ok-cluster installiert lokal-path-provisioner auf Talos Clustern über `make install-storage`; Longhorn wird nicht auf ok-shared in v1 verwendet |
| Thanos-Endpunkt (zukünftig) | Pro-Cluster Prometheus Sidecars → ok-shared Thanos Query | Sidecar-Konfiguration auf Pro-Cluster-Stacks ist außer Reichweite für dieses Onboarding |

### Schritt 1 — Bereitstellung des Clusters

> **Hinweis:** Die beiden hier früher benötigten manuellen Patches (NodeSelector und Endpoint IP) sind veraltet. OK-82 und OK-83 werden fixiert (ok-Cluster Commits `89d3001`, `606f35b`, 2026-07-16): `make new` ehrt `NODE=` und fragt Live MetalLB-Zuweisungen auf ok-infra für die nächste kostenlose IP ab.

```bash
export KUBECONFIG=~/.kube/ok-infra.yaml
cd ~/temp/kubernauts/ok/ok-cluster

make new CLUSTER=ok-shared TYPE=talos HA=false WORKERS=3 NODE=ok-infra
```

**Vor dem Bootstrapping überprüfen:**

```bash
grep -E "endpoint|nodeSelector" ok-shared/cluster-config.yaml
# expected: nodeSelector: ok-infra, endpoint = next free IP in the MetalLB pool
```

Wenn ok-infra zum Gerüstzeitpunkt nicht erreichbar ist, druckt `make new` eine WARNUNG und fällt in den lokalen Zustand zurück – in diesem Fall überprüfen Sie die Zuweisungen manuell (`kubectl get svc -A | grep LoadBalancer`) oder übergeben `START_IP=<ip>` explizit. Ein explizit konfigurierter Endpunkt, der mit einer bestehenden Zuweisung kollidiert, bricht jetzt mit einem Fehler ab, der den eigenen Dienst benannt.

Dann Bootstrap:

```bash
make bootstrap CLUSTER=ok-shared
# takes ~5 minutes; watches DataVolume imports and waits for all nodes Ready
```

### Schritt 2 — Speicher installieren

```bash
export KUBECONFIG=~/.kube/ok-shared.yaml
make install-storage CLUSTER=ok-shared
# installs local-path-provisioner and sets it as default StorageClass
```

### Schritt 3 — Ingress installieren

```bash
make install-ingress CLUSTER=ok-shared
# installs Traefik as ok-ingress; MetalLB on ok-infra assigns the ingress IP automatically
```

Beachten Sie die ingress IP von der Ausgabe - Sie werden es für DNS-Einträge später benötigen.

### Schritt 4 — Ok-shared auf ok-mgmt registrieren (ADR-013)

```bash
kubectl --kubeconfig ~/.kube/ok-mgmt.yaml create secret generic ok-shared-kubeconfig \
  --from-file=kubeconfig=$HOME/.kube/ok-shared.yaml \
  --namespace crossplane-system \
  --dry-run=client -o yaml | kubectl --kubeconfig ~/.kube/ok-mgmt.yaml apply -f -
```

Idempotent ersetzen Semantik: Sicher wieder laufen, wenn das Geheimnis bereits existiert.

### Schritt 5 — Zentrales Grafana bereitstellen

Central Grafana auf ok-shared ist eine eigenständige Grafana-Instanz. Sie bietet die globale Cross-Cluster-Ansicht via Thanos Query als Datenquelle – dass Datasource in einer Follow-up konfiguriert wird, sobald pro Cluster Prometheus Sidecars bereitgestellt werden.

```bash
export KUBECONFIG=~/.kube/ok-shared.yaml

helm repo add grafana https://grafana.github.io/helm-charts
helm repo update

helm install central-grafana grafana/grafana \
  --namespace monitoring \
  --create-namespace \
  --set persistence.enabled=true \
  --set persistence.storageClassName=local-path \
  --set 'adminPassword=<your-password>' \
  --set service.type=ClusterIP
```

> **zsh Fallstrick:** Verwenden Sie einzelne Anführungszeichen um `adminPassword`, wenn das Passwort `!` enthält — zsh interpretiert `!` in doppelten Anführungszeichen als Historienerweiterung und wird mit `zsh: no such file or directory` fehlschlagen.

> **Chart-Deprekationswarnung:** Das `grafana/grafana`-Diagramm kann `WARNING: This chart is deprecated` drucken. Dies ist eine bekannte Upstream-Warnung und hat keinen Einfluss auf die Funktionalität. Beachten Sie es und bewegen Sie sich weiter.

**Überprüfen:**

```bash
kubectl get pods -n monitoring
kubectl get pvc -n monitoring
# PVC must be Bound before Grafana is functional
```

**Zugang (Port-Forward für jetzt; Ingress pro ADR-010 ist ein Follow-up):**

```bash
export POD_NAME=$(kubectl get pods --namespace monitoring \
  -l "app.kubernetes.io/name=grafana,app.kubernetes.io/instance=central-grafana" \
  -o jsonpath="{.items[0].metadata.name}")
kubectl --namespace monitoring port-forward $POD_NAME 3000
# open http://localhost:3000 — login: admin / <your-password>
```

Grafana startet ohne eine konfigurierte Datenquelle – das wird erwartet. Der Thanos Query-Endpunkt ist ein Follow-up.

### Reißen (zur Wiederaufbereitung oder Prüfung)

```bash
# 1. Delete the cluster (cleans up VM-disk PVs on ok-infra Longhorn)
make teardown CLUSTER=ok-shared

# 2. Deregister from ok-mgmt (OK-62): removes kubeconfig secret + ProviderConfig
make unregister-cluster CLUSTER=ok-shared

# 3. Clean up local kubeconfig
rm ~/.kube/ok-shared.yaml
```

`make unregister-cluster` lehnt ab, wenn Releases immer noch auf die ProviderConfig des Clusters verweisen — zuerst die Claims löschen oder mit `FORCE=true` überschreiben.

### Bekannte Fallstricke

- **nodeSelector (OK-82, fixed 2026-07-16):** `make new` ehrt jetzt `NODE=ok-infra` (alias für `NODE_SELECTOR=`). Kein manueller Patch nötig. Ohne `NODE=` werden Talos-Cluster immer noch auf ok-gpu voreingestellt – übergeben Sie ihn explizit für ok-shared.
- **IP-Zuordnung (OK-83, fixed 2026-07-16):** `make new` fragt live MetalLB-Zuweisungen auf ok-infra ab und weist die nächste wirklich freie IP zu; Kollisionen abbrechen mit einem Fehler. Eine manuelle Überprüfung ist nur erforderlich, wenn die WARNUNG über einen nicht erreichbaren Managementcluster angezeigt wird (fallback zum lokalen Zustand).
- **zsh Historienerweiterung:** Ein-Zitat des `adminPassword`-Wertes, wenn es `!` enthält. Doppelte Anführungszeichen verursachen `zsh: no such file or directory`.
- **Grafana Chart-Deprekationswarnung:** Erwartet, nicht blockierend. Beachten Sie es und bewegen Sie sich weiter.
- *Traefik EXTERNAL-IP `<pending>`:** Expected inside the Talos cluster — traffic reaches Traefik via the RKE2-side `ok-shared-ingress` MetalLB-Service, nicht über einen clusterinternen LoadBalancer.
- **KUBECONFIG-Kontext:** ok-Cluster erzeugt `~/.kube/ok-shared.yaml` während des Bootstraps. Setzen Sie `export KUBECONFIG=~/.kube/ok-shared.yaml` explizit nach dem Bootstrapping – die Shell-Aliasen (`okb`, `okm`, `okt`) zielen auf andere Cluster und werden bei Verwendung fehlleitende Befehle ausführen.

---

## Teil C — Die Stop-Regel (eine Eskalationsentscheidung)

Dies ist kein Verbot – es ist Entscheidungslogik: Es sagt Ihnen, *welche* von zwei Pfaden für die vorliegende Änderung gelten. Die Grenze zwischen "einfach tun" und "eskalieren zuerst" ist die Vertragslinie aus ADR-001: **Provider Werte sind Ihre; Verträge nicht.**

**Frei einstellbar (Provider-Werte / Implementierungsdetails):**

- IPs, Node-Zuweisungen, Namespace-Namen, Replikationszählungen, Resource Requests/Limits
- Helm Diagrammwerte, Speicherklassennamen, Aufbewahrungseinstellungen
- Grafana Dashboard-Konfiguration, Datenquellen-URLs, Alarmempfängerendpunkte
- Alles, was die Jira-Tickets als Aufgabe markieren

**Stop und eskalieren (Vertragsberührung → ADR-Änderung + Drei-Wege-Überprüfung):**

- ** Entfernen oder Deaktivieren einer pro-Cluster-Grafana-Instanz** zugunsten von ok-shared — dies ist eine ADR-018-Änderung nach den ADR-017-Hüllkurvenregeln; ADR-020 §4 gibt ausdrücklich an, dass dieser ADR keine Berechtigung zur Schwächung bestehender Garantien gewährt
- **Bearbeitung eines Ok-Shared Hook Default-on** auf dem Pro-Cluster-Stack (Thanos Sidecar, Log Forwarder, Central OIDC) — Opt-in pro Profil ist eine Entscheidung auf Vertragsebene
- **Ergänzen eines neuen v1-Dienstes** nicht in der ADR-020-Diensttabelle — neue Dienste erfordern, dass der Vertrag über Shared Platform Services zuerst geschrieben wird (prüfbare Garantien nach der Plattformmethode)
- ** Bereitstellung von Diensten auf ok-mgmt**, die auf ok-shared gehören (Identität, Registrierung, Objektspeicherung) — die Kontroll-/Servicegrenze ist eine entschiedene Trennung
- **exposing ok-shared services extern** without an ingress decision per ADR-010

**Wie eskalieren:** Öffnen Sie die Diskussion mit einer kurzen schriftlichen Problemstellung, die auf die jeweilige ADR-Klausel verweist, und führen Sie sie durch die Überprüfungscheckliste in `docs/platform-engineering-method.md`. Die Plattformregel gilt für uns ebenso wie für die von uns erstellten Workloads: Jeder kann argumentieren; der Vertrag ändert sich nur durch eine überprüfte Entscheidung.

**Der Test:** Würde Ihre Änderung überleben ersetzt Grafana Helm Diagramm mit einem anderen Diagramm, ohne dass jemand bemerkt? Dann ist es ein Provider-Wert - fahren Sie fort. Würde die Änderung erfordern das Berühren der per-Cluster-Stack oder Entfernen einer ADR-018 Garantie? Dann berührt sie einen Vertrag – eskalieren.

---

*Language convention: EN-first - dies ist die maßgebliche Version. Deutsche Übersetzung veröffentlicht in Confluence. Rezensionen folgen dem Drei-Wege-Prozess (Arash / Claude / GPT) vor dem Commit.*
