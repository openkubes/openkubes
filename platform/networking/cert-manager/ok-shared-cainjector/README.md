# ok-shared: limit cert-manager-cainjector to its own namespace

By default, the ServiceAccount `cert-manager/cert-manager-cainjector` can get, list and watch every Secret in the cluster. It needs only the Secret behind cert-manager's own webhooks. This directory limits it to the Secrets in `cert-manager`, so it cannot read a Secret in any other namespace, for example a CA signing key in `vault`. It can still read every Secret in `cert-manager`, including a CA key stored there.

Two changes belong together, and one without the other breaks injection or keeps the access:

- `values.yaml` starts the cainjector with `--namespace=cert-manager`.
- `post-render` replaces the cluster-wide Secret rule with a Role and a RoleBinding in `cert-manager`. The chart has no value for this. It refuses, without output, a manifest it does not expect.

**Consequence:** a webhook, APIService or CRD whose `inject-ca-from` or `inject-ca-from-secret` annotation names another namespace no longer gets its CA. An existing bundle stays, but is not renewed. Only cert-manager's own two webhooks use injection on ok-shared today.

**Every later `helm upgrade` of this release must use both files.** Without the post-renderer, the cluster-wide access comes back.

## Requirements

Helm 3.17 or a later 3.x release (Helm 4 handles post-renderers differently), Python 3 with PyYAML, `jq`, and the chart archive:

```bash
curl -fsSLO https://charts.jetstack.io/charts/cert-manager-v1.17.2.tgz
echo '9f8eaada785a870112c7b1874952b7e8776fd066608361c83ecee859314393ad  cert-manager-v1.17.2.tgz' | sha256sum -c -
```

The digest matches the chart's provenance file and the copy in the `quay.io/jetstack/charts/cert-manager` registry.

## Before the upgrade

Run everything in one Bash shell from this directory, with the ok-shared context selected. Stop if the release is not revision 1 of `cert-manager-v1.17.2`, if a user value other than `crds.enabled` is set, or if the second command names a source outside `cert-manager`.

```bash
helm -n cert-manager history cert-manager && helm -n cert-manager get values cert-manager
kubectl get validatingwebhookconfigurations,mutatingwebhookconfigurations,apiservices,customresourcedefinitions -o json |
  jq -r '.items[] | .kind as $kind | .metadata | .name as $name | (.annotations // {}) | to_entries[] |
    select(.key | startswith("cert-manager.io/inject-ca-from")) | "\($kind)/\($name) \(.value)"'
bundles() {   # hashes of the CA bundles in cert-manager's two webhooks
  for kind in validating mutating; do
    kubectl get "${kind}webhookconfiguration" cert-manager-webhook -o json | jq -er '.webhooks[].clientConfig.caBundle' | sha256sum
  done
}
BEFORE=$(bundles) && echo "$BEFORE"
kubectl -n cert-manager get pods -o custom-columns=NAME:.metadata.name,UID:.metadata.uid
```

Compare the live objects with the stored manifest (`helm -n cert-manager get manifest cert-manager | kubectl diff -f -` shows nothing), then preview the change:

```bash
UPGRADE=(helm -n cert-manager upgrade cert-manager cert-manager-v1.17.2.tgz --reset-values -f values.yaml --post-renderer ./post-render)
diff <(helm -n cert-manager get manifest cert-manager) <("${UPGRADE[@]}" --dry-run=server --hide-secret -o json | jq -r .manifest)
```

Exactly four differences are allowed: the Secret rule removed from `ClusterRole/cert-manager-cainjector`, the argument `--namespace=cert-manager` added to its Deployment, and one new Role and one new RoleBinding, both named `cert-manager-cainjector-source-secrets`.

## Upgrade

```bash
"${UPGRADE[@]}" --wait --timeout 5m
```

## Check

```bash
can() {
  kubectl auth can-i "$1" secrets -n "$2" --as=system:serviceaccount:cert-manager:cert-manager-cainjector \
    --as-group=system:serviceaccounts --as-group=system:serviceaccounts:cert-manager --as-group=system:authenticated
}
for namespace in $(kubectl get namespaces -o jsonpath='{.items[*].metadata.name}'); do
  for verb in get list watch; do echo "$namespace $verb $(can "$verb" "$namespace")"; done
done
kubectl -n cert-manager rollout status deployment/cert-manager-cainjector --timeout=3m
kubectl -n kube-system get lease cert-manager-cainjector-leader-election -o jsonpath='{.spec.holderIdentity}{"\n"}'
kubectl -n cert-manager logs deployment/cert-manager-cainjector | grep -i forbidden
test "$(bundles)" = "$BEFORE" && echo 'bundles unchanged'
kubectl -n cert-manager get pods -o custom-columns=NAME:.metadata.name,UID:.metadata.uid
kubectl create --dry-run=server -f - <<'E'
apiVersion: cert-manager.io/v1
kind: Certificate
metadata: {name: invalid, namespace: default}
spec: {secretName: invalid, dnsNames: [invalid.example.test], issuerRef: {name: none}, duration: 1h, renewBefore: 2h}
E
```

Expected: `yes` only in `cert-manager`, and a `no` everywhere else (an error or an empty word is not a `no`); the lease names the new Pod; no `forbidden` line; unchanged bundles; a new UID only for the cainjector; and the last command is denied by `webhook.cert-manager.io`.

Roll back if the cainjector is not ready in three minutes or any of these results differs. Do not widen the Role by hand.

## Rollback

Use the revision from the history above. This restores the cluster-wide access and removes the Role and the RoleBinding.

```bash
helm -n cert-manager rollback cert-manager 1 --wait --timeout 5m
kubectl -n cert-manager get role,rolebinding cert-manager-cainjector-source-secrets --ignore-not-found
```

The second command must print nothing. Then compare the bundles again. Helm does not undo a CA rotation.

## Test

From the repository root:

```bash
python3 -m unittest discover -s platform/networking/cert-manager/ok-shared-cainjector
```
