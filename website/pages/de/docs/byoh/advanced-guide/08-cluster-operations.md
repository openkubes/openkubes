# 08 – Cluster-Operationen

Operieren Sie über die nativen Kubernetes- und CAPI-APIs. Halten Sie die kubeconfigs für Management und Workload getrennt und verifizieren Sie beide Identitäten vor Anfragen. Verwenden Sie die explizite `mg`-Funktion aus Kapitel 5 und eine Workload-Funktion `wk() { kubectl --kubeconfig "$WORKLOAD_KUBECONFIG" --context "$WORKLOAD_CONTEXT" "$@"; }` nach Validierung.

## Beobachten Sie gewünschte und tatsächliche Zustände

```bash
mg -n "$NS" get clusters,kubeadmcontrolplanes,machinedeployments,machines
mg -n "$NS" get byomachines,byohosts
wk get nodes -o wide
wk get pods -A
wk get --raw='/readyz?verbose'
```

Prüfen Sie Bedingungen, beobachtete Generation, Replikanzahlen, Zielversionen, Knotebereitschaft und Identitätsverknüpfungen. Unterscheiden Sie eine Controller-Bereitstellung, die Ready ist, von einer erfolgreichen Lebenszyklus-Rekonsilierung. Untersuchen Sie Ereignisse und Controller-/Agent-Logs unter Verwendung der tatsächlichen Bereitstellungsnamen und Namespaces. Vermeiden Sie das Dumpen von Secrets oder rohen kubeconfigs.

## Operational change policy

In ersetzungsfähigen Clustern können Skalierung und einige Template-Änderungen Maschinen erstellen oder löschen. Das Löschen kann einen Host-Reset auslösen. In geschützten, nur in-place-fähigen Clustern lehnt der Guard absichtlich unautorisierte Änderungen ab, einschließlich Replikatänderungen und Ersetzungsübergänge. Überspringen Sie nicht die Zulassung, entfernen Sie keine Finalizer oder ändern Sie keine Eigentümerreferenzen, um die Konvergenz zu erzwingen. Planen Sie Kapazitätsänderungen separat und bestätigen Sie die anwendbare Richtlinie, bevor Sie gewünschte Zustandsänderungen anwenden.

## Troubleshooting matrix

| Symptom | Erste Prüfungen |
|---|---|
| Host nicht registriert | Agent-Dienst, CSR, Token-Lebensdauer, TLS und Zeit |
| Maschine wartet auf Host | Namespace, Rollen-Selektor, freie Host-Kapazität |
| Bootstrap-Fehler | ByoHost-Bedingungen, Installationsreferenzen, Agent-Journal |
| Node NotReady | Kubelet, Laufzeit, CNI, DNS und Routing |
| Upgrade stagniert | Gültigkeit der Genehmigung, Hook-Entscheidung, pro-Host-Genehmigung und Checkpoint |
| Löschvorgang wartet | Host-Reset-Bedingung und Finalizer; entfernen Sie nicht erzwungen |

## Operational evidence

Dokumentieren Sie beabsichtigte Änderungen, Operator-Identität, Quellrevision, Manifest- und Skript-Checksummen, beobachtete Laufzeitartefakte, Bedingungen und Vorher/Nachher-Ressourcenidentitäten. Verbergen Sie Anmeldeinformationen. Bewahren Sie Backups unabhängig vom Wartungssystem auf. Jede fehlgeschlagene Akzeptanzschleife ist ein STOP, keine automatische Genehmigung für Wiederholung oder Ersatz.

References: [Host lifecycle](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/host_lifecycle.md), [In-place runbook](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/inplace-upgrade.md).
