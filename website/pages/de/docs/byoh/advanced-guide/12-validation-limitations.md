# 12 – Validierung und Grenzen

## Unterstützter Umfang von v1.2.0

- Verwenden Sie den signierten Installer und die zugehörigen Release-Locks. Die [Installationsanleitung](https://github.com/openkubes/ok-cluster/blob/v1.2.0/docs/byoh-installation.md) nennt die unterstützten Plattformen und Voraussetzungen. Die [CLI-Kurzanleitung](https://github.com/openkubes/ok-cluster/blob/d1484039e27f76c50884c070b75c36a9f11c861f/README.md#quickstart--bring-your-own-hosts-byoh) beschreibt Ubuntu-24.04-Hosts auf AMD64 in einem privaten IPv4-Netz und die unabhängige Prüfung der SSH-Fingerprints.
- Die Infrastruktur bleibt in der Verantwortung ihres Betreibers. Trennen Sie Management- und Workload-Rollen, prüfen Sie Pläne für geschützte Lebenszyklusvorgänge und halten Sie exportierte Zugangsdaten vertraulich.
- Die Kubernetes-API zeichnet Audit-Ereignisse ab dem ersten Start lokal auf. Wenn Sie eine unabhängige Kopie benötigen, konfigurieren und prüfen Sie den separaten Collector mit verifizierter Identität. Unterbrochene Installationen oder Rückbauten setzen Sie über den dokumentierten CLI-Wiederherstellungspfad fort.
- Die [Nachweise für v1.2.0](https://github.com/openkubes/ok-cluster/releases/tag/v1.2.0) decken das geschützte Upgrade von v1.36.6 auf v1.36.7 mit drei Control-Plane-Knoten und einem Worker ab. Die unbeaufsichtigte Neuinstallation mehrerer Cluster über die öffentliche CLI ist noch nicht qualifiziert. Geschütztes Scale-out bleibt gesperrt. Allgemeine Snapshot-Wiederherstellung, Rollback, Disaster Recovery und Protected Cluster Move liegen außerhalb des unterstützten Umfangs.

## Historische Nachweise zur nativen Integration

Den ursprünglichen Prüfumfang und die Ergebnisse finden Sie in der [archivierten nativen Anleitung](https://github.com/openkubes/ok-baremetal-byoh/tree/562f7e4cbaee6cdf935a17107e9bfce75b9d8d46/docs/advanced-guide).

## E2E-Referenzlauf vom 24. November 2026

Der Lauf verwendete CAPI v1.14.4, drei Control-Plane-Knoten mit gestapeltem etcd und zwei Worker, Ubuntu 24.04.5, containerd 2.3.7 und Kubernetes v1.36.6 bis v1.37.2. Für Cilium 1.21.0-pre.4 galt eine auf das Labor begrenzte Ausnahme. Der Projektnachweis verzeichnet 5/5 Nodes im Zustand Ready, 20/20 unveränderte Machine-/ByoMachine-/ByoHost-/Node-UIDs, unveränderte etcd-Mitglieds-IDs, 3/3 funktionsfähige etcd-Mitglieder und keinen Austausch einer Machine. Das Projektbriefing nennt 70/70 netcheck PASS und 2.216 fehlerfreie API-Prüfungen während der Worker-Phase. Bei API-Prüfungen der Control Plane traten Fehler auf. Der Lauf belegt keinen unterbrechungsfreien Betrieb. Die gemessenen Worker-Zeiten sind Laborwerte ohne Leistungsgarantie.

Das veröffentlichte Protokoll dokumentiert Komponentenrevisionen und Hashes, einschließlich der Änderungen während der Wiederherstellung. Es unterscheidet tatsächlich eingesetzte Skripte von späteren Korrekturen. Unabhängig neu gebaute Artefakte waren im Labor bitgleich und blieben unsigniert. Der Agent aus PR #40 wurde nach dem Lauf integriert und gehört nicht zu den historisch validierten Artefakten.

## Grenzen der nativen Integration

Prüfen Sie vor der Übernahme der nativen Beispiele die Registrierungsberechtigungen, die Gültigkeitsdauer von Zugangsdaten und die Vertrauensgrenzen des Guards. Die Zuweisung innerhalb eines Namespace allein bietet keine Mandantenisolation. Die historischen Beispiele erteilen keine Freigabe, Host- oder Admission-Prüfungen zu umgehen oder destruktive Wiederherstellungsschritte auszuführen.

Quellen: [README](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/README.md), [E2E-Protokoll](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/scaleway-kubeadm-e2e/inplace-upgrade-testprotocol.md), [Host-Registrierung](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/host_registration.md). <!-- provider-neutrality: allow (link to the labeled Scaleway E2E evidence protocol) -->
