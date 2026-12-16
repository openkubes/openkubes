# OpenKubes Verträge erklärt — Die Pizza Analogie

*Eine einfache Erklärung für jeden, der neu im Plattform Engineering ist.*

---

## Die große Idee in einem Satz

> **OpenKubes sagt, WAS Sie bekommen – nicht WIE es gebaut ist.**

---

## Plattformverträge visualisiert

![Kapazitätsverträge — Die Pizza Analogy](./pizza-capability-contracts.svg)

---

## Beginnen Sie mit Pizza

Stellen Sie sich vor, Sie bestellen eine Pizza:

```yaml
apiVersion: pizza.restaurant/v1
kind: PizzaClaim
metadata:
  name: my-pizza
spec:
  size: large
  topping: margherita
  delivery: true
```

Du brauchst nicht zu wissen:
- Welchen Ofen das Restaurant verwendet (Holzofen oder elektrisch)
- Wo das Mehl herkommt
- Wer fährt die Lieferung

Sie beschreiben einfach **, was Sie wollen**. Das Restaurant kümmert sich um den Rest.

Dass YAML ein **Vertrag** ist – Ihre Bestellung bleibt gleich,
unabhängig davon, wie das Restaurant hinter den Kulissen organisiert ist.

---

## Jetzt OpenKubes — dieselbe Idee

```yaml
apiVersion: platform.openkubes.ai/v1alpha1
kind: OpenWebUIClaim
metadata:
  name: my-team
  namespace: openkubes-system
spec:
  clusterRef: ok-ai        # which cluster should get it
  ollamaEndpoint: http://...   # where the AI model runs
  namespace: open-webui
```

Du brauchst nicht zu wissen:
- Welches Helm-Diagramm Open WebUI bereitstellt
- Wie Crossplane alles miteinander verdrahtet
- Ob der Cluster Talos oder Ubuntu darunter läuft

Sie beschreiben einfach **, was Sie wollen**. Die Plattform kümmert sich um den Rest.

---

## Der alte Weg gegen den OpenKubes Weg

**Vorher** — man musste alles wissen und es selbst tun:

```bash
helm repo add open-webui https://helm.openwebui.com/
helm install open-webui open-webui/open-webui \
  --namespace open-webui \
  --set ollama.enabled=false \
  --set externalOllama.baseUrl=http://... \
  --create-namespace
kubectl label namespace open-webui \
  pod-security.kubernetes.io/enforce=privileged
kubectl patch storageclass local-path \
  -p '{"metadata": {"annotations": {...}}}'
# ... and 10 more steps
```

**Heute mit OpenKubes** – Sie beschreiben, was Sie wollen:

```bash
kubectl apply -f openwebuiclaim.yaml
# done. Open WebUI is running in ~90 seconds.
```

---

## Was ist ein "Vertrag" genau?

Ein Vertrag ist ein **stabiles Versprechen** zwischen Ihnen (der Verbraucher)
und die Plattform (der Anbieter).

```
You say:    "I want an AI chat interface for my team"
            → kind: OpenWebUIClaim

Platform:   "Got it — here it is"
            → Crossplane + Helm + Kubernetes magic
```

Der Vertrag beantwortet drei Fragen:
1. **Was** braucht der Verbraucher? (`spec.clusterRef`, `spec.ollamaEndpoint`)
2. **Was** verspricht die Plattform zu liefern? (Open WebUI, läuft, mit Ollama verbunden)
3. **Was** muss NICHT angegeben werden? (Helm Version, StorageClass, Pod Sicherheitsetiketten)

---

## "Aber was ist, wenn Open WebUI morgen ersetzt wird?"

Tolle Frage. Hier ist die ehrliche Antwort:

Wenn Open WebUI durch etwas Besseres ersetzt wird, ändert sich auch der **Claim-Name**:

```yaml
# Today
kind: OpenWebUIClaim

# Tomorrow (if replaced)
kind: AIChatInterfaceClaim
```

Aber die **Kapazität** bleibt gleich:

> *"Jedes Team bekommt einen eigenen privaten KI-Arbeitsraum."*

Die Fähigkeit ist stabil. Das Werkzeug, das es liefert, ist tauschbar.

Dies ist, was **"OpenKubes besitzt die Verträge, nicht die Komponenten"** wirklich bedeutet:

| Was OpenKubes besitzt | Was OpenKubes NICHT besitzt |
|---|---|
| Die Fähigkeit: "KI-Chat für jedes Team" | Open WebUI (das spezifische Tool) |
| Die Vertragsfelder: ClusterRef, ollamaEndpoint | Die Helm-Diagrammversion |
| Das Versprechen: Einsatz in ~90 Sekunden | Crossplane Interne |

---

## Die Vertragshierarchie

```
Capability (stable — years)
    "Every team gets an AI workspace"
        ↓
Contract (stable — months)
    kind: OpenWebUIClaim
    spec: clusterRef + ollamaEndpoint
        ↓
Composition (changes with implementations)
    Helm Release via provider-helm
        ↓
Implementation (swappable anytime)
    Open WebUI v0.10.2, Helm chart v15.2.0
```

Je weiter oben du bist, desto stabiler sind die Dinge.
Sie schreiben auf der **Contract**-Ebene — niemals auf der **Implementation**-Ebene.

---

## Die drei OpenKubes-Verträge heute

| Vertrag | Art | Was es verspricht |
|---|---|---|
| Cluster-Lebenszyklus | `KubeVirtClusterClaim` | Ein Kubernetes-Cluster läuft |
| AI-Chat-Schnittstelle | `OpenWebUIClaim` | Open WebUI mit Ollama verbunden |
| Betriebssystemprofil | `profile: kubevirt` in ok-linux | Ein verifiziertes Talos-Bild mit der richtigen Schaltplan-ID |

Jeder Vertrag ist im Besitz der Plattform. Implementierungen sind tauschbar.

---

## Eine weitere Analogie — Steckdosen

Eine Steckdose ist ein Vertrag:

- Sie stecken ** jedes Gerät** ein (Lampe, Telefonladegerät, Toaster)
- Es ist dir egal, wie das Kraftwerk Strom erzeugt
- Der Outlet-Standard bleibt jahrzehntelang stabil

OpenKubes-Plattformverträge funktionieren wie folgt:

- Teams stecken in **jede** Arbeitsbelastung über einen Claim
- Teams kümmern sich nicht, welches Helm-Diagramm oder Crossplane-Version verwendet wird
- Der Claim API bleibt stabil, auch wenn sich die Implementierungen ändern

---

> *"Probleme ändern sich sehr wenig. Nur unsere Sprache für sie wird besser."*
>
> — GPT, während der OpenKubes-Architekturprüfung, Juli 2026

---

## Siehe auch

- [ADR-Platform-001: OpenKubes besitzt die Verträge, nicht die Komponenten](../architecture/decisions/ADR-Platform-001-contracts-not-components.md)
- [Plattform/ai/open-webui/crossplane/](../platform/ai/open-webui/crossplane/)
- [openkubes/ok-Cluster](https://github.com/openkubes/ok-cluster)
