# OpenKubes Tutorials

Hands-on Guides für Entwickler, Plattform-Ingenieure und Mitwirkende bauen
mit OpenKubes.

## Erste Schritte

## Die OK CLI installieren

[OpenKubes Trainer](https://trainer.openkubes.org/) · [BYOH Quickstart im Release](https://github.com/openkubes/ok-cluster/releases/latest) · [Installationsanleitung](https://github.com/openkubes/ok-cluster/blob/main/docs/byoh-installation.md) · [Aktuelles Release und Prüfsummen](https://github.com/openkubes/ok-cluster/releases/latest)

Verwenden Sie CLI, Quickstart und Laufzeitumgebung aus demselben BYOH-Release. Prüfen Sie Voraussetzungen, Artefakt-Attestierung und Berechtigungen vor Live-Operationen. Das Tutorial zu v1.0.1 bleibt eine historische Referenz.

### Erste Schritte mit OpenKubes OK CLI v1.0.1

Installieren Sie den OK CLI, erkunden Sie seine Befehle, konfigurieren Sie einen bestehenden kompatiblen Management-Cluster und gehen Sie durch den unterstützten Workload-Cluster-Lebenszyklus Talos/KubeVirt.

- [Lesen Sie das Tutorial](ok-cli-v1.0.1-getting-started.md)
- Anforderung: ein bereits vorbereiteter Same-Plane Talos/KubeVirt Management Cluster für Live Provisioning.
- Das Tutorial beginnt mit der lokalen CLI-Exploration und einem schreibgeschützten Clusterplan; Live Provisioning ist optional und erfordert eine explizite Autorisierung.

### KI denkt. OpenKubes führt aus. Beweise beweisen. — HITL & HOTL

Reproduzieren Sie die KI Tinkerers Düsseldorf-Demonstration auf einem **existierenden W-JAX-Einweglabor**: Vergleichen Sie die exakte menschliche Zulassung (HITL) mit einem lokalen, richtliniengebundenen, explizit aktivierten Supervisor (HOTL), überprüfen Sie dann das Kubernetes-Ergebnis und die unterschiedlichen Beweisgarantien.

- [Folgen Sie dem HITL/HOTL Recovery Tutorial](hitl-hotl-agentic-recovery.md)
- Erfordert die konfigurierte `openkubes/ok-console` W-JAX Laufzeit, dedizierte Demo-Anmeldeinformationen, `kubectl`, `kind` und Ollama.
- **Experimentell nur:** HOTL-Evidenz ist mutierbar lokale JSONL und gleich-Prozess Rücklese, nicht unabhängige Überprüfung.

## Tutorials für den Mitwirkenden

### Erstellen Sie eine lokale OpenKubes BYOH Entwicklungsumgebung mit CAPD

Erstellen eines isolierten lokalen Cluster API-Managementclusters und eines Docker-Backed
Workload-Cluster. Erfahren Sie, wie CAPI Ressourcen zu Kubernetes-Konzepten mappen, wie
CAPD liefert Maschinen, wie kindnet Pod Networking bietet und wie die
HAProxy API Load Balancer verbindet die Workload-Control Plane.

- [Lesen Sie das Tutorial](capd-local-dev-environment.md)
- Plattform: macOS mit Colima (getestet); Intel macOS und Linux Validierung
  von den Mitwirkenden begrüßt.
- Starten Sie mit `make ok-capd-setup` für die gesamte lokale Umgebung.
