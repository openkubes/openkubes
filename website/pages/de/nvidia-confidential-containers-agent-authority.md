# NVIDIA Vertrauliche Container können KI-Schlussfolgerungen schützen. Aber wer kontrolliert den Agenten?

<p class="ok-editorial-dates"><span>Veröffentlicht: <time datetime="2026-11-17">2026-11-17</time></span> <span class="ok-editorial-dates__separator" aria-hidden="true">·</span> <span>Zuletzt aktualisiert: <time datetime="2026-11-17">2026-11-17</time></span></p>

*Warum vertrauliches Rechnen, geregelter Werkzeugzugang und operative Autorität getrennt bleiben müssen.*

*OpenKubes Architektur · November 2026 · Architekturexploration*

> **Status: Architecture proposal — not an integration announce.** NVIDIA Confidential Containers ist eine bestehende vorgelagerte Referenzarchitektur, **keine validierte OpenKubes-Integration**. OpenShell (ADR-Platform-042, Proposed) und optional CMCP (ADR-Platform-044, Draft/Proposed) sind auch keine produktionsqualifizierten Integrationen. Der hier beschriebene End-to-End-Agent-to-Execution-to-Evidence-Pfad ist eine **target-Architektur**, kein gezeigter Produktionsworkflow. Keine neue Bereitstellung, Pilot-, Projektarchiv-, Provider-Auswahl oder Engineering-Budget wird von diesem Artikel autorisiert.

![Conceptual OpenKubes Architektur zeigt gehostete oder externe Agenten, zwei optionale und unabhängige Grenzen für geregelten Werkzeugzugriff und vertrauliche Rückschlüsse, und eine separate kundeneigene Vertrauensdomäne für geschützte menschliche Zulassung, Politik, deterministische Ausführung, Kubernetes Sollzustandsabgleich und unabhängige Beweise. Alle Integrationen werden vorgeschlagen oder nicht validiert.](nvidia-confidential-containers-agent-authority.svg)

*Abbildung: Verantwortlichkeiten und Vertrauensgrenzen – keine implementierte Integrationskarte. Solide Linien beschreiben den beabsichtigten Betriebspfad; gestrichelte Linien beschreiben optionale Inferenz- und Direktzugriffspfade. Das Vertrauen einer vertraulich komputierenden Bescheinigung ist kein Beweis dafür, dass eine Kubernetes-Änderung gelungen ist.*

## Ein KI-Assistent untersucht einen Bankenvorfall

Eine Zahlungsapplikation reagiert nicht mehr. Überwachung zeigt, dass mehrere Kubernetes Workloads nicht bereit sind. Der Operator fragt einen KI-Assistenten:

> Warum versagt die Zahlungsanwendung im Produktionscluster?

Mit genehmigten Tools kann ein AI-Agent Workload-Status, Ereignisse, relevante Protokolle, die letzte Versionsrevision und ein Runbook abrufen. Es könnte ein Image-Pull-Problem oder eine kürzlich geänderte Konfiguration identifizieren und eine Korrekturmaßnahme empfehlen.

Das klingt nützlich, aber vier unabhängige Fragen sind jetzt wichtig:

1. **Wo kann dieser Agent laufen, und was kann er erreichen?** Eine bösartige Anweisung, die in ein Protokoll eingebettet ist, sollte keinen Zugang zu Anmeldeinformationen oder anderen Netzwerken gewähren.
2. **Welche Tools und Ziele dürfen verwendet werden?** Der diagnostische Zugriff eines Entwicklers auf einen Testnamensraum darf sich nicht in eine produktionsweite Sichtbarkeit ausdehnen.
3. ** Wer kann den Kontext sehen, der an das Modell gesendet wird?** Diagnostische Daten können Architektur, interne Identifikatoren, Konfiguration oder versehentlich protokollierte Geheimnisse aufdecken.
4. **Wer entscheidet, ob der vorgeschlagene Fix die Produktion verändern kann – und wie werden wir das Ergebnis überprüfen?** Eine plausible Empfehlung und ein erfolgreicher Tool-Call sind weder Autorität noch Beweis für Konvergenz.

Das sind verschiedene Probleme. Eine MCP-Verbindung beantwortet keine von ihnen selbst. Ein fähigeres Modell entfernt sie auch nicht.

**Die Verbindung eines Agenten mit Kubernetes ist einfach. Kubernetes zu ändern, ist eine separate, viel härtere technische Entscheidung.**

## Vier Grenzen, vier Verantwortlichkeiten

### 1. Trennen Sie die Agent-Laufzeit

Agenten lesen Dokumente und Protokolle, rufen APIs auf und führen manchmal Code aus. Untrusted Content kann Anweisungen zur sofortigen Einspritzung enthalten, die versuchen, das Verhalten des Agenten zu ändern. Prompte Anweisungen sind keine zuverlässigen Sicherheitsgrenzen. Beglaubigungen, Dateisystemzugriff, Netzwerkaustritt, Prozessisolierung und Ressourcenverbrauch müssen außerhalb des Modells durchgesetzt werden.

[OpenShell](https://github.com/NVIDIA/OpenShell) ist ein **candidate**, unter [ADR-Platform-042](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-042-openshell-hosted-external-agentic-operations.md), für eine plattformgehostete Agentenlaufzeit mit eingeschränkter Ausführung und Zugriff. Seine Eignung, Mieterisolation, Ausfallmodi und Lebenszyklus wurden in OpenKubes nicht validiert.

Darüber hinaus wollen wir **externe Agenten** unterstützen, die in unabhängig verwalteten Umgebungen laufen. Sie müssen ohne Installation von OpenShell dieselben begrenzten Plattformschnittstellen verwenden können. Eine sichere Laufzeit kann einschränken, was der Agent erreicht; es kann nicht entscheiden, ob eine operative Änderung gerechtfertigt ist.

### 2. Regulärer Zugang zu Instrumenten und Informationen

Mit dem [Model Context Protocol (MCP)](https://modelcontextprotocol.io/) können Agenten standardmäßig Werkzeuge entdecken und aufrufen. Es hilft bei der Interoperabilität, löst aber keine Berechtigung für jeden Kunden, Cluster, Namespace oder Betrieb.

Unser vorgeschlagenes **CMCP**-Design ([ADR-Platform-044](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-044-cmcp.md)) ist eine **optional**, providerneutrale Zugriffsebene über zugelassene OpenKubes-Funktionen. Es könnte helfen bei der scoped Tool Entdeckung, Routing und Request Korrelation. Ein Gateway wie Obot ist ein Evaluationskandidat, nicht eine ausgewählte Abhängigkeit.

Entscheidend ist, dass OpenKubes-eigene HTTP/OpenAPI-Verträge dort normativ bleiben, wo sie definiert sind. MCP ist eine begrenzte Projektion, keine zweite Plattform API oder eine Quelle der Ausführungswahrheit. Backends müssen weiterhin den genauen Anrufer, Mieter, Ziel und Betrieb authentifizieren und autorisieren – auch wenn ein Client sich direkt anstelle eines Gateways verbindet.

Weder ein MCP-Server noch ein Gateway erhält eine privilegierte Verknüpfung zum Contract Executor, eine geschützte Freigabe oder einen autoritativen gewünschten Zustand.

### 3. empfindliche KI-Inferenz schützen

Jetzt erreichen wir ein Sicherheitsproblem, das leicht zu übersehen ist.

Der Agent kann berechtigte Berechtigung haben, Kubernetes-Ereignisse und Protokolle zu lesen. Um jedoch darüber nachzudenken, sendet er häufig einen prompten und abgerufenen Kontext an einen Schlussfolgerungsdienst. Dazu können interne Netzwerknamen, Bereitstellungskonfigurationen, Fehlerbehebungsdetails, regulierte Daten, die versehentlich in Protokollen vorhanden sind, oder empfindliche Incident Timelines gehören.

**Die Minimierung von Daten muss an erster Stelle stehen.** Die Plattform sollte vermeiden, unnötige Daten abzurufen, Geheimnisse zu redacten, Quellberechtigungen durchzusetzen und sensible Inhalte einfach deshalb weiterzuleiten, weil ein Modell sie verlangt. Selbst nach diesen Vorsichtsmaßnahmen kann ein gültiger diagnostischer Kontext vertraulich bleiben.

Transportverschlüsselung schützt Daten auf dem Weg zum Schlussfolgerungsdienst; Verschlüsselung im Ruhezustand schützt gespeicherte Daten. Während der normalen Berechnung ist Klartext in der Regel für die Anwendung zugänglich und, je nach Umgebung und Bedrohungsmodell, potenziell für privilegierte Infrastrukturkomponenten.

**Confidential Computing zielt darauf ab, diese Exposition zu reduzieren *während die Daten verarbeitet werden*.** Es führt hardwareverstärkte Isolation, messbare Ausführungsumgebungen und Mechanismen zur Überprüfung eines Workloads vor der Freigabe geschützter Ressourcen ein.

Dies macht kein Modell wahrheitsgemäß, immun gegen prompte Injektion oder automatisch mit jeder regulatorischen Anforderung. Es adressiert eine andere Frage: *Wem müssen die Daten während der Inferenz vertraut werden?*

### 4. Operative Behörde getrennt halten

Ein isolierter Agent, ein scoped-Tool-Aufruf und vertrauliche Rückschlüsse können alle genau so funktionieren wie geplant — und der Agent kann immer noch die falsche Handlung empfehlen.

OpenKubes schlägt daher eine strikte Trennung zwischen **reasoning** und **autority** vor. Agenten können **non-authoritative Kandidaten** untersuchen und einreichen.Die vertrauenswürdige Plattform besitzt Identität, Provenienz, Kanonikalisierung, geschützte menschliche Zulassung, Politikbewertung, übergangsgebundene Autorisierung, deterministische Ausführung, gewünschte Annahme durch den Staat, Controllerabstimmung und unabhängig gewonnene Beweise.

Keine Modellausgabe, Inferenzbescheinigung, Gateway-Audit-Ereignis oder Agent-Erfolgsbotschaft kann diese Verantwortlichkeiten ersetzen.

**AI schlägt vor. Vertrauenswürdige Systeme genehmigen und ausführen. Unabhängige Beweise überprüfen.**

## Warum NVIDIA Confidential Containers eine interessante Referenzarchitektur ist

Für die vertrauliche Schlussfolgerungsgrenze ist unser ** erster Referenzkandidat** [NVIDIA Confidential Containers](https://docs.nvidia.com/confidential-computing/containers/overview). NVIDIA dokumentiert eine Kubernetes-Deployment-Architektur, die vorgelagerte Open-Source-Bausteine mit unterstützter NVIDIA Confidential Computing-Technologie kombiniert. Die erste allgemein verfügbare Referenzarchitektur wurde im April 2026 veröffentlicht.

Hier ist die Idee in der Praxis:

- *Kubernetes** plant und verwaltet die Workloads, aber Kubernetes-Zulassung oder ein Pod, das `Running` ist, stellt keine vertrauliche Ausführung her.
- *Kata Containers** betreibt eine Kapsel innerhalb einer leichten virtuellen Maschine, anstatt die gewöhnliche Container-Host-Kernelgrenze zu teilen.
- **Unterstützte vertrauliche CPUs und NVIDIA GPUs** bieten eine hardwaregestützte Isolation und Messungen für die CPU/GPU-Workload, abhängig von besonderen Hardware-, Firmware-, Laufzeit- und Topologieanforderungen.
- **Trustee** koordiniert Bescheinigung und bedingte Schlüsselfreigabe. Es überprüft Beweise gegen unabhängig konfigurierte Vertrauens- und Referenzwertrichtlinien, bevor sensible Ressourcen in eine verifizierte Umgebung freigegeben werden.
- **Die Anwendung und ihr Client** müssen noch einen sicheren, korrekt gebundenen Datenpfad etablieren. Hardware-Bescheinigung allein verhindert nicht die Protokollierung oder Exfiltrierung von Klartext durch eine schlecht entwickelte Anwendung.

### Ein konkretes Beispiel: Verifizieren, bevor sensibler Kontext freigegeben wird

Stellen Sie sich vor, eine Organisation hat ein verschlüsseltes Modell-Artefakt oder ein geschütztes Schlussfolgerungsgeheimnis. Vor der Freigabe verlangt eine vertrauenswürdige Komponente kryptografische Bescheinigungen über die vertrauliche Arbeitsbelastung. Der konfigurierte Prüfer überprüft, dass Beweise gegen genehmigte Plattformmessungen und Richtlinien. Wenn die Überprüfung fehlschlägt oder der Vertrauenskontext unvollständig ist, muss das Geheimnis **nicht** freigegeben werden.

Der geschützte Arbeitsaufwand kann dann autorisierten Kontext innerhalb der gemessenen Umgebung verarbeiten, sofern die gesamte Datenpfad- und Anwendungskonfiguration dem beabsichtigten Sicherheitsprofil entspricht.

Das ist sinnvoller, als nur die Worte *"in einem sicheren Container laufend" zu glauben.* Es bietet einen technischen Mechanismus zur Überprüfung bestimmter Eigenschaften der Computerumgebung.

Aber die Bescheinigung muss genau interpretiert werden: **sie legt Grenzen in einer Ausführungsumgebung fest; sie beweist nicht, dass eine KI-Antwort korrekt ist, dass Aufforderungen keine sensiblen Informationen enthalten oder dass ein Kubernetes-Betrieb konvergiert ist.**

### Was NVIDIA vertrauliche Container nicht lösen

Vertrauliche Container sind keine Drop-In-Fähigkeit für beliebige Kubernetes-Cluster. Die dokumentierte Bereitstellung von NVIDIA erfordert spezifische unterstützte Hardware/Software-Konfigurationen; die Referenzimplementierung hat auch Einschränkungen in Bezug auf GPU-Zuweisung, Containerlaufzeit und Virtualisierung. Teams müssen Kapazität, Treiber, Patching, Upgrades, Recovery und Preis/Leistung bewerten.

Es kombiniert auch **Open-Source-Komponenten mit NVIDIA-spezifischer Hardware und Software**. Wir sollten den gesamten Stack nicht als herstellerneutral oder vollständig Open Source beschreiben.

OpenKubes hat diese Integration **nicht** validiert. Der Grund, sie zu studieren, ist architektonisch: es zeigt ein mögliches *selbstgehostetes, Kubernetes-natives Confidential Inference Profil*, das einem Unternehmen mehr Deployment Control als ein verwaltetes API geben kann.

Technische Details finden Sie unter [NVIDIAs Referenzarchitektur](https://docs.nvidia.com/confidential-computing/containers/overview), [unterstützte Funktionen und Einschränkungen](https://docs.nvidia.com/confidential-computing/containers/overview#limitations-and-restrictions) und [Confidential Containers Trustee attestation](https://confidentialcontainers.org/docs/attestation/).

## Was ist mit Privatemode AI und Tinfoil?

Selbst-Hosting vertrauliche GPUs ist nicht die richtige operative Wahl für jede Organisation. Es kann spezielle Infrastruktur erfordern, eine Schlussfolgerung Operations Team, Modell Lebenszyklus-Management und laufende Kapazitätsinvestitionen.

Ein verwalteter vertraulicher Schlussfolgerungsdienst kann für einige Workloads besser geeignet sein. [Privatmode AI](https://docs.privatemode.ai/) von Edgeless Systems und [Tinfoil](https://tinfoil.sh/inference) sind zwei Alternativen, die eine Bewertung wert sind. Sie bieten unterschiedliche Ansätze zur Datenschutzerhaltung von Schlussfolgerungen und Überprüfungen, ohne dass jeder Kunde einen vollständigen GPU-Infrastrukturstack betreiben muss.

**Weder wird für regulierte OpenKubes-Bereitstellungen ausgewählt, integriert, unabhängig validiert oder qualifiziert.** Wir gehen auch nicht davon aus, dass die Dienste identische Bedrohungsmodelle oder gleichwertige Überprüfungen liefern.Jedes muss separat bewertet werden: Bescheinigung, Datenpfade, Identität, Aufbewahrung, Datenresidenz, Lizenzen, Betriebsverfügbarkeit, Auditrechte und Exit-Arrangements.

Für OpenKubes ist das architektonische Ziel ein austauschbares **Inference-Provider-Profil**. Eine Organisation kann eine zugelassene selbstgehostete Implementierung oder einen Managed Service wählen, abhängig von ihren eigenen Sicherheitsanforderungen. Umstellende Anbieter dürfen nicht obligatorische Bescheinigungen, Datenhandhabungen oder andere Vertrauensbedingungen stillschweigend herabsetzen. Wenn ein erforderlicher Schutz nicht festgestellt werden kann, sollte diese Schlussfolgerungsanfrage nicht geschlossen werden, anstatt auf einen nicht geprüften Anbieter zurückzugreifen.

**Own die Verträge, nicht die Komponenten.**

## Eine sichere Zwischenfallreise: von der Beobachtung bis zum unabhängig überprüften Ergebnis

Lassen Sie uns zur ausfallenden Zahlungsanwendung zurückkehren. Die folgende Sequenz beschreibt unsere **vorgeschlagene End-to-End-Architektur**, nicht einen implementierten OpenKubes-Workflow.

**1. Beobachtet.** Ein Operator oder Monitoring-Signal identifiziert einen Vorfall. Die Anfrage hat eine authentifizierte Identität und ein zulässiges Untersuchungsziel.

**2. Investigate.** Der Agent verwendet zugelassene Read-only-Diagnose – optional über CMCP/MCP exponiert –, um scoped Ereignisse, Workload-Bedingungen und quellgebundene Runbooks abzurufen. Das Backend erzwingt den tatsächlichen Ressourcenumfang. Der Agent kann einen zugelassenen Inferenzanbieter verwenden, um minimierten Kontext zu interpretieren; wenn eine vertrauliche Schlussfolgerung erforderlich ist, muss sein Verifikationsprofil übergeben werden.

**3. Vorschlag.** Der Agent schlägt vor, eine Konfigurationsänderung nur als **Kandidat**. Der Kandidat hat keine Berechtigung, Kubernetes zu ändern, geschützte Git-Referenzen, Richtlinien oder Zuschüsse.

**4. Protected review.** Vertrauenswürdige Mechanismen fügen Provenienz bei und deterministisch kanonischisieren den vorgeschlagenen Übergang gegen die maßgebliche Vorgängerrevision. Eine erlaubte menschliche Überprüfung und genehmigt den **exakten semantischen Übergang**, einschließlich Ziel- und Effektive Defaults. Das derzeit vorgeschlagene agent-originierte Mutationsdesign erfordert diese geschützte per-transition menschliche Zulassung.

**5. Autorisieren und ausführen.** Unabhängige Richtlinienprüfungen evaluieren den Übergang. Ein eingeschränkter, kurzlebiger, Single-Use-Zuschuss bindet die Berechtigung an diesen exakten Übergang. Ein deterministischer Vertragsvollstrecker überprüft den Zuschuss und verwendet Compare-and-Swap-Semantik für die gewünschte Zustandsakzeptanz. Bestehende CAPI, GitOps oder andere Kubernetes Controller eigene Sollzustandsabgleich.

**6. Unabhängig prüfen.** Unabhängige Beobachtung und ordnungsgemäß gebundene Ausführungsaufzeichnungen stellen fest, ob ein **historisches Ergebnis** verifiziert, abgelehnt oder nicht ausreichend belegt werden kann. Ein Agent, der *"done"* oder ein Werkzeug, das HTTP 200 zurückgibt, ist kein Beweis für Konvergenz. **Aktuelle Clustergesundheit** ist eine separate, sich ändernde Beobachtung und darf nicht mit dem historischen Übergangsergebnis verwechselt werden.

Ein unsicheres Akzeptanz- oder Ausführungsergebnis ist keine Lizenz, um blind zu wiederholen. Fail-closed Handling und das bestehende Recovery-Protokoll sind unerlässlich.

Diese Trennung bedeutet, dass weder der gehostete Agent noch ein externer Agent, der Inferenz-Provider, CMCP oder ein optionales Gateway zur Quelle der operativen Autorität wird.

## Was wird umgesetzt, vorgeschlagen und noch nicht validiert?

Die Unterscheidungen sind mehr als die Attraktivität des Diagramms.

| Kapazität | Derzeitige Charakterisierung |
| --- | --- |
| Read-only Diagnose HTTP/OpenAPI Verträge und ausgewählte MCP Adapter | ** Bestehende Stiftungen**, keine vollständige Endbenutzer-Multitenant-Zulassung oder ein Agent-to-Mutation-Pfad |
| Dokumentationsabruf und Quellenreferenzen | ** Bestehende Adapter/PoC-Stiftungen**, keine vollständige Betriebs-Wissensgarantie |
| Begrenzte Genehmigung, Runner und Empfangsbausteine | ** Bestehende Teilimplementierungen**; Integration und unterstützte Live-Exekutionsverträge erfordern Bestätigung |
| Integration von OpenShell gehosteten Agenten (ADR-042) | ** Vorgeschlagen und unvalidiert** |
| CMCP optionale Zugangs-/Beweisverträge (ADR-044) | **Entwurf/Vorschlag**; Gateway und Live-Integration unentschieden |
| NVIDIA Vertrauliche Container in OpenKubes | **Externe Referenzarchitektur; Integration nicht implementiert oder validiert** |
| Privatemode AI und Tinfoil in OpenKubes | **Alternative Kandidaten; nicht ausgewählt oder validiert** |
| Vollständiger Agent → Genehmigung → Ausführung → Beweispfad | ** Vorgeschlagenes End-to-End-Ziel**, keine nachgewiesene Produktionsfähigkeit |
| CMCP Offline-Vertragsnachweis (Schritt A) und anschließender Live-Beweis (Schritt B) | **Deferred**, die jeweils eine ausdrückliche Autorisierung und Akzeptanz erfordern |

Der erste CMCP-Offline-Vertragsnachweis, wenn er gesondert genehmigt wird, würde nur ein begrenztes Befestigungs- und Prüferprofil schaffen. **nicht** würde einen Live-, Multi-Tenant Kubernetes-Mutationsworkflow oder eine vertrauliche Schlussfolgerung beweisen. Eine Live-Integration erfordert separat überprüfte Verträge, geschützte Zulassung, Sicherheitstests und Betriebseigentum.

## Was muss vor Produktionsansprüchen validiert werden?

- **Agent Runtime:** blockierte Netzwerk- und Anmeldepfade, Mieterisolation, Lebenszyklus, Upgrade/Rollback und Bypass-Tests mit Direktautorität.
- **MCP/CMCP:** authentifizierter Endbenutzer- und Zielbereich, Gateway Bypass Denial, Tool-Berechtigungen, Audit-Redaktion, Fehlerverhalten und Portabilität ohne obligatorisches Gateway.
- **Konfidenzielle Schlussfolgerung:** unterstützte CPU/GPU-Profile, überprüfbare Attestierung und Vertrauensanker, Key-Release-Richtlinie, sicherer Clientdatenpfad, Protokollierung und Aufbewahrung, Fehlerbehandlung und operative Leistung.
- **Vertrauensoperationen:** Server-geprüfte Kandidatenherkunft, exakte menschliche Zulassung, unabhängige Richtliniengenehmigung, Einweg- und Wiederholungsschutz, CAS-Zulassung, Controllerbeobachtung und unabhängige Nachweisprüfung.
- **Regulierte Bereitstellung:** vertragliche, organisatorische, Datenresidenz, Auditierung, Verfügbarkeit und Exit-Anforderungen entsprechend dem tatsächlichen Kunden und Workload. Vertrauliches Rechnen ist keine automatische Compliance-Zertifizierung.

Auch die Verfügbarkeit spielt eine Rolle. Vertrauliches Rechnen garantiert für sich allein keine Verfügbarkeit, und eine optionale KI-Integration darf nicht zur Abhängigkeit von normalen Kubernetes-Operationen werden.

## HITL oder HOTL? Skalierung der KI-Autonomie ohne Kontrolle zu verlieren

**Human-in-the-Loop (HITL) wird zu einem Engpass, wenn Hunderte von Agenten für jede Änderung eine Genehmigung benötigen.** Die Zulassungsermüdung kann die Sicherheit untergraben, die sie bieten soll.

Unsere langfristige Richtung ist **human-governed, risiko-based Human-on-the-Loop (HOTL)**: Menschen definieren erlaubte Aktionen und ihre Grenzen; vertrauenswürdige OpenKubes-Komponenten erzwingen diese Grenzen für jede Operation. Anfragen außerhalb des autorisierten Geltungsbereichs werden verweigert oder eskaliert, nie still ausgeführt.

OpenShell kann Agenten isolieren. CMCP kann geregelte Werkzeuge aussetzen. ** Weder gewährt operative Autorität.**

**Heute erfordert unser vorgeschlagener agent-originierter Mutationspfad immer noch die Genehmigung jedes exakten Übergangs.** Gebundenes HOTL ist eine Forschungsrichtung, keine implementierte Fähigkeit oder eine genehmigte Ausnahme. Seine Zulassungskriterien, Widerrufs- und Sicherheitsnachweise erfordern nach wie vor eine separate Architekturentscheidung und Validierung.

**Menschen definieren die Grenzen. OpenKubes setzt sie durch. Unabhängige Beweise überprüfen die Ergebnisse.**

## Die Architektur, die wir bauen

Eine vertrauliche Laufzeit ist keine Betriebserlaubnis. MCP-Konnektivität ist keine Genehmigung. Fernbeglaubigung einer Inferenzlast ist kein Kubernetes-Ergebnisempfang. Und eine erfolgreiche Agentnachricht ist kein Beweis dafür, dass das System gesund ist.

Diese Grenzen ergänzen sich gerade deshalb, weil sie unterschiedliche Fragen beantworten:

**Isolieren Sie den Agenten. Regieren Sie seine Werkzeuge. Schützen Sie sensible Schlussfolgerungen. Halten operative Autorität unabhängig. Überprüfen Sie das Ergebnis.**

Unser Ziel ist es nicht, jeden Sandkasten, Gateway, AI-Modell oder GPU-Stack zu besitzen. Es ist, **offene, versionierte, austauschbare Verträge** für die Operationen zu bewahren, die vertrauenswürdig bleiben müssen, wenn sich diese Technologien ändern.

**Own die Verträge, nicht die Komponenten.**

**AI denkt. Vertrauenswürdige Systeme ausführen. Beweise beweisen.**

**Welche Autorität würden Sie einem KI-Agenten in Ihrer Produktionsumgebung Kubernetes geben – und wie würden Sie beweisen, dass es innerhalb seiner Grenzen blieb?**

---

### Architektur-Quellen und weitere Literatur

- [ADR-Platform-042: Hostierte und externe Agentische Operationen mit OpenShell (vorgeschlagen)](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-042-openshell-hosted-external-agentic-operations.md)
- [ADR-Platform-044: Optionale CMCP-Zugriffs- und Nachweisverträge (Entwurf/Vorschlag)](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-044-cmcp.md)
- [OpenKubes Agentische Operationen Referenzarchitektur](https://openkubes.org/agentic-operations-reference-architecture/)
- [Securing Agentic Operations: OpenShell trifft OpenKubes](https://openkubes.org/openshell-meets-openkubes/)
- [NVIDIA Vertrauliche Container Referenzarchitektur](https://docs.nvidia.com/confidential-computing/containers/overview)
- [Confidential Containers: Trustee attestation](https://confidentialcontainers.org/docs/attestation/)
- [Privatmode AI](https://docs.privatemode.ai/) und [Tinfoil](https://tinfoil.sh/inference) (unvalidierte Alternativen)

*Die CMCP-Architektur baut auf der technischen Analyse und dem Entwurf von Tim Stellfeldt auf.*
