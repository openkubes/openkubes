# 02 – Architektur

## 2.1 Management- und Workload-Trennung

OpenKubes BYOH baut auf der nativen Cluster API Architektur auf. Ein Management‑Cluster beherbergt die CAPI‑Controller, den BYOH‑Provider und optionale Lifecycle‑Erweiterungen. Workload‑Cluster laufen auf registrierten Linux‑Hosts. Die Infrastruktur bleibt außerhalb von BYOH. Ein Host hat zu einem Zeitpunkt null oder einen Kubernetes‑Knoten.

[![Architekturüberblick](images/byoh-architecture-overview.svg)](images/byoh-architecture-overview.svg)

## 2.2 Native Ressourcenmodell

| Ressource | Verantwortung |
|---|---|
| Cluster | Gewünschter Workload‑Cluster; Infrastruktur- und Control‑Plane‑Referenzen |
| ByoCluster | BYOH‑Cluster‑Infrastruktur‑Repräsentation |
| KubeadmControlPlane | Control‑Plane‑Machine‑Lebenszyklus |
| MachineDeployment / MachineSet | Worker‑Konfiguration und Replikationsabgleich |
| Machine | Gewünschte einzelne Kubernetes‑Maschine |
| ByoMachineTemplate | Infrastruktur‑Template und Auswahlkriterien |
| ByoMachine | Infrastruktur‑Repräsentation und Host‑Zuweisung |
| ByoHost | Registrierter bestehender Linux‑Host |
| Node | Betriebssfähiger Kubernetes‑Knoten im Workload‑Cluster |

[![Ressourcenmodell](images/byoh-resource-model.svg)](images/byoh-resource-model.svg)

Die Abbildung zeigt logische Referenzen, nicht sämtliche Kubernetes ownerReferences. Der BYOH‑Controller wählt freie Hosts aus, die den Selektoren im selben Namespace entsprechen, und bindet die Zuordnung an den ByoMachine‑Name und die UID. Bootstrap‑ und Installations‑Secrets übermitteln die angeforderte Konfiguration. Der Host‑Agent führt die Installation und das kubeadm‑Bootstrap aus; der Controller stellt die Identität des Anbieters her. Kubeadm‑Bootstrap‑ und Control‑Plane‑Provider bleiben native CAPI‑Komponenten.

## 2.3 Host‑Identität und Vertrauen

[![Registration und Vertrauen](images/byoh-host-registration.svg)](images/byoh-host-registration.svg)

Ein Administrator erstellt ein BootstrapKubeconfig und verteilt temporäre Anmeldeinformationen sicher. Der Agent erzeugt einen Schlüssel und reicht einen CSR ein. Ein genehmigter CSR wird vom kube-controller-manager signiert; der Agent speichert sein Client‑Zertifikat und den Schlüssel lokal und registriert seinen ByoHost. Die Host‑Authentifizierung ist getrennt von der Node‑Identität und der Machine‑Zuweisung.

Der Zertifikats­subjekt ist `CN=byoh:host:<namespace>:<hostname>`, `O=byoh:hosts`; Signierer `kubernetes.io/kube-apiserver-client`, Client‑Authentifizierungsausnutzung. Das Bootstrap‑Token läuft nach 30 Minuten ab; die Standard‑Zertifikatslebensdauer beträgt 365 Tage, abhängig von Signierlimits. Manuelle CSR‑Genehmigung wird für kontrolliertes Einschreiben empfohlen. Der Agent läuft als root, erstellt seinen eigenen ByoHost und schreibt anschließend den Status; der Controller schreibt die Spezifikation, und Administratoren verwalten Labels und Annotationen.

Namespace‑spezifische Zuweisung ist keine Mandanten‑Isolation. Die dokumentierten Bootstrap‑Tokens sind nicht an einen spezifischen Host/Namespace gebunden, Host‑Secret‑Lesungen bleiben breit, doppelte Namen können kollidieren, und das Entfernen lokaler Anmeldeinformationen widerruft nicht ausgestellte Client‑Zertifikate. Bootstrap‑Token‑Widerruf bei Löschung von BootstrapKubeconfig wurde lokal validiert. Siehe Kapitel 5 für Einschreiben und Kapitel 12 für Reife.

## 2.4 Lebenszyklus‑Ausführung und Sicherheit

[![Lebenszyklus‑Ausführung und Sicherheit](images/byoh-lifecycle-safety.svg)](images/byoh-lifecycle-safety.svg)

Lebenszyklus‑Fähigkeiten definieren, was die Plattform tun kann; Sicherheitsrichtlinien definieren, was sie tun darf. RuntimeSDK stellt Lebenszyklus‑Hooks bereit; die OpenKubes Runtime Extension koordiniert zulässige In‑Place‑Upgrades. Der No‑Replacement‑Guard erzwingt Zulassungsregeln, nicht die Ausführung. Genehmigungen autorisieren definierte UID‑gebundene Versionsübergänge; pro Host Genehmigungen lösen einzelne Operationen frei. Der Agent führt verifizierte Pakete und kubeadm‑Schritte aus, mit persistenter Checkpoints. Die Extension beobachtet Zielversionen und Bereitschaft, bevor sie Abschluss meldet.

Wenn ein Hook ablehnt, kann CAPI einen gewöhnlichen Ersatz versuchen; ein aktiv korrekt gescoped Guard lehnt nicht autorisierte Operationen ab. Ein fehlgeschlagenes Upgrade darf nicht stillschweigend zu einem Ersatz werden. Forward‑Recovery setzt unterbrochene Arbeit nach Diagnose und autorierter Behebung fort; ein In‑Place‑Downgrade wird nicht unterstützt. Die Prüfung „ein Host pro Zeit“ ist kein atomarer Lock; manuelle Freigaben sind der validierte Haltepunkt. HOTL‑Automatisierung bleibt pending E2E‑Validierung.

Die fünf‑Host‑E2E behielt 20/20 Machine, ByoMachine, ByoHost und Node‑UIDs sowie drei etcd‑Mitgliedsidentitäten. Für die damalige Guard-Konfiguration gab das Runbook keine Produktionsfreigabe. Siehe [Upgrade mit v1.2.0](09-in-place-upgrade.md) und [Sicherheit und Wiederherstellung](10-safety-recovery.md).

## 2.5 Host‑Lebenszyklus und Infrastruktur‑Wiederverwendung

[![Host‑Lebenszyklus](images/byoh-host-lifecycle.svg)](images/byoh-host-lifecycle.svg)

Native Zustände: Free → Attached → Provisioned → Resetting → Free. Genehmigte Machine‑Löschanfragen fordern einen Reset; der Agent führt anwendbare Reset‑ und Deinstallationsoperationen aus und meldet die Zuordnungs‑UID. Der Controller löscht die Zuordnung erst nach erfolgreichem Reset. Ein freier Host bleibt registriert. Native Reset ist nicht notwendigerweise ein sauberes OS‑Baseline.

Der erweiterte Lebenszyklusvertrag unterscheidet zwischen Reset, Unregister, Cleanup und optionaler Infrastrukturzerstörung. Das Teardown eines geschützten Clusters erfordert eine separat autorisierte Decommission. Reset kann vor Unregister erfolgen, damit der Agent seine Arbeit abschließen kann. Cleanup muss einen definierten Baseline prüfen, ohne nicht verwandte Infrastruktur oder Daten zu löschen. Host-Wiederverwendung bewahrt die Infrastruktur, nicht alte Kubernetes-Objektidentitäten; vollständige Wiederverwendung und HOTL-Workflow-Validierung bleiben ausstehend. Siehe Kapitel 11.

## 2.6 Verantwortungsschwellen

| Verantwortung | Komponente |
|---|---|
| Infrastruktur und Betriebssystem | Externer Operator/Tooling |
| Cluster gewünschter Zustand | CAPI |
| Host-Zuweisung | BYOH-Controller |
| Bootstrap-Konfiguration | Kubeadm-Bootstrap-Provider |
| Host-Ausführung | BYOH-Agent |
| Upgrade-Koordination | Runtime Extension |
| Sicherheitsdurchsetzung | Guard- und Admission-Policies |
| Autorisierung | Operator und genehmigte Policies |

> OpenKubes besitzt die Verträge, nicht die Komponenten.

Referenzen: [Host registration](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/host_registration.md), [Host lifecycle](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/host_lifecycle.md), [Upgrade runbook](https://github.com/openkubes/ok-baremetal-byoh/blob/80755cca5dda827e99347701d8950489d146c337/docs/inplace-upgrade.md).
