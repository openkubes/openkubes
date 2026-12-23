# OK Beobachtungsfähigkeit — Evidenzgetriebene Cluster-Sichtbarkeit

**Metriken. Dashboards. Logs. Alarme. Verifiziert pro Cluster.**

OK Observability ist die OpenKubes ** Observability Capability**, definiert durch [ADR-Platform-018](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-018-observability-capability.md). Anstatt Observability als optionale Sammlung von Dashboards zu behandeln, definiert OpenKubes einen testbaren Kontrakt für lokale Cluster-Sichtbarkeit.

## OK-Beobachtbarkeit erkunden

| Thema | Was du lernen wirst |
| --- | --- |
| [Beobachtbarkeit Stack](stack.md) | Referenzimplementierung: Prometheus, Grafana, Alertmanager und OpenSearch |
| [Kapazitätsvertrag](contract.md) | Die fünf verbindlichen Garantien und ihre Kontrollgrenzen |
| [Installation & Verifizierung](installation.md) | Wie `ok-cluster` die Fähigkeit verbraucht und die gated Installation ausführt |

## Vertrag über Bauteile

Das **`ok-observability` Repository besitzt** den Vertrag, Profile, Diagramme, Dashboards, Alarmregeln und Tests. **`ok-cluster` verbraucht** die Fähigkeit während des Clusterbetriebs. Implementierungsprofile können von Umgebung zu Umgebung variieren, ohne den Vertrag stillschweigend zu ändern.

Die Standardimplementierung ist so konzipiert, dass sie pro Cluster ohne Cross-Cluster-Konnektivität funktioniert, einschließlich Umgebungen mit eingeschränkten oder luftgepflegten Netzwerken, wenn ihre Voraussetzungen erfüllt sind.

Das [Repository README](https://github.com/openkubes/ok-observability) verfügt über einen erfolgreichen Vertragstest auf zwei unabhängigen Clustern (`ok-shared` und `ok-robotics`). Diese Nachweise belegen diese Bereitstellungen, **nicht die universelle Bereitschaft jedes möglichen Clusters oder Hüllkurve**.

## Architektur und Eigentum

```text
OpenKubes platform decisions (ADR-Platform-018 / 024 / 027)
                |
                v
ok-observability: capability contract + implementation profiles + tests
                |
                v
ok-cluster: explicit gated install + cluster-specific provider values
                |
                v
Target cluster: metrics + dashboards + logs + alerting
                |
                v
Contract result + bounded evidence
```

Beginnen Sie mit dem [Observability Capability Repository](https://github.com/openkubes/ok-observability) und seinem [Repository Guide](https://github.com/openkubes/ok-observability/blob/main/AGENTS.md). Die Site ist ein Einstiegsort; die Quelllager bleiben maßgeblich.
