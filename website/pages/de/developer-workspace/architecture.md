# Entwickler Workspace Architektur & Vertrag

**OpenKubes besitzt Workspace-Semantik, nicht die Coding-Agent-Implementierung.**

Das akzeptierte [ADR-Platform-039](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-039-developer-workspace-contract.md) definiert einen `DeveloperWorkspace` als deklarative, begrenzte Ausführungsumgebung für einen Menschen, einen Codierer oder beides.

## Vertragsgrenzen

| Grenzen | Definiert durch den Workspace Vertrag |
| --- | --- |
| Quelle | Repository-Identität und angeforderte Quellenrevision |
| Laufzeit | Ersetzbares Profil wie OpenCode oder ein anderer kompatibler Agent |
| Schlussfolgerung | Expliziter Modellservice und Anschlussfähigkeit, möglicherweise von OK AI geliefert |
| Lagerung | Ephemeres oder persistentes Workspace-Dateisystem und Aufbewahrung |
| Identität | Separate Workspace-Identität, scoperd Anmeldeinformationen und Workload ServiceAccount |
| Verbindung | Expliziter Git-, Inferenz-, Registry- und geprüfter MCP/Tool-Zugriff |
| Aufkommen | Einschränkungen bei CPU, Speicher und Speicher |
| Lebenszyklus und Nachweise | Erstellen, laufen, untätig, beenden, Export erforderlich Beweise und säubern |

```text
DeveloperWorkspace (contract; v0alpha1 API)
        |
        v
Reviewed implementation profile
        |
        +-- Namespace-based sandbox (first profile)
        |     +-- dedicated Namespace / ServiceAccount
        |     +-- scoped credentials and storage
        |     +-- ResourceQuota / LimitRange
        |     +-- default-deny NetworkPolicy + reviewed egress
        |
        +-- Future isolation profiles? (Kata / KubeVirt / remote)
        |
        v
Replaceable coding-agent runtime (OpenCode, Codex, ...)
        |
        v
Proposed changes + verification evidence
        |
        v
External human / organization approval and merge
```

## Isolierung ist explizit — aber begrenzt

Das Namespace Referenzprofil beschränkt Workspace-Ressourcen und Konnektivität. Es liefert **nicht** einen unabhängigen VM-Kernel oder eine feindliche Multi-Tenant-Isolationsgarantie. Seine Sicherheit hängt immer noch von Cluster, Knoten, CNI, Speicherimplementierung und überprüften Laufzeitbildern ab.

Die Standardfunktion Kubernetes ist **no Kubernetes API authority**; breite Kubeconfigs, Cluster-Admin-Zugriffe oder Ambient Service-Account-Anmeldeinformationen liegen außerhalb des Standardprofils. Zugriff auf Git, Inferenz und MCP-Endpunkte werden explizit ausgewählt.

Der Live-Proof identifiziert auch ungelöste Grenzen, einschließlich der Durchsetzung von MCP-Tools auf Toolebene.

## Referenzdurchführung

Eine Crossplane-Fähigkeit versöhnt jedes `DeveloperWorkspace` in sein dediziertes Namespace-Profil und korrigiert die Drift der gerenderten Objekte. Seine Grenzen sind bewusst:

- **Ein Workspace pro ID.**Der Ressourcenname eines Workspace muss `<workspaceID>-xr` sein, und `workspaceID` ist unveränderlich, so dass ein zweites Dokument mit derselben ID bei der Zulassung abgelehnt wird.
- **Nur Betreiber.** Die Erstellung von Workspaces und die Änderung des Profils, der Provider-Konfiguration oder der Provider-Kubernetes-Objekte ist Plattformbetreibern vorbehalten. Der Anbieter läuft mit privilegierter Plattformautorität, die Workspaces nie erhalten; Zulassungsrichtlinie hält andere Anrufer davon ab, sie zu steuern.
- **User Namespaces, in denen Kapazität durchgesetzt wird.** Ein Profil, das runtime-enforced persisted capacity erklärt, erfordert `hostUsers: false` und eine Zulassungsrichtlinie lehnt Workspace Pods ohne es ab. Der Cluster muss User Namespaces (ok-cluster `workloadUserNamespaces`) aktivieren.
- **Kapazität ist eine Deklaration, dann ein Beweis.** Runtime Capacity Enforcement wurde mit einem XFS Projekt-Quota-Speicherprofil (`ok-storage-local-quota`) nachgewiesen. `local-path` hat nur Volumen bei der Zulassung und ist kein konformes Persistent-Kapazitäts-Backend. Die Deklaration des Profils ist ein Operator-Akzeptanztor, keine Zertifizierung des Speichers.

## Historische Beweise und aktuelle Gesundheit sind unterschiedlich

Die abgeschlossene und nachgewiesene Aufgabe eines Agenten darf nicht durch eine spätere Arbeitsraumdrift neu geschrieben werden. Die aktuelle Laufzeitgesundheit ist von ihrem historischen Endergebnis getrennt – im Einklang mit der ersten Evidenzarchitektur von OpenKubes.

Lesen Sie den [accepted ADR](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-039-developer-workspace-contract.md) für die kompletten normativen Invarianten und Nichtziele.

[Zurück zum Entwickler Workspace](index.md)
