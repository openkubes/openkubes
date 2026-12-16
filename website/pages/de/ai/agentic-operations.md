# Beauftragte Operationen

**AI SRE schlägt vor. Menschen regieren. Richtlinien beschränken. OpenKubes führt aus. Beweise überprüfen.**

OpenKubes unterscheidet KI-generierte Empfehlungen von autorisierter Infrastrukturausführung. Der vorgeschlagene AI SRE Agent kann eine Absicht interpretieren und einen ** nicht vertrauenswürdigen Kandidatenvorschlag** einreichen. Ein vertrauenswürdiger Kanonicalizer leitet einen genauen überprüfbaren Übergang ab; der Agent kann nicht die Behörde werden, die seine eigene Änderung genehmigt oder durchführt.

## Bezugsstrom

1. **Intent** — Auslegung der Anfrage des Betreibers.
2. ** Candidate & canonicalization** — der Agent reicht untrusted Kandidateneingabe; vertrauenswürdige Komponenten leiten den genauen kanonischen Übergang und ein geschütztes Überprüfung Artefakt ab.
3. **HITL review & policy** — ein geschützter Mensch billigt den genauen kanonischen Übergang. Unabhängige Politik bewertet Umfang und produziert eine begrenzte Einzelnutzungszuschuss.
4. **Execution & Sollzustandsabgleich** — der gebundene Executor überprüft die Gewährung, erzwungen eingegebene Felder und bedingte Annahme; Kubernetes Controller versöhnen akzeptierten gewünschten Zustand.
5. **Evidenz** — Unterscheidung zwischen Entscheidung, Akzeptanz, Konvergenz und beobachteter Gesundheit unabhängig von den Behauptungen des Agenten.

**HITL und HOTL sind Aufsichtsmodelle, keine Autonomieleiter.** Zukünftige AI SRE HOTL würde widerrufliche stehende Berechtigungsmandate verwenden und dennoch eine unabhängige beschränkte Ausführung erfordern; sie benötigt einen **neu akzeptierten normativen ADR**, nachgewiesene Widerrufs- und Budgetbestellung, Stop/Fencing- und Recovery-Tests. Ein ständiges Mandat ist niemals der permanente Agent RBAC. Der aktuelle Agenten-originierte Ausführungspfad ist nur ein Vorschlag, kein schlüsselfertiger Produktionsservice.

## Mehr erfahren

- [Agentic Operations Reference Architecture](../agentic-operations-reference-architecture.md) — Public Design Narrative.
- [Agentic AI PoC-Richtlinie](https://github.com/openkubes/openkubes/blob/main/docs/agentic-ai-poc-guideline.md).
- [Agentische KI-Evidenzprotokoll](https://github.com/openkubes/openkubes/blob/main/docs/agentic-ai-poc-evidence-protocol.md).
- [OpenClaw Komponente](openclaw.md).
- [Vier-Agent AI Roadmap](ai-roadmap.md) — Fähigkeitsspuren, Reife und HITL/HOTL.\n- [Forschungspapier 001 — Policy-Bounded Autonomy](../research/security/hitl-hotl-policy-bounded-autonomy.md).\n- [OK AI Übersicht](index.md).
