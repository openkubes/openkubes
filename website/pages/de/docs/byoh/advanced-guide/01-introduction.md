# 01 – Einführung

OpenKubes BYOH (Bring Your Own Host) ist ein Cluster API-Infrastrukturprovider zur Bereitstellung und Verwaltung von Kubernetes-Clustern auf bestehenden Linux-Hosts, egal ob es sich um **virtuelle Maschinen oder physische Bare-Metal-Server** handelt.

Im Gegensatz zu Infrastrukturprovidern, die Compute-Instanzen erstellen und verwalten, arbeitet BYOH mit Hosts, die bereits bereitgestellt wurden. Die Infrastrukturbereitstellung bleibt die Verantwortung des Operators und seiner gewählten Werkzeuge; Cluster API und OpenKubes BYOH verwalten den Lebenszyklus der Kubernetes-Knoten auf diesen Hosts.

> **Ihre Infrastruktur. Ihre Hosts. Ihr Kubernetes.**

## Infrastrukturunabhängigkeit

Ein Host kann über OpenTofu, Terraform, Ansible, eine Virtualisierungsplattform, ein Bare-Metal-Bereitstellungssystem oder einen bestehenden Betriebsprozess bereitgestellt werden. BYOH erfordert oder kontrolliert keinen bestimmten Cloud-Anbieter, Hypervisor, Hardwarehersteller oder Infrastrukturbereitstellungstool.

Sobald ein Host vorbereitet ist und sein BYOH-Agent sich bei einem Management-Cluster registriert hat, kann er in einem namespace-gebundenen BYOH-Kapazitätspool verfügbar gemacht werden. Cluster API kann dann geeignete Hosts gemäß den konfigurierten Selektoren und Lebenszyklusressourcen für Kubernetes Control-Plane- oder Worker-Machines zuweisen.

[![Infrastrukturunabhängigkeit: virtuelle Maschinen und Bare-Metal-Hosts](images/infrastructure-independence.svg)](images/infrastructure-independence.svg)

**Die Grenze ist beabsichtigt:** BYOH erstellt oder zerstört die zugrunde liegende VM oder den physischen Server nicht. Hostvorbereitung, Zugriff, Betriebssystemlebenszyklus und Infrastrukturdekommissionierung bleiben separate operative Verantwortlichkeiten.

## Ein Anbieter, zwei Infrastrukturtypen

Virtuelle Maschinen und Bare-Metal-Server sind erstklassige Bereitstellungsziele. Das gleiche CAPI- und BYOH-Ressourcenmodell gilt für beide, unter Berücksichtigung unterstützter Betriebssysteme, Architekturen, Konnektivität, Host-Agent-Voraussetzungen und operativer Einschränkungen.

Der Name des aktuellen GitHub-Repositorys, `ok-baremetal-byoh`, spiegelt seine Geschichte wider; er **beschränkt** den Provider nicht auf physische Hosts. Containerbasierte Hosts sind ebenfalls nützlich für Entwicklung und Tests, aber sie sind nicht das Produktionsbereitstellungsmodell, das in diesem Leitfaden beschrieben wird.

## Über die anfängliche Bereitstellung hinaus

OpenKubes erweitert den zugrunde liegenden BYOH-Provider um einen kontrollierten Kubernetes-In-Place-Upgrade-Pfad. Im validierten Upgrade-Workflow koordiniert Cluster API Änderungen, während eine OpenKubes Runtime Extension und der Host-Agent In-Place-Operationen durchführen und beobachten. Ein separates No-Replacement-Guard erzwingt Sicherheitsbeschränkungen rund um verbotene Ersetzungsaktionen und unautorisierte Änderungen.

Die Implementierung umfasst Paket- und Artefaktverifikation, hostlevel Approvals, Gesundheits- und Identitätsprüfungen, persistente Schritt-Checkpoints und Nachweis-Sammlung. Diese sind **spezifische Sicherheits- und Wiederherstellungsmechanismen**, keine Behauptung, dass jede Cluster-Topologie oder jedes Fehlerszenario getestet wurde.

Am 24 November 2026 hat das OpenKubes E2E-Labor erfolgreich einen fünfknotenigen Kubernetes-Cluster (drei Control-Plane-Knoten und zwei Worker) auf bestehenden Scaleway Bare-Metal-Hosts von v1.36.6 auf v1.37.2 ohne Ersetzung von Machines oder Hosts aktualisiert. Dies demonstriert den getesteten Pfad auf Bare Metal; es ist keine blanket production-readiness Garantie oder äquivalente E2E-Beweise für jede VM-Konfiguration. <!-- provider-neutrality: allow (names the validated Scaleway bare-metal E2E lab for the 24 Nov 2026 upgrade) -->

## Beabsichtigte Zielgruppe und Umfang

Dieses Handbuch richtet sich an Plattformingenieure, Kubernetes-Administratoren, Site Reliability Engineers und Entwickler, die OpenKubes BYOH direkt über **native Cluster API-Ressourcen, Kubernetes-Manifeste, `clusterctl` und `kubectl`** betreiben möchten. Die OpenKubes CLI ist nicht erforderlich.

Die folgenden Kapitel behandeln die Vorbereitung des Management-Clusters, die Hostregistrierung und Berechtigungen, die Bereitstellung von Workload-Clustern, das Netzwerk, den Betrieb, In-Place-Upgrades, Sicherheit und Wiederherstellung sowie das Host-Lebenszyklus-Management. Sie unterscheiden getestetes Verhalten, Implementierungsdetails, betriebliche Einschränkungen und geplante Funktionen.

## Projektreife

OpenKubes BYOH bleibt ein **Alpha‑Stage-Projekt**. Kompatibilität, Sicherheitsgrenzen, unterstützte Konfigurationen und Produktionsfähigkeit müssen für jede Bereitstellung bewertet werden. Das erfolgreiche In-Place-Upgrade E2E ist ein konkretes Meilenstein innerhalb dieses breiteren Reife-Kontexts.

Für Implementierungsdetails und betriebliche Einschränkungen siehe [Getting Started](https://github.com/openkubes/ok-baremetal-byoh/blob/562f7e4cbaee6cdf935a17107e9bfce75b9d8d46/docs/getting_started.md), [Host Registration and Permissions](https://github.com/openkubes/ok-baremetal-byoh/blob/562f7e4cbaee6cdf935a17107e9bfce75b9d8d46/docs/host_registration.md), [Host Lifecycle](https://github.com/openkubes/ok-baremetal-byoh/blob/562f7e4cbaee6cdf935a17107e9bfce75b9d8d46/docs/host_lifecycle.md) und das [In-Place Upgrade Runbook](https://github.com/openkubes/ok-baremetal-byoh/blob/562f7e4cbaee6cdf935a17107e9bfce75b9d8d46/docs/inplace-upgrade.md).
