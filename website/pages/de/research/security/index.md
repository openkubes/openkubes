# Sicherheits- und Treuhandforschung

**Menschen regieren. Richtlinien beschränken. Maschinen ausführen. Beweise überprüfen.**

In diesem Bereich wird untersucht, was nötig wäre, um KI-unterstützte Kubernetes-Operationen unabhängig autorisiert, begrenzt, widerruflich und überprüfbar zu machen.

## Forschungspapier 001

### [Über Human-in-the-Loop hinaus: Richtliniengebundene Autonomie im Kubernetes-Betrieb](hitl-hotl-policy-bounded-autonomy.md)

*Status: Rezensierte Forschung.**

[Ansicht des Architekturdiagramms in voller Größe](policy-bounded-autonomy.svg) (native SVG; Nur Forschung).

Eine technische Untersuchung von Human-in-the-Loop (HITL), Human-on-the-Loop (HOTL), geschützten Zulassungen, ständigen Mandaten, Übergangszuschüssen für den einmaligen Einsatz, Identitätsgrenzen, unabhängigen Beweisen und erstattungsfähiger Ausführung.

Der bereits vorgeschlagene agent-originierte Mutationspfad erfordert nach wie vor eine geschützte menschliche Zulassung für jeden exakten Übergang. Breitere HOTL-Ausführung ist eine **zukünftige Forschungshypothese**, keine akzeptierte oder produktionsvalidierte Fähigkeit.

Der [four-agent AI Roadmap](../../ai/ai-roadmap.md) wendet diese Grenzen auf die vorgeschlagenen KI Assistant, Diagnostic, SRE und Security Agent Fähigkeiten Tracks an. Der SRE Track unterscheidet exakte HITL von zukünftigen, separat genehmigten HOTL; der Security Agent kann nicht als Policy Authority fungieren.

## Verwandte Arbeiten

- [ADR-Platform-000 — Sicherheit zuerst (Akzeptierte Grundsätze)](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-000-security-first.md)
- [ADR-Platform-034 — Genehmigte Übergänge des gewünschten Zustands](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-034-ok-up.md)
- [ADR-Platform-035 — Agentische Lebenszyklusgrenze](https://github.com/openkubes/openkubes/blob/main/architecture/decisions/ADR-Platform-035-hybrid-intent-and-control-plane-execution.md)
- **Risk-Based Autonomy & Durable Asynchronous Approval** – laufende Architekturforschung zu Zulassungsverträgen, Widerruf und Verwertung.
- **kagent HITL/HOTL Security Lab** – isolierte experimentelle Validierung von Grenzagentenoperationen und negativen Sicherheitstests.

**Evidenzgrenze:** Ein isoliertes Labor PASS beweist keine Produktionssicherheitsgarantie für OpenKubes. Ungelöste Autorisierungsrennen, Widerrufsbestellungen, Budgetkonsistenz und wiederherstellensichere Autorität bleiben Forschungsthemen.
