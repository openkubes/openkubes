# 09 – In-Place Upgrade

Der Referenzpfad ist Kubernetes v1.36.6 zu v1.37.2 unter CAPI v1.14.4. Er wurde in einem fünf-Host-DEV/E2E Labor am 24 November 2026 ausgeführt. Die aktuelle Guard-Sicherheitsprüfung ist NO-GO für die Produktion. Schließen Sie keine Unterstützung für beliebige Upgrade-Pfade oder CPU/OS-Kombinationen ab.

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

Referenzen: [Runbook](https://github.com/openkubes/ok-baremetal-byoh/blob/562f7e4cbaee6cdf935a17107e9bfce75b9d8d46/docs/inplace-upgrade.md), [Executed E2E protocol](https://github.com/openkubes/ok-baremetal-byoh/blob/562f7e4cbaee6cdf935a17107e9bfce75b9d8d46/docs/scaleway-kubeadm-e2e/inplace-upgrade-testprotocol.md). <!-- provider-neutrality: allow (link to the labeled Scaleway E2E evidence protocol) -->
