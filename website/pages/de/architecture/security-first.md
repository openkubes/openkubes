# Sicherheit zuerst: Warum OpenKubes mit Sicherheit beginnt

*Sicherheit ist nicht etwas, was wir nach dem Bau einer Kubernetes-Plattform hinzufügen. Es ist etwas, das die Plattform während ihres gesamten Lebenszyklus bewahren muss.*

![OpenKubes-Plattformmodelle — BYOH, vCluster, VNC und HCP — unterstützt von der gleichen Security Erste Grundlage: Identität, Autorisierung, Lebenszyklus und Wiederherstellung.](security-first.svg)

## Warum Sicherheit an erster Stelle steht

Der Aufbau einer Kubernetes-Plattform bedeutet die Kombination von Technologien: Kubernetes, Cluster API, Infrastrukturanbietern, Controllern, Agenten und Automatisierungstools. Jede Komponente verfügt über eigene Berechtigungen und Annahmen. Erbrechte sind jedoch kein geerbtes Vertrauen.

Deshalb ist unsere erste grundlegende Architekturentscheidung bewusst nummeriert **[ADR-Platform-000](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-000-security-first.md)**. Die Nummer ist absichtlich: **Sicherheit kommt vor allem anderen.**

## Was dies in der Praxis bedeutet

**Nur die Berechtigungen, die benötigt werden.** Ein Host, der an einem Cluster arbeitet, darf nicht automatisch Zugang zu den Geheimnissen eines anderen Clusters erhalten.

**Möglich bedeutet nicht autorisiert.** Ein Software-Upgrade ist keine Erlaubnis, eine ganze Maschine zu ersetzen. Signifikante Änderungen erfordern explizite, überprüfbare Autorität – auch wenn der anfragenden Komponente sonst vertraut wird.

**Sicherheit muss den Lebenszyklus überleben.** Ein widerrufenes Anmelderecht darf nicht wieder gültig werden, nur weil jemand ein älteres Backup wiederhergestellt hat. Schutz muss über Installation, Upgrades, Sollzustandsabgleich und Disaster Recovery hinweghalten.

**Recovery sollte sicher sein, nicht unmöglich.** Systeme scheitern, und Betreiber müssen getestete, kontrollierte Wege, um sie zu reparieren. Notfall-Zugang sollte nicht bedeuten, dauerhaft die Sicherheitsgrenze deaktivieren.

**Beweis zählt mehr als Behauptungen.** Eine Politik, die richtig aussieht, ist kein Beweis dafür, dass es funktioniert. Wir testen sowohl erlaubte als auch verbotene Operationen, und wir halten Beweise in Verbindung mit der genauen Software und Umgebung, die wir getestet haben.

Für KI-unterstützte Operationen zeigt der [four-agent OK AI Roadmap](../ai/ai-roadmap.md), wie die Verantwortlichkeiten Assistant, Diagnostic, SRE und Security von einer unabhängigen Ausführungsstelle getrennt bleiben. Generalagent-initiiert HOTL bleibt Forschung, keine Produktionsausnahme von diesen Prinzipien.

## Eine Grundlage, verschiedene Clustermodelle

OpenKubes vereint physische Hosts (**BYOH**), virtuelle Cluster (**vCluster**), virtuelle verschachtelte Cluster (**VNC**) und gehostete Steuerungsebenen (**HCP**). Diese Umgebungen haben unterschiedliche Sicherheitsgrenzen, aber sie teilen die gleichen Erwartungen an Identität, Autorisierung, Lebenszyklusschutz und Erholung.

<div class="ok-security-models-figure">
  <a href="/architecture/kubernetes-models-simple.svg" target="_blank" rel="noopener" aria-label="Öffnen Sie die vier Kubernetes Modelle in voller Größe">
    <img src="/architecture/kubernetes-models-simple.svg" alt="Vier Kubernetes Modelle: Classic BYOH verfügt über eine eigene Steuerungsebene und Arbeiter; Shared-Node vCluster verwendet einen virtuellen API auf Hostknoten; VNC nutzt Gast virtuelle Maschinen auf KubeVirt; HCP trennt ein gehostetes Steuerflugzeug von Mitarbeitern." loading="lazy">
  </a>
  <p><small>Vier Modelle, verschiedene Control Plane und Worker-Grenzen. Wählen Sie das Diagramm, um es in voller Größe zu sehen.</small></p>
</div>

[Erkunden Sie die Kubeception V2 Architektur im Detail](https://openkubes.org/kubeception-v2/).

Unterschiedliche Architekturen. **Die gleichen Grundprinzipien.**

## Sicher durch Vertrag. Verifiziert durch Beweise. Entwickelt für die Wiederherstellung.

**Durch Vertrag sichern** bedeutet, Autorität und Grenzen zu definieren, bevor Komponenten handeln.

**Verifiziert durch Evidence** bedeutet, dass diese Grenzen tatsächlich eingehalten werden.

**Designed for Recovery** bedeutet Wiederherstellung des Dienstes ohne Wiederherstellung widerrufener Autorität.

Die begleitende [Security Discovery v0.2](https://github.com/openkubes/openkubes/tree/main/architecture/security/discovery/v0.2) dokumentiert die Anforderungen, Erkenntnisse und vorgeschlagenen Evidenztests in der Leittechnik. **Die Annahme des ADR bedeutet nicht, dass jede Steuerung bereits implementiert ist oder jedes Deployment-Modell produktionsgenehmigt ist.**

Sicherheit sollte Kubernetes nicht unmöglich machen. Es sollte Kubernetes sicherer zu bedienen machen – auch wenn es schief geht.

> **Sicherheit ist keine Ergänzung zur OpenKubes Architektur. Sicherheit ist, wo OpenKubes Architektur beginnt.**

*Weiter lesen:** [ADR-Platform-000 — Sicherheit First](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-000-security-first.md)
