# Beobachtungsstapel

Das Standard-Implementierungsprofil `ok-observability-standard` setzt Open-Source-Komponenten zusammen, um den **Observability Capability Contract v1** zu erfüllen.

## Standardimplementierung

| Fläche | Bezugskomponenten | Vertragszweck |
| --- | --- | --- |
| Metrische Mittel | Prometheus, Kube-state-metrics, Node-Exporter | Sammeln von Plattform- und Workload-Messungen |
| Dashboards | Grafana | Bereitstellung von Cluster-lokalen Dashboards und Abfragen von Datenquellen |
| Alarmierung | Prometheus Regeln, Alertmanager | Durchführbare Warnungen an einen konfigurierten Empfänger |
| Protokolle | OpenSearch und ein Logkollektor | Protokolle unter einer deklarierten Richtlinie sammeln und durchsuchen |

Der zugrunde liegende Kube-Prometheus-Stack bietet einen Großteil der Metriken, Dashboards und Alarmierungsstapel. Der Vertrag nennt Ergebnisse, **keine permanenten Produktabhängigkeiten**. Ein hüllenspezifisches Profil kann Komponenten ersetzen, wobei vertragliche Garantien beibehalten oder ausdrücklich eingeschränkt werden.

## Warum lokale Beobachtungsfähigkeit?

Ein lokaler Stack kann weiter betrieben werden, wenn die Konnektivität mit Management oder anderen Clustern nicht verfügbar ist. Dies ist besonders relevant für souveräne Umgebungen und air-gapped Bereitstellungen. Es bedeutet auch, dass jeder Cluster Budget für lokale Berechnung, Speicherung und Retention bereitstellen muss.

OpenSearch ist die log-search Implementierung des Standardprofils. Seine reicheren Suchfunktionen sind eine Implementation Wahl, nicht ein erforderliches Backend im Fähigkeitsvertrag.

## Quellendokumentation

- [Referenzimplementierungen](https://github.com/openkubes/ok-observability/tree/main/implementations)
- [Profile](https://github.com/openkubes/ok-observability/tree/main/profiles)
- [Dashboards](https://github.com/openkubes/ok-observability/tree/main/dashboards)
- [Aktivierung von Vermögenswerten](https://github.com/openkubes/ok-observability/tree/main/alerting)
- [ADR-Platform-018](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-018-observability-capability.md)

**Nicht abgedeckt durch v1:** Cross-Cluster-Verband oder langfristige Aggregation, Nachverfolgung, Profiling und native OTLP Aufnahme. Diese erfordern separate Implementierung oder zukünftige Vertragsverlängerungen.

[Zurück zu OK Beobachtungsfähigkeit](index.md)
