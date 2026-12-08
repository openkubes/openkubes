# Manually approve a scale change in the local UI

## Connect from your own browser

From the lab directory, with Docker Desktop, Ollama and the lab running, start
the operator console with `make local-resume`. Keep that terminal open. The console
prints the browser address and keeps a private connection link at
`.runtime/operator-ui/connect.url`.

For the default macOS browser, run `make local-open`. To connect a new browser
such as the Codex in-app browser, run this from a second terminal in the lab directory:

```sh
pbcopy < .runtime/operator-ui/connect.url
```

Paste the full link into the address bar. If the embedded kagent UI shows its
setup wizard, use **Skip wizard**. Keep the link private. The browser remembers
the connection for 30 days, including across console restarts. On later visits,
open `http://127.0.0.1:8086` or use **Reconnect this browser** if needed.

## Check the baseline in your terminal

Use the dedicated kubeconfig and context for each read. From the lab directory:

```sh
labctl() {
  kubectl --kubeconfig .runtime/kubeconfig --context kind-ok-hitl-hotl-lab \
    -n kagent-lab "$@"
}
labctl get deployment healthy
labctl get pods -l app=healthy
```

The example starts at `READY 1/1`. Choose `healthy` in the UI and enter 2. You can choose a different Deployment and a desired count from 1 through 10.

## Approve the exact proposal in the UI

1. In **HITL approvals**, select the Deployment, enter the new count and click **Prepare scale proposal**. Wait for the proposal.
2. Verify `kagent-lab/healthy`, the before/after counts and the expected effect.
   Open **Change details** for the preconditions. **Raw audit data** shows the exact patch.
3. Click **Approve change**. The console records and delivers the decision to
   the matching native task. Use **Verify independent before / after** once
   Kubernetes has accepted the change.
4. To demonstrate rejection, enter the original count and prepare a fresh proposal and click **Reject
   change**. The independent proof and `kubectl` should show the same replica
   count as immediately before the rejected change.

## Verify the result in your terminal

```sh
labctl rollout status deployment/healthy --timeout=120s
labctl get deployment healthy
labctl get pods -l app=healthy
```

For the 1-to-2 demo, expect `READY 2/2` and two `healthy` Pods each at
`1/1 Running`. Compare against the target shown in the proposal when repeating
the demo. If the rollout times out, read the deployment and Pod state before
starting a new proposal.
