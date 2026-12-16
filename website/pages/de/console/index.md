# OK Konsole

Die OpenKubes Platform Console ist die kontraktorientierte, evidenzgestützte UI für
Sichtplattform Zustand und Proben bewachten Operationen. Das Projektarchiv ist
erhältlich bei [openkubes/ok-console](https://github.com/openkubes/ok-console).

## Lokale Kind-Installation

Dies ist eine Entwicklungs- und Evaluierungsinstallation. Es erstellt ein Einweg
[Kind](https://kind.sigs.k8s.io/) Cluster auf Ihrer Workstation; es ist kein
Produktionsbereitstellung und verbindet sich nicht mit `ok-shared`.

### Voraussetzungen

- Docker
- Art
- Kubektl
- Knoten 20 oder neuer
- pnpm 9 oder neuer

Prüfen Sie, ob die Werkzeuge verfügbar sind:

```bash
docker --version
kind version
kubectl version --client
node --version
pnpm --version
```

### Führen Sie den vollständigen lokalen Beweis aus

```bash
git clone https://github.com/openkubes/ok-console.git
cd ok-console
pnpm install
pnpm verify:kind
```

Der Prüfer baut die aktuelle Revision auf, erzeugt das gebundene
`ok-console-ok169` Cluster, lädt das Bild, wendet die lokale nur Overlay,
überprüft die sicheren Laufzeit- und Gesundheitsendpunkte und entfernt den Cluster, wenn
der Beweis endet. Es weigert sich, einen vorhandenen Cluster mit dem gleichen zu ändern
Name.

Das lokale Overlay verwendet bewusst deterministische Fixierungsdaten und Prototypen
Authentifizierung. Es enthält keine Produktionsinformationen, OIDC, PostgreSQL,
oder eine live beobachtete Zustandsverbindung.

### Halten Sie den Cluster für visuelle Inspektion

```bash
OK_CONSOLE_KEEP_CLUSTER=true pnpm verify:kind
kubectl --context kind-ok-console-ok169 \
  --namespace openkubes-console \
  port-forward service/ok-console 8787:8787
```

Öffnen Sie [http://127.0.0.1:8787](http://127.0.0.1:8787) in Ihrem Browser.

Entfernen Sie beim Fertigstellen den erhaltenen Cluster explizit:

```bash
kind delete cluster --name ok-console-ok169
```

### Was das beweist — und was es nicht tut

Der Nachweis bestätigt das lokale Bild, Kubernetes Rollout, nicht-root/read-only
Laufzeiteinstellungen, Liveness/Readiness, Current-Pod Port Forwarding und die
Console Routen. Es ist eine evidenzgestützte Entwicklung Gate, nicht eine Produktion
Bereitschaft Genehmigung. Produktion und geteilte-Cluster Einsatz erfordern die
überprüfte Overlays, Geheimnisse, Netzwerkrichtlinien, Identitätsanbieter und Freigabe
Nachweise, die im Projektarchiv beschrieben werden
[Kubernetes Bereitstellungs-Runbook](https://github.com/openkubes/ok-console/blob/main/deploy/kubernetes/README.md).

Weitere Einzelheiten zur Umsetzung und die sich entwickelnden Daten finden Sie in der
[OK-169 lokaler Nachweis](https://github.com/openkubes/ok-console/tree/main/docs/evidence/ok-169)
und [OK-200-Verifikationsnachweis](https://github.com/openkubes/ok-console/tree/main/docs/evidence/ok-200).

## Entdecken Sie die Vorschau der Konsole

Dies sind Prototypen-Screenshots, nicht Live-Betriebsstatus. Die oben beschriebene lokale Auswertung verwendet Fixture-Daten und einen Einweg-Cluster.

[![AI Agent Catalog](/assets/images/console/ok-console-agent-catalog.webp)](/assets/images/console/ok-console-agent-catalog.webp)

[![Cluster Inventory](/assets/images/console/ok-console-cluster-inventory.webp)](/assets/images/console/ok-console-cluster-inventory.webp)

[![Nur lesen AI-Diagnostik Vorschau](/assets/images/console/ok-console-ai-diagnostics-preview.webp)](/assets/images/console/ok-console-ai-diagnostics-preview.webp)

### Installer-Option

Der separat gewartete [Console Installer](https://get.openkubes.ai) bietet einen weiteren lokalen Evaluationspfad. Prüfen Sie das heruntergeladene Skript, bevor Sie es ausführen, und überprüfen Sie die aktuellen Voraussetzungen und den Umfang. Behandeln Sie den Installer nicht als Produktionsgenehmigung.
