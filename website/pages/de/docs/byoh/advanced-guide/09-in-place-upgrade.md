# 09 – In-Place Upgrade

## Geschütztes CLI-Upgrade mit v1.2.0

Die [CLI-Kurzanleitung](https://github.com/openkubes/ok-cluster/blob/d1484039e27f76c50884c070b75c36a9f11c861f/README.md#quickstart--bring-your-own-hosts-byoh) beschreibt `ok upgrade run` und `ok upgrade verify`. Qualifiziert ist das Upgrade von Kubernetes v1.36.6 auf v1.36.7 für einen Workload mit drei Control-Plane-Knoten, einem Worker und einem vorkonfigurierten TCP-Frontend für die API. Prüfen Sie den Plan für den ausgewählten Cluster und die Zielversion. Die Laufzeit prüft Identitäten und Zustand, erzwingt weiterhin den Guard-Schutz und entzieht nach erfolgreicher Verifikation die temporären Upgrade-Berechtigungen.

Falls das Upgrade stoppt, sichern Sie die Nachweise und folgen Sie der Fehlerdiagnose der Version. Schlägt die Prüfung des Cilium-Zugriffs auf Secrets fehl, prüfen und korrigieren Sie Cilium über das [ursprüngliche Verwaltungsverfahren](https://github.com/openkubes/ok-lab/blob/291b9998d3f037bb148a3497f9c37a048c145316/docs/cilium-upgrade.md#remediate-an-existing-installation-that-fails-the-secret-access-check), bevor Sie den Vorgang erneut ausführen.

## Historischer Laborablauf mit nativer Cluster API

Die folgenden Abschnitte beschreiben das Upgrade von v1.36.6 auf v1.37.2 mit CAPI v1.14.4, das am 24. November 2026 in einem Labor mit fünf Hosts erprobt wurde. Die Artefakte und offenen Prüfungen gehören zu diesem Lauf.

[![Controlled upgrade sequence](images/upgrade.svg)](images/upgrade.svg)

## Voraussetzungen und Gates

Überprüfen Sie die geprüfte Paket-Sperre, Image-Digests und Agent-Binärdatei; kompatibles CNI; Management-/Workload-Identität; gesunden Baseline- und UID-Snapshot; unabhängig gespeicherte etcd-Backup mit Wiederherstellungsüberprüfung; entdeckte Runtime Extension und tatsächliches Hook-Verhalten; konfiguriertes vertrauenswürdiges Registry, geschützter Namespace und fail-closed Guard; scoped Drainer-Credentials; Autorisierungsidentitäten; KCP Surge Zero; und vollständige anwendbare Test-Suiten. Der neueste Agent von PR #40 muss unabhängig verifiziert und im nächsten Lab-Lauf validiert werden, nicht als im historischen Lauf getestet beschrieben.

## Deklarieren und autorisieren Sie die Absicht

Eine Genehmigung ist an die KCP- oder MachineDeployment-UID und die genauen Quell-/Zielversionen gebunden, mit einer definierten Ablaufzeit. Verwenden Sie eine Genehmigung pro Ziel, ohne machineUID; sich überschneidende gültige Genehmigungen verursachen Mehrdeutigkeit und Ablehnung. Trennen Sie Approver- und Initiator-Identitäten. Überprüfen Sie generierte Genehmigungen vor Erstellung und Anspruch. Genehmigungsablauf autorisiert nicht die Entfernung von Schutz oder destruktive Wiederherstellung.

Der autorisierte Initiator ändert zuerst die KCP-Version, dann die Worker-MachineDeployment-Template-Version erst nach Abschluss der Control-Plane. Verwenden Sie resourceVersion-gebundene Änderungen und die geprüften Verfahren des Repositories. Es wird kein bedingungsloses Patch-Kommando bereitgestellt, da Identitäts- und Genehmigungsprüfungen wesentlich sind.

## Host-Ausführung

RuntimeSDK-Hooks bewerten In-Place-Eignung. Nicht unterstützte Änderungen können zu CAPI-Ersatzversuchen führen; das konfigurierte Guard muss nicht autorisierte Fallbacks ablehnen. Die Extension überprüft die Machine/ByoMachine/ByoHost-Kette, wartet auf die explizite Host-Zulassung, drainiert unter Beachtung von PDBs und fordert die Ausführung an. Der Agent speichert Checkpoints, verifiziert Paket-Hashes, aktualisiert kubeadm und kubelet und meldet beobachtete Versionen. Die Extension verifiziert den Node unabhängig und uncordons nach Erfolg.

CAPI wählt den nächsten geeigneten Machine; der Operator muss prüfen, welcher Host ausgewählt wird, nicht die Auswahl durch Löschen-Annotationen erzwingen. Control Planes gehen vor Workers. Genehmigen Sie genau einen Host und warten Sie auf verifizierten Abschluss, bevor Sie fortfahren. Die Ein-Host-zu-einem-Zeitprüfung ist kein atomarer Lock.

## Operatives Tooling

Das Repository stellt `hack/inplace/preflight.sh`, `progress.sh`, `host-step.sh`, `uids.py`, `monitor.sh`, `netcheck.sh`, `render_grant.py` und `etcd-snapshot.sh` bereit. Verwenden Sie die dokumentierten Argumente und die explizite Identitätsumgebung im gepinnten Runbook, nicht inferierte Aufruf-Flags. Untersuchen Sie die tatsächliche Hook-Antwort vor der Genehmigung eines Hosts. Stoppen Sie bei unerwarteter Ablehnung, inkonsistenten Versionen, ungesunden etcd, fehlgeschlagener Readiness oder Evidenz-Mismatch.

## HITL versus HOTL

Manuelle Host-Freigaben (HITL) wurden validiert. Plan-level Authorization mit automatischer Host-Freigabe (HOTL) bleibt bis E2E Validierung ausstehend. Zukünftige Automatisierung muss Serialisierung, aktuelle Genehmigungsgültigkeit, Gesundheits- und Identitätsgates, explizite Stoppbedingungen und dauerhafte Audit-Evidenz erzwingen. Sie darf nicht einfach alle Hosts im Voraus annotieren.

Referenzen: [Runbook](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/inplace-upgrade.md), [Executed E2E protocol](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/scaleway-kubeadm-e2e/inplace-upgrade-testprotocol.md). <!-- provider-neutrality: allow (link to the labeled Scaleway E2E evidence protocol) -->
