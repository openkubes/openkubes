# Beobachtbarkeit Fähigkeitsvertrag

**Ein Cluster ist nicht beobachtbar-bereit, bis die anwendbaren Fähigkeitsgarantien ihr Vertragstor passieren.**

Der v1-Vertrag definiert fünf unabhängig aussagekräftige Garantien.

| # | Garantie | Erwartetes Verhalten |
| --- | --- | --- |
| 1 | **Metriken** | Deklarative Workload-Registrierung über ServiceMonitor und PodMonitor. Die Plattformkomponenten werden standardmäßig abgefragt. |
| 2 | **Dashboards** | Grafana im Cluster erreichbar, mit vorprovisionierten Plattform-Dashboards |
| 3 | **Logs** | Container-Logs gesammelt unter der erklärten Richtlinie und durchsuchbar über das Cluster-lokale Backend |
| 4 | **Alarmierung** | Alarme, die an einen Cluster-definierten Empfänger geliefert werden können |
| 5 | **Autonomie** | Der Observability-Stack bleibt ohne Cross-Cluster-Konnektivität funktionsfähig |

Der Auftrag wird durch den [source-eigenen Vertragstest](https://github.com/openkubes/ok-observability/blob/main/tests/contract-test.sh) verifiziert. Implementierungs- und Testnachweise werden von [`ok-observability`](https://github.com/openkubes/ok-observability) aufrechterhalten.

## Das Tor korrekt interpretieren

Pro [ADR-Platform-027](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-027-observability-gate-assurance-scope.md) überprüft das aktuelle Gate **Kontrollebenen-vermittelte Erreichbarkeit**. Ein grünes Ergebnis stellt nicht ** ein gesundes Pod-to-Pod Routing, Service Discovery oder Cluster DNS her.

Bevor ein Konformitätsergebnis angenommen wird, muss der Anrufer die Gesundheit von CNI/pod-network separat ermitteln. Ein Ergebnis eines Clusters mit degradierter CNI-Gesundheit ist keine gültigen Konformitätsnachweise und muss nach der Netzwiederherstellung wiederholt werden.

Alarmierungsnachweise können auch schwächer sein, wenn ein Receiver-Capture-Endpunkt nicht verfügbar ist: unterscheiden Sie eine Warnung, die **gefeuert** von einer, deren **Lieferung** überprüft wurde. Nicht stillschweigend das schwächere Ergebnis als vollständige End-to-End-Evidenz neu interpretieren.

## Regierungsführung ändern

Die fünf Garantien werden von [ADR-Platform-018](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-018-observability-capability.md) geregelt; Änderungen ihrer Bedeutung erfordern eher eine Architekturentscheidung als eine zufällige Implementierung PR.

[Zurück zu OK Beobachtungsfähigkeit](index.md)
