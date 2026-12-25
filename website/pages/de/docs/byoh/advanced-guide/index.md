# OpenKubes BYOH

## Betrieb mit v1.2.0

Installieren Sie den [signierten Universal Installer](https://github.com/openkubes/ok-cluster/releases/tag/v1.2.0) und prüfen Sie Prüfsumme und Build-Attestierung wie in der [Installationsanleitung](https://github.com/openkubes/ok-cluster/blob/v1.2.0/docs/byoh-installation.md) beschrieben. Für den Einstieg stehen der [Trainer](https://trainer.openkubes.org/) und die [CLI-Kurzanleitung](https://github.com/openkubes/ok-cluster/blob/d1484039e27f76c50884c070b75c36a9f11c861f/README.md#quickstart--bring-your-own-hosts-byoh) bereit. Die Kurzanleitung erklärt, wie Sie Ubuntu-Hosts vorbereiten, SSH-Fingerprints prüfen und Cluster bereitstellen, deren Status kontrollieren und unterbrochene Vorgänge fortsetzen.

Für das geschützte Upgrade von Kubernetes v1.36.6 auf v1.36.7 verwenden Sie die CLI. Die [qualifizierte Topologie](09-in-place-upgrade.md) und die [Grenzen der Version](12-validation-limitations.md) sind in den jeweiligen Kapiteln beschrieben.

## Referenz zur nativen Cluster API

Diese Kapitel erläutern den Provider und bewahren die Nachweise zur nativen Integration und zu früheren Laborläufen. Für den Betrieb gelten die Anleitungen der signierten Version.

- [01 – Einführung](01-introduction.md)
- [02 – Architektur](02-architecture.md)
- [03 – Infrastruktur-Anforderungen](03-infrastructure-requirements.md)
- [04 – Management Cluster](04-management-cluster.md)
- [05 – Host-Registrierung](05-host-registration.md)
- [06 – Cluster-Bereitstellung](06-cluster-provisioning.md)
- [07 – Netzwerk](07-networking.md)
- [08 – Cluster-Operationen](08-cluster-operations.md)
- [09 – In-Place-Upgrade](09-in-place-upgrade.md)
- [10 – Sicherheit & Wiederherstellung](10-safety-recovery.md)
- [11 – Cluster-Lebenszyklus](11-cluster-lifecycle.md)
- [12 – Validierung & Einschränkungen](12-validation-limitations.md)
