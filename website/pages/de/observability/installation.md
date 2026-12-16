# Installation & Überprüfung

**`ok-cluster` installiert die Fähigkeit; `ok-observability` besitzt seine Implementierung.**

Die unterstützte Clusterintegration ist eine explizite, gated `make install-observability`-Operation, wie vom [`ok-cluster` Installer](https://github.com/openkubes/ok-cluster/blob/main/install-observability.sh) beschrieben.

## Vor der Installation

- Ein Zielcluster und ein passendes Kubeconfig müssen bereits vorhanden sein.
- Gewährleistung von Speicher, Netzwerk/CNI und Kapazität, die den Anforderungen des gewählten Implementierungsprofils entsprechen.
- Verwenden Sie eine ausgecheckte `ok-observability`-Fähigkeitsquelle und die vom Installer erwartete gepinnte Revision.
- Geben Sie die erforderlichen **Provider-Werte und Anmeldeinformationen** über den dokumentierten Mechanismus an. Legen Sie Anmeldeinformationen, private Endpunkte oder bevölkerte Provider-Wert-Dateien nicht ein.
- Bestimmen Sie, ob der Cluster das Offline-Datei-basierte geheime Profil verwendet oder den Vault/Vault Secrets Operator Pfad. Dies sind Umgebungsoptionen, nicht austauschbare Kommandozeilenkürzel.

## Einfahrtsstelle des Betreibers

Aus dem [`ok-cluster` Repository](https://github.com/openkubes/ok-cluster), nach Konfiguration der Voraussetzungen und gepinnter Revision:

```bash
make install-observability CLUSTER=my-cluster
```

Dies ist **nicht** ein kompletter Standalone-Befehl für einen nicht konfigurierten Rechner. Konsultieren Sie den Installer und seine `OK_OBSERVABILITY_REF`-, `OK_OBSERVABILITY_PATH`-, `OBSERVABILITY_VALUES`- und Secret-Source-Anforderungen, bevor Sie gegen einen Live-Cluster laufen.

Der Gated-Pfad setzt das ausgewählte Profil ein und führt den Kontrakttest aus. Sein Ausstiegsstatus ist das Bereitschaftsergebnis der Operation; inspizieren Sie individuelle Garantien und Beweise, anstatt sich nur auf eine grüne Zusammenfassung zu verlassen.

## Überprüfung des Betreuers

In einer lokalen Kasse von [`ok-observability`](https://github.com/openkubes/ok-observability):

```bash
make verify        # deterministic repository checks
make conformance   # cluster-dependent contract gate
make evidence      # evidence summary
```

`make conformance` erfordert geeignete Live-Cluster-Eingänge und sollte nicht für einen Offline-Einheitstest verwechselt werden. Überprüfen Sie CNI Gesundheit separat vor der Interpretation des Gate-Ergebniss, wie von [ADR-Platform-027](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-027-observability-gate-assurance-scope.md) erforderlich.

## Bezugsmaterial

- [`ok-observability` README](https://github.com/openkubes/ok-observability/blob/main/README.md)
- [Provider-Werte Vorlage](https://github.com/openkubes/ok-observability/blob/main/provider-values.example.yaml)
- [`ok-cluster` Installer](https://github.com/openkubes/ok-cluster/blob/main/install-observability.sh)
- [ADR-Platform-024: Opt-in Gated Installation](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-024-observability-install-as-opt-in-gated-command.md)
- [Kapazitätsvertrag](contract.md)

[Zurück zu OK Beobachtungsfähigkeit](index.md)
