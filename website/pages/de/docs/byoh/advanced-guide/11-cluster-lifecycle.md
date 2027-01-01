# 11 – Cluster-Lebenszyklus

**Reifegrad: native reset dokumentiert; erweiterter Host-Wiederverwendungs-Workflow wartet auf E2E Validierung.** Dieses Kapitel definiert den vorgeschlagenen Vertrag, nicht ein genehmigtes destruktives Runbook.

[![Host-Wiederverwendungs-Lebenszyklus](images/host-reuse.svg)](images/host-reuse.svg)

## Kontrollierter Lebenszyklus-Ausgang

Der geschützte Namespace blockiert die Erstellung/Entfernung von Machine und KCP/MD. Das dokumentierte Decommission-Verfahren erfordert die Bestätigung, dass keine aktive Aktualisierung läuft, eine explizite Plattform-Admin-Autorisierung, das Entfernen des Namespace aus dem vertrauenswürdigen Registry und das Rollback des Guard, anschließend das Entfernen des Schutzlabels und die Verifizierung, dass eine beabsichtigte serverseitige Dry‑Run‑Löschung zugelassen ist. Das Entfernen des Labels allein entfernt den Schutz nicht. Prüfen Sie die Ablaufzeit des Grants und laufende Operationen vor dem Decommission. Bewahren Sie unabhängige Backups vor destruktiver Arbeit auf. Das Verfahren wurde noch nicht vollständig im geplanten Host-Wiederverwendungs-E2E validiert.

## Native Reset versus Unregister

Das Löschen einer autorisierten Machine fordert ein Reset an. Der Agent führt kubeadm reset und die entsprechende Deinstallation durch, meldet dann die Reset‑UID; der Controller gibt die Zuordnung frei. Die Machine‑Löschung wartet auf den Abschluss des Resets. Ein freier ByoHost bleibt registriert. Unregister oder Stoppen des Agents vor dem Reset ist nicht zulässig, wenn der Reset abgeschlossen werden muss. Die genaue hochrangige Unregister‑Operation muss daher möglicherweise die Aufräumarbeiten orchestrieren, bevor die Einschreibung entfernt wird; das konzeptionelle Lifecycle‑Label ist keine wörtliche Befehlssequenz.

Nach der Freigabe stoppt oder entfernt ein genehmigtes Unregister‑Workflow den Agent, löscht den freien ByoHost und behandelt Bootstrap‑Ressourcen sowie lokale Anmeldeinformationen. Vorher ausgestellte Zertifikate können bis zum Ablauf gültig bleiben. Das Löschen eines ByoHost allein widerruft das Zertifikat nicht und verhindert nicht, dass ein laufender Agent sich erneut registriert.

## Cleanup und Host-Wiederverwendung

Definieren Sie eine erlaubte saubere Basis für Kubernetes‑Pakete, Laufzeitdaten, CNI‑Restanten, etcd‑Daten, kubeconfigs, Einschreibungs‑Credentials, Dienste und Netzwerkkonfiguration. Unterscheiden Sie erwartete beibehaltene Infrastruktureinstellungen und Benutzerdaten von Cluster‑Restanten. Vermeiden Sie generische destruktive Bereinigungsskripte. Validieren Sie die Basis unabhängig, bevor Sie eine neue Einschreibung vornehmen.

Der vorgeschlagene nächste E2E ist: unabhängiges Backup; kontrolliertes Decommission; autorisierte Aufräumarbeiten und Reset; Unregister; überprüfte Bereinigung; Basisprüfungen; Reprovisionierung auf derselben physischen/virtuellen Infrastruktur; Verifizierung des neuen Agents von PR #40; Bereitstellung von v1.36.6; Ausführung eines gated automatisierten Upgrades zu v1.37.2 erst nach Erfüllung der HOTL‑Sicherheitsanforderungen. Wiederverwendung bewahrt die Infrastruktureidentität, nicht die Kubernetes‑Objekt‑UIDs des entfernten Clusters. Erfassen Sie neue UIDs als nächste Upgrade‑Basis.

## Optionale Infrastruktur-Neubau

Zerstören/Neuaufbauen gehört zu externen Infrastruktur‑Tools, nicht zu BYOH. Es erfordert eine separate Autorisierung und Entscheidung zur Datenaufbewahrung. Management‑Move/Pivoting und Disaster‑Recovery folgen als separate Validierungsmeilensteine.

References: [Host lifecycle](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/host_lifecycle.md), [In-place runbook](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/inplace-upgrade.md).
