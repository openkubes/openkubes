# 03 – Infrastruktur-Anforderungen

Virtuelle Maschinen und physische Server sind gleichwertige Bereitstellungsziele. Hypervisor- und Hardwarebeispiele sind potenzielle Umgebungen, keine zertifizierten Plattformen. Docker-Hosts sind für Entwicklung und Tests gedacht. Der Operator stellt vorhandene Linux-Hosts und Netzwerkverbindungen bereit.

[![Infrastrukturbereitschaft](images/infrastructure-readiness.svg)](images/infrastructure-readiness.svg)

## Betriebssystem und Dimensionierung

Der dokumentierte Standard-Installer unterstützt Ubuntu 24.04 und 26.04 auf amd64 und arm64. CI-Übungen führen Kubernetes v1.36.6 und v1.37.2 in containerbasierten Tests durch; die v1.35-Linie erscheint nur in Version-verschiebungs-Unit-Tests (z. B. v1.35.0 und v1.35.9), nicht als container-getestetes Upgrade-Ziel. Dies impliziert keine reale Host-Upgrade-Abdeckung für alle Kombinationen. Benutzerdefinierte Installer erfordern separate Kompatibilitätsvalidierung.

Illustrative Lab-Dimensionierung pro Host: 4 CPU-Kerne, 8 GiB RAM, 80 GiB SSD. Diese sind keine erzwungenen Mindestwerte. Dimensionieren Sie für Workloads und Systemüberhead; stellen Sie eine niedrige Latenz, zuverlässige etcd-Speicherung sicher. Ein zweihosptiges Lab verwendet einen Control Plane und einen Worker; die fünf-host HA-Referenz nutzt drei gestapelte Etcd-Control-Pläne und zwei Workers, ohne Management- und externe Load‑Balancing-Kapazität.

## Runtime und OS-Baseline

Der Standard-Installer installiert containerd 2.3.7 und runc 1.5.2 (dokumentierte Standards), Kubernetes-Pakete in der gewünschten Version, cri-tools und systemd cgroups. Er konfiguriert Swap, Kernelmodule und Sysctls. Konfliktierende Distributionspakete (`containerd`, `containerd.io`, `docker.io`, `runc`) führen zu Fehlern. Bestehende Runtime-Konfigurationen müssen überprüft werden. Der Operator übernimmt die OS-Vorbereitung und Firewallregeln.

## Konnektivität und Identität

Der Agent muss die Management‑API über verifiziertes TLS erreichen. Workload-Hosts benötigen einen stabilen Workload‑API-Endpunkt und CNI-spezifische Konnektivität. Stellen Sie DNS, nicht überlappende Netzwerkbereiche, geeignete MTU, eingeschränkte Firewallpfade, Zugriff auf Artefakt-Repository und synchronisierte Uhren sicher. Standard‑Kubernetes‑Ports umfassen TCP 6443, 2379–2380 und 10250; weitere Komponenten‑ und NodePort/CNI‑Ports hängen von der Konfiguration ab. Exponieren Sie diese nicht willkürlich. Siehe Kapitel 7.

Verwenden Sie eindeutige, kleine, DNS‑kompatible Hostnamen innerhalb des Registrierungs‑Namespaces; global eindeutige Namen sind empfohlen. Prüfen Sie Root‑Zugriff und Vertrauensannahmen. Hosts benötigen konfigurierten Zugriff auf Kubernetes‑Pakete, Runtime‑Releases, OS‑Abhängigkeiten und Container‑Images; Mirrors und disconnected Deployments erfordern separate Validierung.

## Read‑Only‑Inspektion

```bash
cat /etc/os-release
uname -m
dpkg --print-architecture
hostnamectl --static
nproc
free -h
lsblk
df -h /
timedatectl status
ip -brief address
ip route
swapon --show
```

## Bereitschafts‑Checkliste

- [ ] Unterstütztes OS und CPU-Architektur
- [ ] Angemessene Rechenleistung, Speicher und RAM
- [ ] Eindeutiger Hostname, DNS und synchronisierte Uhr
- [ ] Management‑API erreichbar mit vertrauenswürdigem TLS
- [ ] Workload‑Netzwerk und Firewallpfade überprüft
- [ ] Kompatible Runtime‑Baseline und Artefaktzugriff
- [ ] Administrativer Zugriff und Hostvertrauen überprüft
- [ ] Vorheriger Cluster‑Status, Anmeldeinformationen, Backups und Wiederherstellung überprüft

Diese Prüfungen stellen keine vollständige automatisierte Preflight dar.

Referenzen: [README](https://github.com/openkubes/ok-baremetal-byoh/blob/562f7e4cbaee6cdf935a17107e9bfce75b9d8d46/README.md), [Installer](https://github.com/openkubes/ok-baremetal-byoh/blob/562f7e4cbaee6cdf935a17107e9bfce75b9d8d46/docs/installer.md), [Getting Started](https://github.com/openkubes/ok-baremetal-byoh/blob/562f7e4cbaee6cdf935a17107e9bfce75b9d8d46/docs/getting_started.md).
