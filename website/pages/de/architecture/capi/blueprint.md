# Management der Management-Cluster

*Selbstverwaltete Kubernetes-Cluster, BYOH-Schattenmanagement, Wiederherstellung aus Git und eindeutige Zuständigkeit für den Lebenszyklus*

**Architekturentwurf v1.0 vom 22. November 2026**

> **Architekturstatus:** Sieben Architekturentscheidungen sind angenommen. Der Entwurf beschreibt die Zielarchitektur. Der vollständige Blue/Green-Wechsel des Managements, unabhängig erzwungenes Fencing und Wiederherstellung nach Totalverlust sind bisher nicht als integrierte Produktions-E2E-Funktionen nachgewiesen. Einzelne Bootstrap- und BYOH-Testergebnisse müssen getrennt bewertet und vor Veröffentlichung als Nachweis belegt werden.

> **Entwurfsprinzip:** Das Management ist austauschbar. Workload-Cluster bleiben bestehen.

## Das Management-Plane-Problem

Kubernetes-Cluster werden oft von einer externen Controllerumgebung erstellt, die später zu einer versteckten betrieblichen Abhängigkeit wird. Wenn die Managementumgebung zerstört, aktualisiert, kompromittiert oder partitioniert wird, was passiert mit den erstellten Clustern? Was bedeutet es, die Lebenszyklusverantwortung ohne Übertragung von Workloads, Cloud-Maschinen oder physischen Hosts zu übertragen?

Cluster API (CAPI) bietet Kubernetes-native Cluster-Lebenszyklus-Ressourcen und Sollzustandsabgleich. Es bietet auch `clusterctl move` unterstützte Managementobjekte zwischen Managementclustern zu übertragen. Aber Objektbewegung ist nicht gleichbedeutend mit einem autorisierten, reversiblen, all-or-nothing Management failover. Noch kann ein verlorener Managementcluster immer über Git allein wiederhergestellt werden: Laufzeitgenerierte Identitäten, Anmeldeinformationen und Maschinenverbindungen können ebenso wichtig sein wie die ursprüngliche Konfiguration.

Die OpenKubes CAPI Architektur macht diese Grenzen explizit. Sie nutzt vorhandene Ökosystemkomponenten und einen minimalen OpenKubes-spezifischen Eigentumsvertrag, anstatt eine neue Clusterlebenszyklusmaschine zu erfinden.

## Ein kleiner Satz nicht verhandelbarer Invarianten

1. ** Workload-Unabhängigkeit.** Management-Ausfall beendet nicht allein die Ausführung von Workload-Cluster Kubernetes-Control Planes oder Workloads. CAPI-gesteuerte Skalierung, Sanierung und Upgrades können während des Ausfalls nicht verfügbar sein; die verfügbare Workload-Verfügbarkeit hängt immer noch von der eigenen Infrastruktur ab.
2. ** Meistens ein effektiver Autor.** Jede Managementdomäne hat null oder einen autorisierten aktiven Lebenszyklus-Besitzer, nie zwei. Logisches Registereigentum ohne erzwungene Schreibisolation ist unzureichend.
3. **Keine abgeleitete Zerstörung.** Managementverlust, Stillstand oder ein Wiederherstellungsereignis dürfen bestehende Workload-Infrastruktur nicht automatisch neu erstellen oder löschen.
4. **State ist keine Autorität.** Git, gesicherte Objekte und sogar ein erfolgreicher `clusterctl move` autorisieren nicht automatisch Lebenszyklus-Schreiben.
5. **Eine geplante Übergabe und Disaster Recovery nach Totalverlust** haben unterschiedliche Voraussetzungen und Verfahren.
6. **Kompatibilität ist explizit.** Kubernetes, CAPI, Infrastrukturanbieter, API/CRD-Konvertierung und BYOH Identitätskontinuität werden vor jedem Transfer abgesperrt.
7. **Evidence geht Ansprüche voraus.** Akzeptierte Architektur, implementierte Komponenten, getestetes E2E-Verhalten und Produktionsbereitschaft sind separate Aussagen.

## Zwei Management-Topologien, ein Satz von Lebenszyklusverträgen

![OpenKubes Management Topologien: selbst verwaltete und zentralisierte CAPI mit BYOH Schattenmanagement](diagrams/management-topologies.svg)

*Abbildung 1 – Zwei Management-Topologien mit getrennten Lifecycle Ownership und Failure Domains.*

### Selbstverwaltetes CAPI

Eine temporäre bootstrap Kubernetes-Umgebung startet CAPI und liefert den Zielcluster. Sobald das Ziel Kubernetes API verfügbar ist, wird dort ein kompatibler Managementstack installiert. Ein kontrollierter `clusterctl move` überträgt unterstützte CAPI-Ressourcen in das Ziel. Ab diesem Zeitpunkt verwaltet die eigene CAPI-Installation ihren Lebenszyklus.

Der Vorteil ist ein isolierter Lebenszyklusfehler-Bereich: Jeder Cluster kann seinen eigenen Kubernetes/CAPI Upgrade Kadenz. Der Kompromiss ist, dass ein Ausfall des gleichen Clusters API oder etcd kann auch seinen nativen Lebenszyklus-Manager wegnehmen, die externe Erholung erfordern. Selbst verwaltet bedeutet nicht Selbstreparatur unter insgesamt API Verlust.

Eine grobe Reihenfolge von zehn Clustern kann ein Planungsgespräch beginnen, aber es ist ** nicht** eine Cluster API technische Grenze oder OpenKubes Unterstützungsschwelle. Operative Kritikalität, Provider-Versionen, Eigentumsdomänen und Teamkapazität treiben die Auswahl an.

### Zentralisierte CAPI mit BYOH Schattenverwaltung

Eine dedizierte Verwaltung Kubernetes-Domäne besitzt CAPI-Ressourcen für mehrere unabhängige Workload-Cluster. Die Referenzverwaltungsinfrastruktur nutzt **Bring Your Own Host (BYOH)**: Managementhosts können bereitgestellt und später ersetzt werden, ohne dass ein bereits existierender Bare-Metal Kubernetes-Cluster angenommen wird. Die Verwaltung Kubernetes-Distribution ist von dieser Architektur nicht vorgeschrieben.

Für den geplanten Austausch wird ein zweites BYOH-basiertes *Green*-Managementcluster erstellt, während *Blue* der aktive Eigentümer bleibt. Die komplette Managementdomäne wird als eine logisch autorisierte Übertragung übergeben. Es gibt keinen pro Workload-Cluster progressiven Zug. Workload-Cluster sind **nicht blau/grün ersetzt**; nur die Managementebene ändert sich.

Das zentralisierte Modell vereinfacht die gemeinsame Governance- und Kompatibilitätspolitik und erhöht gleichzeitig den Explosionsradius eines Management-Plane-Vorfalls. Es erfordert daher einen stärkeren Fecht-, Backup-, Audit- und Recovery-Vertrag.

## Bootstrap ohne permanente Managementabhängigkeit

![OpenKubes VM und Art Bootstrap mit selbstgesteuertem Pivot und zentralem BYOH Pfad](diagrams/bootstrap-pivot.svg)

*Abbildung 2 — Leichtes VM/kind/CAPI/BYOH Bootstrap, das die unterschiedlichen Pivot- und zentralisierten Managementergebnisse zeigt.*

Der OpenKubes Referenz Bootstrap-Pfad ist bewusst leicht:

```text
Operator / Git configuration
          |
          v
Disposable VM + kind
          |
          v
Cluster API + BYOH Provider
          |
          +----> Provision or prepare BYOH management Kubernetes
          |
          +----> Bootstrap workload Kubernetes (appropriate topology)
```

Unsere Scaleway Einweg-Laborreferenz spaltet Infrastruktur in **Stack A**, einen Management-VM mit kind/CAPI/BYOH und Netzwerkzugriff sowie **Stack B**, separat verwaltete verfügbare Workload-Testressourcen. Das Labor verwendet unabhängige OpenTofu-Status-, Sicherheitskontrollen und eine bewusste Vernichtungsanordnung. Diese Details beschreiben ein **Testprofil**, keine universelle Verwaltungsanforderung. Ein einzelner VM ist kein hoch verfügbarer Produktionsmanager. <!-- provider-neutrality: allow (existing pinned CAPI lab reference localized from its reviewed English source) -->

Bootstrap, selbstgesteuerter Pivot, Blue/Green-Übergabe und Disaster Recovery sind separate autorisierte Workflows. Infrastrukturbereitstellung darf keine Überraschung auslösen `clusterctl move`, und die Zerstörung eines Test Workload Stacks darf den Management Stack nicht implizit zerstören oder umgekehrt. Produktionsworkload Cluster sind nicht verfügbar, nur weil ein Laborprofil ist.

## Vier verschiedene Arten von Zustand

| Besorgnis | Quelle / Behörde | Auswirkungen der Rückforderung |
| --- | --- | --- |
| Gewünschte Cluster-Konfiguration | Überarbeitete Git-Revisionen | Rekonstruieren von Erklärungen und beabsichtigten Fassungen |
| Beobachtete Managementlaufzeit | CAPI/Kubernetes API, extern gesichert | Objekte, Referenzen, Identitäten und Geheimnisse wiederherstellen |
| Tatsächliche Infrastruktur | Bestehende Cloud-Instanzen, Bare-Metal Maschinen, BYOH Agenten, Workload APIs | Die physische Realität entdecken und versöhnen, anstatt die Sicherungswahrheit anzunehmen |
| Genehmigtes Lebenszykluseigentum | Unabhängig fortbestehende Eigentumsaufzeichnung **plus effektives Fechten** | Exklusives Schreiben überprüfen, bevor die Controller wieder aufgenommen werden |

Git ist die **deklarative Quelle der Wahrheit**, nicht ein Ersatz für jede generierte Kubernetes-Ressource. Die `ok` CLI kann einen zwingenden `ok up -f`-Workflow akzeptieren und gleichzeitig genügend angewandte Konfiguration und Provenienz für Git-Synchronisation und -Wiederherstellung beibehalten. Eine ConfigMap/Secret-Kopie im Cluster kann Forensik helfen, darf aber nicht die einzige Quelle werden.

Der Eigentumsrekord wird nicht nur in dem von ihm geschützten Management-Cluster platziert; er muss den vollständigen Verlust dieses Clusters überleben. Es ist keine Lizenz, einen anderen allgemeinen Rahmen für die Sollzustandsabgleich zu schaffen.

## Eigentum und Fechten: die Sicherheitsgrenze

Ein minimaler versionierter **Management Ownership Contract** zeichnet auf:

- Immutierbare Domänen- und Eigentümerkennungen;
- Erwartete Eigentumsepoche und eine monoton wachsende Nachfolgeepoche;
- Betriebskennung, Phasen-, Berechtigungs- und Nachweisreferenzen;
- Ergebnisse der Quellen- und Zielzaunprüfung;
- Gewünschte Git-Revision und ein begrenzter Migrationsbereich.

Die zentrale Invariante ist:

`active_effective_writers(management_domain) <= 1`

Eine atomar gebundene Registrierungsänderung (z.B. Compare-and-Swap) zeichnet die Entscheidung auf; sie setzt sie nicht** von sich aus durch. Kubernetes Leases sind nützlich für kooperierende Prozesse, widerrufen aber nicht die Cloud eines partitionierten Controllers oder BYOH Anmeldeinformationen. Ein robuster Plan muss eine effektive Schreibverweigerung für den alten Manager und eine zielseitige Schreibbarriere bis zur expliziten Aktivierung nachweisen.

Eine Periode mit **no** aktivem Lebenszyklusmanager ist akzeptabel. Eine Periode mit **zwei** wirksamem Manager ist nicht. Wenn das Zäunen unsicher ist, muss die Übergabe oder Wiederherstellung beendet sein.

Bestehende CAPI-Abgleich- und Provider-APIs bleiben für den Clusterlebenszyklus verantwortlich. Der OpenKubes-Vertrag beschreibt Autorisierung, Phasenübergänge, Evidenz und providerspezifische Fechtfunktionen. Er führt CAPI nicht um.

## Geplante Blau/Grüne Management-Übergabe

![Domain-Scoped BYOH blau grün CAPI Management Übergabe mit verifiziertem Fechten und Besitzepoche](diagrams/blue-green-handover.svg)

*Abbildung 3 — Variante A: domänenskopierter Managementtransfer, nicht Workload-Cluster-Migration.*

**Scope: Die gesamte Management-Domäne, Variante A.** Blue und Green dürfen nicht gleichzeitig verschiedene Teilmengen derselben Domain als Teil des ersten Übergabedesigns besitzen.

1. **Prepare Green.** Bauen Sie ein separates BYOH Management Cluster und installieren Sie kompatible Kubernetes, CAPI und Provider. Es besitzt keine aktive Lifecycle Schreibautorität.
2. **Run compatibility gates.** Verifizieren Sie Anbieterverträge, CRDs und gespeicherte API-Versionen, Kubernetes skew, den kompletten Satz von Workload-Cluster-Versionen der Domain, BYOH Agenten und Anmeldeinformationen.
3. ** Quiesce Blue.** Entwässerung oder sicher beenden Upgrades, Ersatz, Sanierung und zerstörerische Lebenszyklus-Operationen.
4. **Zeuge und verifizieren.** Blockieren Sie unabhängig Blues effektive schreibt und pflegen Sie eine separate effektive Ziel Schreibbarriere.
5. **Move supported objects.** Execute an inventaryed `clusterctl move`; handle Shared/Global Objects, Secrets, Owner References und providerspezifische Resources explizit. Behandeln Sie Teilabschluss als erzielbaren Zwischenfall, nicht als retryable Transaktion.
6. **Verify.** Reconcile the moved object inventory from running infrastructure **ohne produktive Mutationen** zuzulassen und BYOH Host- und Maschinenbindungen zu validieren.
7. **Commit and activate.** Generieren Sie die nächste Besitzepoche für die gesamte Domain und aktivieren Sie Greens effektiven Schreibpfad erst nach allen Anforderungen.
8. **Retire Blue.** Erhalten Sie Beweise, widerrufen alte Anmeldeinformationen und Stilllegung nur, wenn Isolation unabhängig bestätigt wurde.

**Critical caveat:** `clusterctl move` ist ein Objektmigrationsmechanismus, nicht ein Transaktionsmanager, Access-Control-Gate, universelles Backup-Dienstprogramm oder automatisches Rollback Primitive. Ziel-CAPI-Controller können mit der Abgleichung beginnen, da verschobene Objekte nicht mehr verwendet werden; die *effektive* Schreibbarriere des Ziels muss dieses Verhalten überleben. Die Kompatibilitäts- und Isolationsstrategie muss mit den tatsächlichen Anbietern und der CAPI-Version getestet werden.

Nachdem Green aktiv wird, ist die Umstellung auf Blue eine **neue autorisierte Migration** und kein automatischer Rollback. Fehlerhafte oder unterbrochene Bewegungen erfordern einen gefrorenen Zustand und ein explizites Inspect-and-Recover-Verfahren.

## BYOH Host-Identität ist keine Management-Identität

Bestehende BYOH-Hosts bleiben bei Änderungen des Managements an ihren bestehenden Workload-Clustern hängen. Wir müssen unterschiedliche Identifikatoren und Vertrauensverhältnisse bewahren und validieren:

| Identität / Beziehung | Erforderliches Ergebnis |
| --- | --- |
| Immutierbare Workload-Cluster-Identität | Unverändert |
| CAPI Machine/MachineSet und Provider-IDs | Rekonstruiert und abgestimmt auf die Live-Infrastruktur |
| Stabile BYOH Host-Identität | Keine doppelte Identität oder Zuordnung |
| Bindung zwischen Host und Cluster | Bestehende Mitgliedschaft beibehalten |
| Registrierung von BYOH-Agenten | Explizit validiertes Reattachment/Reconnect |
| Management API und CA Vertrauen | Sichere Beglaubigung/Vertrauensmigration oder Wiedereinschreibung |
| Aktualisierung von Kubernetes während des Fluges | Blockiert die Übergabe, es sei denn, ein speziell nachgewiesener sicherer Checkpoint existiert |

Ein DNS-Alias allein bewahrt Kubernetes API nicht. Ein neu erstellter Typ/API-Endpunkt kann eine andere Zertifizierungsbehörde, Agent-Registrierungsstatus und Anmeldeinformationen haben. Beantragen Sie keine transparente Agentenverbindung, bevor providerspezifische Tests es beweisen.

## Git-First Backups mit Velero und S3-kompatiblem Speicher

Git speichert gewünschte Deklarationen und Versionshistorie. Velero ist der vorgeschlagene komplementäre Mechanismus, um erforderliche namespaced und cluster-scoped Kubernetes Managementressourcen, einschließlich relevanter CAPI und BYOH benutzerdefinierte Ressourcen und Geheimnisse zu sichern, um **Objektspeicher außerhalb der Managementfehlerdomäne**.

Das Scaleway Referenzlabor kann Scaleway Object Storage verwenden. MinIO und andere geeignete S3-kompatible Implementierungen bleiben Deployment-Optionen. Keine MinIO Prozess- oder Objektspeicherabhängigkeit sollte ausschließlich auf die gesicherte Management VM gesetzt werden. <!-- provider-neutrality: allow (existing pinned CAPI lab reference localized from its reviewed English source) -->

Die Produktionssicherungsrichtlinie muss Verschlüsselung, Zugriff auf die wenigsten Rechte, Retention, Wiederherstellung des Zugriffs, CRD/Version Kompatibilität, geheimer Lebenszyklus, Wiederherstellungspunkte und Backup-Verifikation adressieren. Der Betreiber muss die erforderlichen Ressourcen inventarisieren, anstatt davon auszugehen, dass eine Standard-Backup-Konfiguration abgeschlossen ist.

Velero-Backups sind Betriebswiederherstellungsmaterial, nicht die gesamte deklarative Wahrheit und keine Beweise dafür, dass wieder hergestellte Controller sicher mit dem Schreiben beginnen können.

## Rückgewinnung der kalten Katastrophe nach Gesamtverlust des Managements

![Cold Management Disaster Recovery mit externem Git und Velero Zustand plus sicheres BYOH Reattachment](diagrams/disaster-recovery.svg)

*Abbildung 4 — Rekonstruktion des Managements mit externen Wiederherstellungsquellen und expliziter Reattachment-Zulassung*

Ein vollständig verlorener Blue Manager kann nicht als Quelle für normales `clusterctl move` dienen. Disaster Recovery folgt stattdessen einem eigenständig autorisierten **kalten Umbau und Wiederanhaftung**:

1. **Deklarieren und Einfrieren des Vorfalls.** Die betroffene Management-Domäne aufzeichnen, automatische Infrastrukturmutationen unterdrücken und eine Recovery Operation ID erstellen.
2. ** Beweisen Sie effektive alte Besitzer Fechten.** Nur Verlust der Konnektivität ist unzureichend: Blau könnte online zurückkehren oder in der Lage bleiben, Hosts zu erreichen.
3. **Rebuild a fresh management environment.** Benutze Git und den extern erhaltenen Infrastrukturzustand; stage den kompatiblen CAPI/BYOH Stack im schreibisolierten Modus.
4. **Restore Managementdaten.** Ausgewählte CAPI/BYOH-Ressourcen und Geheimnisse aus verifiziertem Velero/S3-Backupmaterial mit gültiger CRDs und Conversion-Unterstützung wiederherstellen.
5. **Vergleichen Sie Realität und wiederhergestellten Zustand.** Überprüfen Sie vorhandene Instanzen, physische Hosts, Maschinen-/Anbieter-IDs, verwaiste oder neu erstellte Ressourcen, geänderte Anmeldeinformationen, Upgrades während des Fluges und Agent/API Vertrauen.
6. ** Autorisieren Sie eine neue Epoche.** Nehmen Sie die Rückforderung Entscheidung in der unabhängigen Eigentümer Backend und behalten die Genehmigungen und Beweise.
7. **Fortsetzung und Beobachtung.** Erst jetzt erlauben produktive CAPI und BYOH Sollzustandsabgleich, Überprüfung auf unbeabsichtigte Infrastrukturmutationen und laufende Workload-Gesundheit.

Ein veraltetes Backup kann eine Maschine beschreiben, die nicht mehr existiert oder einen nach der letzten Sicherung registrierten BYOH-Host auslässt. **Das wiederhergestellte Objekt darf nicht sofort als Anweisung behandelt werden, Infrastruktur neu zu erstellen oder zu löschen.** Eine Wiederherstellung ist ein Inspektions- und Wiederherstellungsstadium, bis das Abgleichtor vorbei ist.

Der Zielfehler-Modus ist ein *vorübergehend nicht verwalteter, aber immer noch ausgeführter* Workload-Cluster – nicht zwei konkurrierende Manager oder automatisierte Re-Creation.

Recovery-Point- und Recovery-Time-Ziele (RPO/RTO) gehören zu den Serviceanforderungen jeder Managementdomäne. Diese Architektur beansprucht keine universelle Null-Datenverlust- oder Null-Downtime-Garantie.

## Kompatibilitäts-Gates als erstklassige Verträge

Ein Management-Ersatz muss kompatible Versionen über das Management hinweg nachweisen. Kubernetes, CAPI Core-, Bootstrap- und Control-Plane-Anbieter, Infrastrukturanbieter, CRD-Schemas, Conversion-Webhooks, persistente Objekte und jedes verwaltete Workload Kubernetes version. BYOH identity/agent und credential compatibility ist gleichermaßen materiell.

Das Gate sollte **PASS**, **BLOCKED** oder **REQUIRES_VALIDATION** zurückgeben. Unbekannt ist kein permissiver Pass. Die Ergebnisse müssen die exakte Versionsmatrix, betroffene Cluster, erforderliche Bescheinigungen und Evidenz-IDs enthalten.

CAPI/Kubernetes Version skew und Anbietervertragsregeln ändern sich mit Releases: Bewahren Sie diese Fakten in einer beibehaltenen Kompatibilitätsmatrix auf, die von den tatsächlich getesteten vorgelagerten Releases bezogen wird, anstatt einen erratenen universellen Versionsbereich in diese Blaupause einzufrieren.

## Governance ohne eine andere Kontrollebene

OpenKubes verwendet GitOps (wie Flux oder Argo CD, je nach Bereitstellungsprofil) für geprüften gewünschten Zustand, `ok` CLI für explizite Lebenszyklusoperationen, bestehende CAPI zur Abgleichung und einen kleinen Eigentums-/Fechtungsvertrag zur sicheren Steuerungsübertragung. Der Vertrag kann über bestehende Zutrittskontrolle, geheimes Management, einen unabhängigen State Store und anbieterspezifische Fechtadapter umgesetzt werden.

Eine zukünftige Kubernautic-Integration kann Kompatibilität analysieren, Recovery-Aktionen vorschlagen, Beweise zusammenstellen und die Genehmigung anfordern. Es darf nicht unkontrollierte CAPI oder Anbieter schreiben Autorität nur durch eine Empfehlung erwerben.

## Sicherheits- und Ausfallfälle zu testen

Bevor eine Produktionsbereitschaft geltend gemacht wird, muss eine E2E-Matrix Folgendes festlegen:

- Bootstrap/Pivot in einen selbst verwalteten Cluster, einschließlich Controller/Anbieter-Kompatibilität;
- ein domännischer Blue/Green-Transfer ohne Workload-Cluster-Reprovision;
- Beglaubigungs- und API-Endpunktrotation ohne versehentliche BYOH-Host-Duplikation;
- Netzwerk-Partition: Stale Blue erreicht noch immer die Infrastruktur, muss sie aber nicht mutieren können;
- Altblaue Auferstehung nach grüner Aktivierung;
- Teil `clusterctl move` und unterbrochenes Kubernetes/BYOH-Upgrade;
- Gesamtmanagement/API-Verlust, Kaltwiederherstellung von Git/Velero und sicheres Host-Reattachment;
- Fehlende Objekte, veraltete Backups, CRD-Konvertierungsfehlanpassung und nicht verfügbarer Objektspeicher;
- Unabhängig geprüfte Aktivierung und zerstörerische Operation Leugnung.

Dies sind **Akzeptanzszenarien**, nicht eine Behauptung, dass die aktuelle Implementierung sie passiert.

## Was wird umgesetzt und was nicht?

| Kapazität | Veröffentlichungsstatus ab Entwurf des Entwurfs |
| --- | --- |
| Örtliche Art/CAPI/BYOH Bootstrap und Teile des BYOH Lebenszyklus | **Vorherige Projekt-Test-Evidenz berichtet; überprüfen präzise Commits, Versionen und Protokolle vor der Behauptung eines reproduzierbaren E2E-Ergebnis öffentlich** |
| Scaleway Einweg-Management/Workload OpenTofu-Stacks | **Umsetzung in einem separaten Laborrepository im Gange; kein Live-Rollout impliziert** | <!-- provider-neutrality: allow (existing pinned CAPI lab reference localized from its reviewed English source) -->
| Selbstverwaltete CAPI-Pivot über ausgewählte Anbieter hinweg | ** Architekturziel bis zum expliziten E2E-Beweis** |
| Gesamtdomäne BYOH Blue/Green Management Übergabe | **Accepted architecture target; nicht beansprucht implementiert** |
| Unabhängiges Zwangseigentum/Fechtung und Kompatibilitäts-Tor | **Accepted architecture target; nicht beanspruchte Produktion validiert** |
| Velero/S3 Management-Backup und Vollverlust-Kälterückgewinnung | **Accepted architecture target; integrierte Wiederherstellung/Reattachment E2E noch nicht nachgewiesen** |

**Accepted** gilt für die Architekturentscheidung, nicht für eine Implementation oder Service-Level-Zertifizierung. Wir werden Statusbehauptungen durch verknüpfte, überprüfte Testbeweise ersetzen, wenn die Arbeit voranschreitet.

## Architekturentscheidungen

Die Quelle der Wahrheit für diese Blaupause ist die eigenständige OpenKubes CAPI ADR-Serie in `openkubes/ok-cluster`:

- [ADR-CAPI-001 — Management-Topologien](decisions/ADR-CAPI-001-management-topologies.md)
- [ADR-CAPI-002 — Git als deklarative Quelle der Wahrheit](decisions/ADR-CAPI-002-git-source-of-truth.md)
- [ADR-CAPI-003 — Eigentum und Fechten](decisions/ADR-CAPI-003-ownership-fencing.md)
- [ADR-CAPI-004 — Einweg-VM Bootstrap](decisions/ADR-CAPI-004-disposable-bootstrap.md)
- [ADR-CAPI-005 — Git-First und Velero-Assisted Recovery](decisions/ADR-CAPI-005-git-velero-recovery.md)
- [ADR-CAPI-006 — Domain-Scoped Blau/Grün Übergabe](decisions/ADR-CAPI-006-blue-green-handover.md)
- [ADR-CAPI-007 — Kälte-Katastrophenrückgewinnung](decisions/ADR-CAPI-007-disaster-recovery.md)

## Primäre vorgelagerte Verweise

- [Cluster API: `clusterctl move`](https://cluster-api.sigs.k8s.io/clusterctl/commands/move)
- [Cluster API Dokumentation](https://cluster-api.sigs.k8s.io/)
- [Velero-Dokumentation](https://velero.io/docs/)
- [Kubernetes: Koordinierte Führerwahl / Leases](https://kubernetes.io/docs/concepts/architecture/leases/)

---

**Next documentation deliverables:** Vier unabhängig bedienbare SVG-Diagramme (Topologien, Bootstrap/Pivot, Blue/Green Übergabe, Kaltwiederherstellung), gefolgt von der Veröffentlichung der Integration mit [openkubes.org/architecture/](https://openkubes.org/architecture/). Die Architekturübersicht sollte auf diese spezielle Blaupause verweisen, anstatt ihre normativen ADR-Inhalte zu duplizieren.
