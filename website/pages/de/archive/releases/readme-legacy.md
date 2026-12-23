# Release- und Deployment-Inventar

Das [Inventar](https://github.com/openkubes/openkubes/blob/main/docs/releases/inventory.json) ist die versionierte Referenz für OK CLI, den OKLab-Installer, Console, Observed State Producer, Helm-Charts und OK VM. Es beginnt mit der geprüften Release- und Shared-DEV-Historie vor Console RC.47. Die Confluence-Übersicht im OpenKubes-Bereich verlinkt auf die geprüfte Inventar-Revision und fasst deren aktuellen Stand zusammen. Zuerst wird das Inventar aktualisiert, danach die Übersicht.

## Meilensteine erfassen

| Meilenstein | Was erfasst wird | Wer ihn erfasst |
| --- | --- | --- |
| Zusammengeführt | Exakter Quell-Commit und seine Beziehung zum Standardbranch. Bei Builds aus einem PR-Head beide Commits festhalten, sofern ihre Git-Trees nachweislich übereinstimmen. | Komponentenverantwortliche |
| Veröffentlicht | Exakte Artefakt- und Plattform-Digests, Version oder Tag, Release-URL und Workflow-Nachweis. Signaturstatus und Registry-Abfrage getrennt erfassen. | Release-Verantwortliche |
| Qualifiziert | Ergebnis und Prüfumfang für das exakte Artefakt oder den Quellbaum. Bestandene und offene Prüfungen aufführen. | Qualifikationsverantwortliche |
| Ausgerollt | Bereinigte Umgebungskennung, Workload, unveränderliche Image-Referenz und Revision. Bei Ablösung oder Rollback die ursprüngliche und die nachfolgende Revision dokumentieren. | Umgebungsverantwortliche |
| Persönlich abgenommen | Ausdrückliches Ergebnis des Owners, exakte Verweise auf Deployments oder Releases, Abnahmeumfang und neutrale Nachweis-ID. Die Erlaubnis zum Testbeginn lautet `testing-approved`. | Abnahmeverantwortliche |

Für RC.47 einen Release-Eintrag anlegen, sobald der Quellstand feststeht. Das unveränderliche Artefakt nach der Veröffentlichung und den Deployment-Eintrag nach Prüfung der Live-Revision ergänzen. Die Abnahme erst erfassen, wenn der Owner ein Ergebnis meldet. Die aktuell aktiven Console- und Producer-Einträge bilden die Vergleichsbasis.

## Inventar aktualisieren

1. Die vorhandene Komponentenversion als Release-ID verwenden. Vollständige Commit- und SHA-256-Werte beibehalten. Neu enthaltene PRs mit der vorhergehenden Version derselben Tag-Reihe vergleichen, sofern diese ein Vorfahr ist. Nicht zuordenbare oder ungeprüfte Historie im jeweiligen Feld erläutern.
2. Veröffentlichung, Qualifikation, Deployment und Abnahme getrennt führen. Bei einem neuen Rollout die neue Revision ergänzen und nur den Status der bisherigen Revision aktualisieren. Ein erhaltenes Deployment-Template allein belegt keinen erfolgreichen historischen Rollout. Bei einer reinen Konfigurationsänderung an einer bestehenden Revision einen Eintrag unter `configurationChanges` beim betroffenen Deployment ergänzen und die Release- und Image-Referenzen beibehalten.
3. Datierte persönliche Nachweise, private Protokolle, lokale Pfade, interne Endpunkte, Zugangsdaten und andere geschützte Details in Engineering Evidence ablegen. Nachweise mit neutralen IDs wie `ee-shared-dev-vm-inventory-20` referenzieren. Das öffentliche Inventar enthält bereinigte Umgebungskennungen und eine knappe Abnahmezusammenfassung.
4. Historische Artefakte und Einträge bei ungeklärten Prüfungen beibehalten. `not-found` bedeutet, dass die Abfrage zum erfassten Zeitpunkt kein passendes Manifest oder keine passende Signatur gefunden hat. `unverified` bedeutet, dass der Status nicht nachgewiesen werden konnte. `checksum-only` hält die Integritätsprüfung fest, ohne eine Signatur zu bestätigen. Neue Nachweise mit einem nachvollziehbaren Commit nachtragen.
5. Beim Aktualisieren des Stands `inventoryAsOf` anpassen, lokal validieren und einen Dokumentations-PR öffnen. Die Confluence-Übersicht verlinkt die zusammengeführte Datei oder einen konkreten geprüften Commit. Sie führt keine unabhängig gepflegten Release-Statusfelder oder Freigaben.

## Console-Warnungen nach dem Rollout prüfen

Über die konfigurierten lokalen und föderierten Anmeldewege anmelden. Für beide die Authentifizierungsmethode am BFF-Sitzungsendpunkt bestätigen und `meta.freshness` sowie `meta.warnings` der authentifizierten Overview-Antwort zusammen mit der Cluster-Bereitschaft prüfen. Die Producer-Metadaten enthalten keine Warnungen, die der BFF nach Autorisierung und Cluster-Projektion ergänzt. Am betroffenen Evidence-Endpunkt den erwarteten Datenschutzhinweis prüfen. Mit einer isolierten Wiederholung oder den vorhandenen Vertragstests bestätigen, dass tatsächlich unvollständige Beobachtungen weiterhin `PARTIAL_DATA` melden. Bereinigte Zusammenfassungen der Antworten in Engineering Evidence ablegen.

## Lokal validieren

Die Abhängigkeit für den Validator in einer temporären virtuellen Umgebung installieren. Den Befehl im Release-Verzeichnis ausführen. Der Validator liest Inventar und Schema lokal und prüft Querverweise, eindeutige IDs, Deployment-Zuordnungen und Image-Digests.

```sh
python3 -m venv "${TMPDIR:-/tmp}/openkubes-release-inventory-venv"
"${TMPDIR:-/tmp}/openkubes-release-inventory-venv/bin/python" -m pip install 'jsonschema[format]==4.25.1'
"${TMPDIR:-/tmp}/openkubes-release-inventory-venv/bin/python" validate.py
```
