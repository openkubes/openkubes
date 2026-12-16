# Problemstellung: Standardisierte Plattformdiagnose

**Status:** In Drei-Wege-Überprüfung (Arash / Claude / GPT), Revision 2 — Go veröffentlicht 2026-07-17
**Ursprung:** OK-14 agentische AI-Bewertung (Daniel), eskaliert pro Wirkstoff-Ai-Poc-Leitlinie Teil C
**Datum:** 2026-07-17

## Das Problem

Wenn ein Workload- oder Plattformereignis auf einem OpenKubes-Cluster auftritt, stellt ein Operator heute manuell ein Diagnosebild zusammen: Workload-Status, Ereignisse, Protokolle, Netzwerkpfad (Cilium) und Plattformgesundheit (Prometheus). Dies benötigt 20–60 Minuten von Expertenzeit, produziert nicht standardisierte Ausgabe und skaliert nicht über Cluster (ok-mgmt, ok1-talos, ok2-rmf, ok-shared) oder über Operatoren mit unterschiedlichen Tiefen des Plattformwissens.

## Die Verbraucher zwingen

> Der Betreiber muss während eines Cluster-Ereignisses innerhalb von Minuten einen standardisierten Diagnosebericht — Arbeitszustand, Ereignisse, Protokolle, Netzwerk, Plattformgesundheit — erstellen, von welcher Oberfläche er auch immer aus arbeitet.

Dieser Konsument ist heute real (inzidenter Umgang mit ok1-talos/ok2-rmf), rekursiv und oberflächenunabhängig: derselbe Bericht wird von einem CLI (`ok` — OK-76), einem Chat-Assistenten, Slack oder einem zukünftigen Zwischenfall-Workflow benötigt. Er zwingt daher einen **contract**, keine Werkzeugwahl.

Eine zweite, deutliche Verbraucher zwingt die Sammlung von Beweisen als öffentliche Fähigkeit: ** zufällige Übergabe, Audit und Offline-Expertenprüfung** benötigen Rohdatenbündel ohne Hypothesengenerierung.

## Was ist NICHT das Problem?

- Auswahl zwischen Agenten-Frameworks (Kagent, OpenClaw oder andere). Dies sind Kandidaten-Implementierungsprofile und Verbraucher, nicht die Entscheidung.
- Automatisierte Sanierung. Jeder Schreibpfad zu Clustern ist explizit außer Reichweite und erfordert einen eigenen ADR pro ADR-015.
- Ersetzen der menschlichen Diagnose. Der Vertrag produziert Beweise und Hypothesen; Menschen entscheiden.

## Warum jetzt

OK-14 lieferte ein konkretes Auswertungsergebnis: Kagent ist stark wie eine Kubernetes-native Operations Engine (RBAC pro Cluster/Namespace/Agent/Tool, MCP Tooling, A2A), aber zu schwer als Endbenutzer-Eingangspunkt. Unabhängig davon wurde ein gesprächliches Frontend (OpenClaw) für die persönlich-assistierende Rolle bewertet. Die Koppelung der beiden direkt (Frontend Skill → kagent-spezifische API) würde eine Provider-Wertabhängigkeit erzeugen, die den Backend-Swap-Test fehlschlägt. Das Fenster zur korrekten Definition des Vertrags liegt vor der ersten Integration, nicht danach.

## Einschränkungen (aus engagierten ADRs und Grundsätzen)

1. „OpenKubes besitzt die Verträge, nicht die Komponenten" — der Vertrag lebt in `openkubes/openkubes`, nicht in irgendeiner Frontend-Konfiguration oder im Manifest eines Agenten. Der normative Vertrag ist HTTP + OpenAPI; er darf nicht nur als MCP-Toolbeschreibungen existieren, oder der semantische Vertrag gehört de facto zum Agentenökosystem.
2. „Keine Struktur ohne zwingenden Verbraucher" — Phase 1 beschränkt sich auf das, was die beiden Verbraucher über Kraft; nichts spekulatives.
3. ADR-015 — Schreibzugriff auf Cluster erfordert einen speziellen ADR mit menschlicher Genehmigung; Akzeptierte Risiken AR-1 (Promptinjektion) und AR-2 (GPU Budget) gelten und müssen für diesen Vertrag neu bewertet werden.
4. Kubernetes-Autorisierung bleibt im Cluster (RBAC beim Provider), niemals im Consumer.
5. Reale Provider-Werte (Clusterendpunkte, Anmeldeinformationen, Kagent Manifeste) live in `ok-cluster` (privat), nach der Entscheidung 2026-07-15.
6. Talos vs. RKE2 Unterschiede sind ein Provider-Fähigkeit Delta, nie ein Vertrag Delta – Anbieter erklären Fähigkeiten und melden nicht verfügbare Beweise explizit.

## Entscheidungsfahrzeug

ADR-Platform-021 — **Read-Only Platform Diagnostics Contract** (Revision 3 angehängt). Komponentennamen erscheinen nur in Implementierungsprofilen und Ratationale. Der Titel vermeidet bewusst "Agent" (implianced an implementation) und "AI-Assisted" (der ADR erlaubt explizit ein nicht-LLM Runbook/API Provider). "Read-Only" bleibt durch Phase 2 korrekt: `propose_remediation` generiert Vorschläge, führt aber nichts aus.

## Erfolgskriterien

- Ein Vertragstest kann `investigate_workload`-Ausgabeschema gegen jeden Anbieter überprüfen, ohne Bezug auf Kagent oder OpenClaw.
- Der Tausch des Anbieters (kagen → andere Agenten Laufzeit → einfache Runbook/API-Implementierung) ist für Verbraucher unsichtbar.
- Phase 1 gewährt null Schreibfähigkeit; dies ist allein von RBAC nachprüfbar.
- Fehlende Beweise sind explizit (`status: unavailable` + Grund), nie schweigen.
- Jede endgültige Hypothese trägt `counter_evidence_status` außer `not_checked`.

## Nächster Schritt

Jira Ticket als OK-14 Nachfolger: **"Finale und validiere den Read-Only Platform Diagnostics Contract."** Die erste Implementierung (OpenClaw Consumer + Kagent Provider Profil) ist eine Subtask, nicht das Akzeptanzkriterium des Haupttickets.
