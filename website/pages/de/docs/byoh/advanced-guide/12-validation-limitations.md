# 12 – Validierung und Grenzen

## Nachweise nach Prüfebene

Implementierung, Unit- und envtest-Abdeckung, containerbasierte Installer-CI, isolierte E2E-Tests auf realen Hosts und Produktionsreife sind getrennte Prüfebenen. Ein PASS auf einer Ebene belegt kein PASS auf einer anderen.

| Funktion | Nachweis und Reifegrad |
|---|---|
| Ubuntu 24.04 / 26.04, amd64 / arm64 | Dokumentierte Unterstützung durch den Standardinstaller und Container-CI |
| Kubernetes v1.36.6, v1.37.2 (Container-CI), Reihe v1.35 in Unit-Tests zum Versionsversatz | Dokumentierte Installer- und CI-Tests |
| CAPI-gesteuertes In-Place-Upgrade | Ein erfolgreicher E2E-Test auf fünf realen Hosts |
| Manuelle Host-Freigaben und Forward Recovery | In diesem Lauf erprobt |
| Automatisierte Host-Freigabe per HOTL | Validierung steht aus |
| Kontrollierte Host-Wiederverwendung und Außerbetriebnahme | Vollständiger E2E-Nachweis steht aus |
| Wechsel des Management-Clusters und Disaster Recovery | Eigener E2E-Nachweis steht aus |
| Produktionssicherheit des Guards | NO-GO, die Härtung ist unvollständig |

## E2E-Referenzlauf vom 24. November 2026

Der Lauf verwendete CAPI v1.14.4, drei Control-Plane-Knoten mit gestapeltem etcd und zwei Worker, Ubuntu 24.04.5, containerd 2.3.7 und Kubernetes v1.36.6 bis v1.37.2. Für Cilium 1.21.0-pre.4 galt eine auf das Labor begrenzte Ausnahme. Der Projektnachweis verzeichnet 5/5 Nodes im Zustand Ready, 20/20 unveränderte Machine-/ByoMachine-/ByoHost-/Node-UIDs, unveränderte etcd-Mitglieds-IDs, 3/3 funktionsfähige etcd-Mitglieder und keinen Austausch einer Machine. Das Projektbriefing nennt 70/70 netcheck PASS und 2.216 fehlerfreie API-Prüfungen während der Worker-Phase. Bei API-Prüfungen der Control Plane traten Fehler auf. Der Lauf belegt keinen unterbrechungsfreien Betrieb. Die gemessenen Worker-Zeiten sind Laborwerte ohne Leistungsgarantie.

Das veröffentlichte Protokoll dokumentiert Komponentenrevisionen und Hashes, einschließlich der Änderungen während der Wiederherstellung. Es unterscheidet tatsächlich eingesetzte Skripte von späteren Korrekturen. Unabhängig neu gebaute Artefakte waren im Labor bitgleich und blieben unsigniert. Der Agent aus PR #40 wurde nach dem Lauf integriert und gehört nicht zu den historisch validierten Artefakten.

## Bekannte Sicherheits- und Betriebsgrenzen

Die aktuelle Dokumentation zur Host-Registrierung nennt weitreichende Secret-Leserechte, ungebundene Bootstrap-Token, Hostnamenkollisionen, Beschränkungen bei der Erneuerung und fehlenden Einzelwiderruf von Clientzertifikaten. Zu den Grenzen des Guards gehören die Umgehung durch privilegierte Administratoren, Risiken durch Schreibrechte im Schutz-Namespace, vertrauenswürdige Initiatoren und eine nicht atomare Serialisierung pro Host. Ein Produktionsbetrieb setzt Sicherheitshärtung und unabhängige Prüfung voraus. Die Ergebnisse enthalten keine allgemeine Zertifizierung für Hypervisoren, gemischte Architekturen, Air-Gap-Umgebungen oder Workloads.

## Nächste Validierungsschritte

Führen Sie die relevanten vollständigen Labortests aus (`tests/run.sh` im Laborkontext, Pfad und Umfang bestätigen). Validieren Sie die Kompatibilität stabiler Cilium-Versionen und pinnen Sie die Artefakte. Automatisieren Sie den Nachweis der tatsächlich ausgeführten Skripte und prüfen Sie Agent #40. Erproben Sie kontrollierte Außerbetriebnahme und Host-Wiederverwendung mit unabhängigen Backups, anschließend HOTL, Wechsel des Management-Clusters und Disaster Recovery. Protokollieren Sie fehlgeschlagene Tests und Abweichungen mit ihrem tatsächlichen Ergebnis.

## Dokumentationsprüfung

Claude soll alle CLI-Flags, Manifeste, Provider-Pakete und Template-Variablen gegen den gepinnten Code prüfen, Platzhalter auflösen, Providerneutralität und SVG-Links überprüfen, Sicherheitsaussagen prüfen und Ausführungsbeispiele in einer isolierten Umgebung nachvollziehen. Eine Codex-Prüfung ist nicht erforderlich. Merge und Veröffentlichung erfordern ausdrückliche Freigabe.

Quellen: [README](https://github.com/openkubes/ok-baremetal-byoh/blob/562f7e4cbaee6cdf935a17107e9bfce75b9d8d46/README.md), [E2E-Protokoll](https://github.com/openkubes/ok-baremetal-byoh/blob/562f7e4cbaee6cdf935a17107e9bfce75b9d8d46/docs/scaleway-kubeadm-e2e/inplace-upgrade-testprotocol.md), [Host-Registrierung](https://github.com/openkubes/ok-baremetal-byoh/blob/562f7e4cbaee6cdf935a17107e9bfce75b9d8d46/docs/host_registration.md). <!-- provider-neutrality: allow (link to the labeled Scaleway E2E evidence protocol) -->
