# Entwickler-Workspaces: Gebundene Autorität für Coding Agents

<p class="ok-editorial-dates"><span>Veröffentlicht: <time datetime="2026-10-18">2026-10-18</time></span> <span class="ok-editorial-dates__separator" aria-hidden="true">·</span> <span>Zuletzt aktualisiert: <time datetime="2026-11-12">2026-11-12</time></span></p>

*Wie die OpenKubes Referenzimplementierung einen Workspace-Vertrag in gemessene Grenzen umwandelt*

Von Suchit Thakkar.

> **Status:** ADR-Platform-039 ist **Accepted as the architectural contract**. Die neun Namespace-Profile Ready Gates bleiben offen. Die architektonische Akzeptanz ist keine Produktionsgenehmigung. Die Referenzimplementierung von Crossplane wird auf `main` zusammengefasst und wurde nach einem ersten Vertragsexperiment an einem langlebigen Verifikationscluster nur auf Einweg-Testcluster durchgeführt. Es handelt sich um eine Referenzimplementierung, nicht produktionsbereit: es gibt kein Produktionsangebot, keine allgemeine Verfügbarkeit oder keinen Requester Self-Service.

Betrieb eines Codierungs-Agenten auf Kubernetes ist einfach. Eine Bereitstellung, ein Bild und ein API Schlüssel sind genug, um einen zu starten. Die interessanten Fragen kommen als nächstes, und sie sind diejenigen, die ein Operator beantworten muss: welches Repository der Agent lesen kann, welche Anmeldeinformationen er hält, wo es verbinden kann, wie viel er schreiben kann, und was mit seiner Arbeit passiert, wenn die Umgebung weg ist.

Ein Codierungsagent bearbeitet die Quelle, führt Shell-Befehle aus und ruft externe Werkzeuge auf. Das sind genau die Aktionen, die eine Plattform einbinden will. Der OpenKubes Developer Workspace gibt diese Grenze zuerst als Vertrag an und implementiert sie dann.

Der Vertrag ist [ADR-Platform-039](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-039-developer-workspace-contract.md). Dieser Beitrag beschreibt seine Grenzen und die bisher gesammelten Beweise und unterscheidet das erste Vertragsexperiment an einem langlebigen Verifikationscluster von den späteren Sollzustandsabgleichstests an Einweg-Clustern.

> **Update — 2026-10-20:** Am 2026-10-19 registrierte der Architekturentscheidungsträger einen [conditional GO, um ](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-039-conditional-acceptance-record.md) zu entwickeln und zu testen. Am 2026-10-20 akzeptierte der Entscheidungsträger [ADR-Platform-039](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-039-developer-workspace-contract.md) **als architektonischer Auftrag**. Die Annahme ist keine Produktionsgenehmigung. Die Veröffentlichung der Produktion bedarf einer gesonderten Genehmigung.
>
> Alle [nine obligatorischen Bereitschaftstore](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-039-readiness-gates.md) bleiben offen und müssen erfüllt werden, bevor das Namespace-Profil vollständig konform genannt werden kann. Sie sind in einfachen Worten auf der [status-Seite](https://openkubes.org/developer-workspace/status/) aufgeführt. Die Angabe der Speicherkapazität ist kein Beweis dafür: Jedes Speicher-Backend benötigt seinen eigenen Laufzeitnachweis, und die Entwicklung `local-path`-Profil nicht qualifiziert. Es gibt noch kein Produktionsangebot.

## Der Vertrag: eine Erklärung für die gesamte Grenze

Ein `DeveloperWorkspace` beschreibt eine begrenzte Ausführungsumgebung für einen Entwickler, einen Coding Agent oder beides. Es bringt Quelle, Dateisystem, Identität, Anmeldeinformationen, Konnektivität, Ressourcen, Lebenszyklus und Beweise in eine einzige rezensierbare Erklärung:

- **Source** bezeichnet ein Repository und eine Revision.
- **Inference** wählt einen genehmigten Modelldienst aus.
- **Der Netzwerkzugriff** ist defiziell: Deklarierte Fähigkeitsendpunkte sind erlaubt, plus DNS über kube-dns, wenn eine Funktion einen Incluster-Dienst benennt, wie es die ausgelieferten Profile tun.
- **Kubernetes-Zugriff** hat kein ServiceAccount Token; der effektive RBAC-Scope ist unten beschrieben.

Zwei Design-Entscheidungen prägen alles andere.

**Jeder Workspace hat seine eigene Identität.** Der Vertrag lässt einen Entwickler separate Workspaces für Implementierung, Überprüfung und kurzlebige Aufgaben ausführen; die Referenzimplementierung gibt derzeit jedem Workspace auf einem Cluster die gleichen überprüften Quellen-, Modell- und Fähigkeitsreferenzen, und nur Operatoren erstellen sie. Prozesse innerhalb eines Workspace erhalten gebundene Anmeldeinformationen und Netzwerkzugriffe. Effektive Kubernetes rollenbasierte Zugriffskontrolle (RBAC) erlaubt nur API Entdeckung, plus das Lesen öffentlicher Zertifikat Trust Bundles (ClusterTrustBundle) für authentifizierte Identitäten; die Laufzeit verfügt über kein ServiceAccount Token. Das `approvedTools` Feld zeichnet Intention auf, wird aber nicht auf Toolebene durchgesetzt: Der aktuelle Nachweis deckt die Erreichbarkeit eines zugelassenen Model Context Protocol (MCP) Endpunktes ab, über den Agenten auf Tools zugreifen.

**Execution und Akzeptanz sind separate Schritte.** Innerhalb des Workspaces bearbeitet ein Agent Dateien, führt Überprüfungen aus und produziert einen Patch. Zusammenführen, Freigaben, Bereitstellungen und Ändern des Plattformzustandes bleiben menschliche und organisatorische Entscheidungen außerhalb des Workspaces.

Das Schreiben dieser Regeln in einen Vertrag macht den beabsichtigten Zugriff überprüfbar. Netzwerkbeweise haben eine festgelegte Grenze: Kubernetes API Unerreichbarkeit wurde bei `kubernetes.default.svc` abgetastet; Knoten- und Control Planesadressen wurden nicht untersucht.

## Vertrag, Implementierungsprofil, Laufzeitprofil

Der Vertrag soll stabil bleiben, während sich die Umsetzung darunter und der Agent darin ändern.

[![Der DeveloperWorkspace-Vertrag trennt Implementierungsprofile von auswechselbaren Agent-Laufzeitprofilen.](media/developer-workspace/d1-contract-profile-runtime.svg)](media/developer-workspace/d1-contract-profile-runtime.svg)

### Das Namespace-Profil: die Referenzimplementierung

Die Referenzimplementierung zeigt jeden Workspace einem dedizierten Kubernetes Namespace an und erstellt einen ServiceAccount, restriktive NetworkPolicies, eine ResourceQuota und LimitRange, eine lebenszyklusgerechte Speicherung und die Laufzeitbereitstellung.

Die Verbraucher sind eher auf die Semantik des Arbeitsplatzes angewiesen als auf Namespace-Namen, Pod-Topologie oder Containerlayout. Dadurch bleibt Raum für eine Sandbox oder ein VM-Profil, um den gleichen Vertrag später mit anderen Mechanikern umzusetzen.

Das Profil bietet die Trennung auf Namespace-Ebene: Workloads teilen den Knotenkernel, und das Profil vertraut dem Cluster, Knoten, Netzwerkimplementierung, Speicherbereitstellung und überprüfte Laufzeitbilder. Innerhalb dieses Vertrauensmodells beschränken seine Richtlinien Ressourcen, Anmeldeinformationen und Konnektivität. Stärkere Isolation für einander nicht vertrauenswürdige Mieter ist die Rolle eines zukünftigen Sandbox- oder VM-Profils.

### OpenCode und Codex: austauschbare Laufzeiten

OpenCode ist die erste Laufzeit, da es die anspruchsvollen Teile des Vertrags ausführt: Quellcheckout, Dateisystemmutation, Shell-Ausführung, Inferenz, Tools und Verifikation. Seine Konfiguration und Befehle sind Runtime Details, die hinter dem Workspace API sitzen.

Um diese Trennung zu testen, liefen im ersten Vertragsexperiment (das "Spike") Workspace-Dokumente, die sich nur in ihrem Laufzeitprofil unterschieden: OpenCode, dann Codex, gegen das gleiche Volumen. Jeder Agent editierte die Quellfixture und führte den deklarierten Verifikationsbefehl über sein eigenes Shell-Tool aus, und der Testtreiber (der "Harness") führte die Verifizierung dann wieder unabhängig durch.

Beide Laufzeiten arbeiteten gegen die überprüfte Workspace-Semantik ohne Vertragsänderung. Die beabsichtigte Validierungsmethode für weitere Agenten und Modelle ist die gleiche gepaarte Ausführung und unabhängige Verifikation; diese zusätzlichen Laufzeiten sind noch nicht validiert worden. Codex hatte in diesem Lauf seine eingebaute Sandbox ausgeschaltet, da diese Sandbox nicht innerhalb des ungeprivilegierten Pod nisten kann, so dass das Kubernetes-Profil die Ausführungsgrenze lieferte.

## Wer hat welche Autorität?

Die Referenzimplementierung nutzt Crossplane. Der Anbieter von Crossplane hält die Plattformautorität und Workspaces erben sie nie. Workspaces zu schaffen und alles zu ändern, was den Provider steuert, sind daher Operatoraktionen; Selfservice-Erstellung für Requester ist ein späterer Schritt.

[![Operators steuern die Erstellung von Workspace und Providerkonfiguration; die Laufzeit erhält beschränkten Zugriff und reicht Arbeit für die menschliche Akzeptanz ein.](media/developer-workspace/d2-authority.v2.svg)](media/developer-workspace/d2-authority.v2.svg)

*Öffnen Sie jedes Diagramm, um es in voller Größe zu sehen.*

## Was die Live-Evidenz zeigt

Der ursprüngliche Contract Spike hat **all 18 erforderliche Effekte** auf einem Live-Cluster übergeben: deklarierte Quellkasse, Agentenausführung, unabhängig geprüfte Überprüfung, ausgewählte Netzwerkbeschränkungen, ServiceAccount Token Controls, Ressourcenkonfiguration, Speicherverhalten, Anmeldeprüfungen und kontrolliertes Bereinigen.

Zwei Praktiken durchlaufen diese Beweise.

**Das Harness überprüft das Ergebnis.** Anstatt sich auf den eigenen Bericht des Agenten zu verlassen, überprüft das Harness das deklarierte Ergebnis selbst, und Ausführungs-Transkripte sind an die Pods gebunden, in denen die Befehle liefen.

** Sieben Spike-Sonden wurden gegen gebrochene Vorbedingungen durchgeführt.** Sieben negative Kontrollen brachen jeweils die Voraussetzung einer Sonde (Laufzeit-Credential, ServiceAccount-Token, nur Entdeckungs-RBAC (Zulassungen zur Liste der verfügbaren API-Typen), verweigerter Exgress, nicht deklarierter Port, Speicherquote und Credential Scan), erforderten, dass diese Sonde fehlschlägt, dann musste sie nach der Wiederherstellung passieren.Die anderen Spike-Effekte hatten keine spezielle negative Kontrolle; der spätere Vergleichsnachweis paart jede ihrer Prüfungen mit ihrer eigenen Kontrolle.

Der Crossplane-Versöhner fügt Beweise auf Einwegcluster hinzu. Die zusammengesetzten Ressourcen entsprechen der Referenzrendering. Eine gelöschte gerenderte Richtlinie wird neu erstellt und eine modifizierte Quote wiederhergestellt. Der Lauf übt auch Workspace-Identität, Operator Authority, Zulassungskontrollen, Ressourcendruck, Persistenz über Pod-Ersatz und Bereinigung aus.

Ein [Rerun bei openkubes `8a5123b` aufgenommen auf 2026-10-18](https://github.com/openkubes/openkubes/blob/main/platform/workspace/developer-workspace/crossplane/evidence/live-ok-178-ws-933f69ab290b2fd0.json) bestanden **39/39 Prüfungen**. Separat, [one Hands-on OpenCode laufen bei openkubes `8a5123b`](https://github.com/openkubes/openkubes/blob/main/platform/workspace/developer-workspace/crossplane/evidence/hands-on-ok-178-ws-2026-10-18/README.md) ausgeübte Schlussfolgerung und Werkzeugausführung unter Kubernetes User Namespaces: eine Aufgabe auf einem Einweg-Cluster, mit einem manuellen Modell Alias und zwei Scripted Tool Calls. `live-run` selbst nicht erneut ausführen Inferenz. Diese Ergebnisse stellen keine allgemeine Agentenfähigkeit, Leistung oder Produktionsbereitschaft.

`Ready` hat eine präzise Bedeutung: der Workspace Deployment verfügt über eine verfügbare Nachbildung und die Kasse ist erfolgreich. Aufgabenabschluss und Änderungsakzeptanz werden separat verfolgt.

## Lagerung: von der beantragten Kapazität bis zur erzwungenen Kapazität

Lagerung ist, wo der Vertrag am meisten aus der Messung gewonnen.

Ein PVC-Antrag und eine Speicherquote beschränken die Zuteilung bei der Zulassung. Eine Arbeitsbelastung auf diese Größe zu halten, während es schreibt, benötigt die Zusammenarbeit des Speicher Backends: auf dem lokalen Pfad Provisioner, ein Workspace deklariert **1 GiB war in der Lage, 1280 MiB** schreiben.

Die akzeptierte Änderung der Persistenzkapazität verlangt jedes fortbestehende Profil, das die erzwungene Fähigkeit beansprucht, es zur Laufzeit zu beweisen:

[![Persistente Kapazität erfordert eine konsistente Profildeklaration, User Namespaces und einen separaten Laufzeitnachweis von Kapazität und Projekt-ID-Schutz.](media/developer-workspace/d3-storage-capacity-gate.v2.svg)](media/developer-workspace/d3-storage-capacity-gate.v2.svg)

Das aktuelle Durchsetzungsprofil verwendet XFS-Projektquoten unter Kubernetes-Benutzernamenräumen. Sein Nachweis überprüft die Gesamtallokation und die gemeldete Kapazität innerhalb **±1 MiB** der Deklaration mit **1 MiB schreibt mit einem erzwungenen Flush-to-Storage (`fsync`)** und überprüft, dass die Workspace-Laufzeit die Projekt-ID einer Datei nicht auf Null zurücksetzen kann, um sich außerhalb der Quote zu bewegen. Eine absichtlich falsche Durchsetzungserklärung auf lokalem Pfad läuft als negative Kontrolle und Zertifizierung wird korrekt verweigert.

Die Gates überprüfen die Konfiguration; der Laufzeitnachweis des Operators legt die Kapazitätsermächtigung nur für die getesteten Profil- und Bereitstellungsbedingungen fest. Die Crossplane-Komposition, die Vorlage, die Workspace-Ressourcen definiert, lehnt inkonsequente Deklarationen ab. Weder eine Deklaration noch eine übergebende Fixierung bescheinigt ein Backend über alle Deployments hinweg.

Ein [storage Fixture Proof](https://github.com/openkubes/ok-storage/blob/main/tests/c3-quota-preflight/evidence/2026-10-02-persistence/README.md) in ok-storage bestätigt die Captures von einem Run auf einem Einweg-Cluster: über einen Provisioner-Restart und einen Worker-Reboot wurden die XFS-Projekt-Quota-Festgrenzen und die geprüfte Nutzlast beibehalten. Es ist ein eigenständiger Storage Fixture Proof, nicht Teil des Developer Workspace Proofs, und stellt kein allgemeines Wiederherstellungsverhalten dar.

## Umfang der bisherigen Beweise

| Fläche | Heute abgedeckt | Neben der Abdeckung |
|---|---|---|
| CPU und Arbeitsspeicher | Limit Konfiguration (Spike); CPU Drosseln und Speichererschöpfung auf Einweg-Clustern (Reconciler) | Verhalten unter Produktionsbelastung |
| Lagerung | Arbeitsraumnachweis: Erzwungene Kapazität und Projekt-ID-Schutz auf dem Durchsetzungsprofil; Ephemeral-Speicherüberlauf. Separate Speicherhalterung: ein Provider-Neustart und ein Worker-Neustart, Beibehaltung von XFS-Festgrenzen und Nutzlast | Workspace-integrierte Neustart/Reboot-Wiederherstellung; breitere Wiederherstellung und feindliche Dateisystemoperationen |
| Werkzeuge | Erreichbarkeit des zugelassenen MCP-Endpunktes | Durchsetzung von `approvedTools` auf Werkzeugebene |
| Beglaubigung | Begrenzte Bewertungen von Manifesten, Protokollen, Argumenten und Beweisen | Exfiltrationswiderstand durch zulässige Endpunkte |
| Bilder | Aufgenommenes Bild verdaut | Erstellung von Bescheinigungen zur Verknüpfung von Bildern mit überprüfter Quelle |
| Laufzeiten | OpenCode und Codex im Spike; deklarierte Quellkasse unter dem Conspirer; eine praktische OpenCode-Aufgabe unter Kubernetes-Benutzernamenräumen bei openkubes `8a5123b` (manuelle Modell-Alias, zwei Script-Tool-Aufrufe) | Zusätzliche Laufzeitprofile und Produktionsnutzung |
| Drift | Nach Änderung oder Löschung wiederhergestellte Felder | Felder, die außerhalb des von anderen privilegierten Akteuren gesetzten Bildsatzes hinzugefügt werden |
| Lebenszyklus | Idle Timeout, Aufbewahrung, verzögerte Löschung und Evidenz-Export-Einstellungen validiert | Reconciler auf diese Einstellungen zu handeln; Beweise, die ephemere Säuberung überlebt |

## Warum der Vertrag zuerst kommt

Eine Gründungsentscheidung der OpenKubes-Architektur, [ADR-Platform-001](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-001-contracts-not-components.md), besagt, dass OpenKubes die Verträge besitzt und Implementierungen so lange wie möglich als austauschbar behandelt.

Der Entwickler Workspace wendet diese Entscheidung auf Codierungs-Agenten an. Die Plattform verpflichtet sich zur Bedeutung eines Workspace: auf was er zugreifen kann, welche Grenzen gelten, wie sein Lebenszyklus funktioniert und welche Beweise es hinterlässt. OpenCode, Codex, Crossplane und das Namespace-Profil sind die Implementierungen, die diesen Sinn testen, und sie haben ihn bereits geschärft. Der Schritt vom angeforderten zum erzwungenen Speicherkapazität kam direkt aus diesen Tests.

Der nächste Schritt ist die Erfüllung der neun obligatorischen Namespace-Profil Ready Gates. Jede Implementierung benötigt einen eigenen Bereitschaftsbeweis und eine separate Produktionsgenehmigung.

Der Vertrag und seine Beweisgrenzen sind in der [öffentliche Entwickler Workspace docs](https://openkubes.org/developer-workspace/). Das [Hands-on OpenCode quickstart](https://github.com/openkubes/openkubes/blob/main/platform/workspace/developer-workspace/crossplane/README.md#hands-on-opencode-quickstart) listet die genauen Schritte auf. Es ist derzeit für die eigenen Einweg-Testcluster des Projekts geschrieben: Das Programm akzeptiert nur aufgelistete Clusterkontexte, erwartet vorveröffentlichte Laufzeitbilder und seine Beispielprofile führen zu einem projektinternen Modellendpunkt. Andersherum heißt es, diese Inputs anzupassen, und Berichte darüber, was genommen wurde, sind genau das Feedback, um das wir bitten. [Ihr erster KI Coding Workspace](https://openkubes.org/developer-workspace/tutorial/).

`make live-up` weigert sich, zu starten, wenn ein DeveloperWorkspace, entweder Zielnamesraum oder das freigegebene Profil bereits existiert, und nimmt niemals vorher bestehende Objekte an. `make live-down` löscht nur Objekte, deren Live-UID- und Ownershipmarker mit seinem persistenten Ledger (Resource UIDs, eine pro Run Nonce- und Clusteridentität) übereinstimmen. API löscht mit UID- und ResourceVersionskonditionen. Es verweigert und beendet nicht-Null auf fremden, unmarkierten oder mehrdeutigen Objekten, einem fehlenden Ledger oder anderen noch vorhandenen DeveloperWorkspaces. Halten Sie das Ledger im Speicher, das einen Neustart überlebt: Verlieren bedeutet manuelle Reinigung durch UID nach der Inspektion, nie mit Namen. Exportieren Sie irgendwelche Daten, die Sie zuerst möchten. Offline-Tests decken diese Ablehnungen ab; der Live-Eigenschaftszyklus lief einmal auf einem Einweg-Cluster.

Hier ist eine UID die eindeutige Objektkennung von Kubernetes, ein nonce ist ein per-run Zufallsmarker und eine resourceVersionsbedingung verhindert das Löschen, wenn sich ein Objekt nach der Inspektion ändert.

## Hilfe Form der nächsten Iteration

Feedback über den akzeptierten Vertrag, reproduzierbare Grenztests und Runtime-Profilbeiträge sind willkommen. Öffnen Sie ein [issue in openkubes/openkubes](https://github.com/openkubes/openkubes/issues) mit dem von Ihnen getesteten Profil, was Sie erwartet haben und was Sie beobachtet haben. Berichte, die ein Limit freigeben, sind nützlich: Sie helfen zu entscheiden, was der Vertrag versprechen soll und welchen weiteren Nachweis eine Implementierung benötigt.

## Literaturverzeichnis

- [ADR-Platform-039: Entwickler-Workspace-Vertrag](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-039-developer-workspace-contract.md)
- [ADR-Platform-001: Verträge, keine Komponenten](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-001-contracts-not-components.md)
- [Querplane Referenzimplementierung und quickstart](https://github.com/openkubes/openkubes/blob/main/platform/workspace/developer-workspace/crossplane/README.md)
- [Public Developer Workspace docs](https://openkubes.org/developer-workspace/)
- [Final-Main 39-Überprüfen Sie Vergleichsnachweise](https://github.com/openkubes/openkubes/blob/main/platform/workspace/developer-workspace/crossplane/evidence/live-ok-178-ws-933f69ab290b2fd0.json)
- [Final-main Hands-on OpenCode evidence](https://github.com/openkubes/openkubes/blob/main/platform/workspace/developer-workspace/crossplane/evidence/hands-on-ok-178-ws-2026-10-18/README.md)
- [Separate Speichereinrichtung Evidence](https://github.com/openkubes/ok-storage/blob/main/tests/c3-quota-preflight/evidence/2026-10-02-persistence/README.md)
