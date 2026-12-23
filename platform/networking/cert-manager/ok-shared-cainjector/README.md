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

## Define the checks

Run everything in one Bash shell from this directory, with the ok-shared context selected. No check reads or prints Secret data. Each one returns an error if a lookup fails.

```bash
set -o pipefail
SA=system:serviceaccount:cert-manager:cert-manager-cainjector
grants() {   # every binding that gives the cainjector core Secrets, also through its user name, its groups or resourceNames
  kubectl get clusterroles,roles,clusterrolebindings,rolebindings -A -o json | jq -c --arg user "$SA" '
    def mine($namespace): (.kind == "ServiceAccount" and "system:serviceaccount:\(.namespace // $namespace):\(.name)" == $user) or (.kind == "User" and .name == $user) or
      (.kind == "Group" and (.name == "system:authenticated" or .name == "system:serviceaccounts" or .name == "system:serviceaccounts:cert-manager"));
    def secrets: any(.apiGroups[]?; . == "" or . == "*") and any(.resources[]?; . == "secrets" or . == "*");
    def key($kind; $namespace; $name): "\($kind) \(if $kind == "Role" then $namespace else "" end) \($name)";
    (reduce (.items[] | select(.kind == "Role" or .kind == "ClusterRole")) as $r ({}; .[key($r.kind; $r.metadata.namespace; $r.metadata.name)] = $r.rules)) as $roles |
    .items[] | select(.kind | endswith("Binding")) | . as $b | select(any(.subjects[]?; mine($b.metadata.namespace))) |
    $roles[key(.roleRef.kind; .metadata.namespace; .roleRef.name)][]? | select(secrets) |
    ["\($b.kind)/\($b.metadata.name)", $b.metadata.namespace // "all namespaces", (.verbs | join(",")), .resourceNames // "all names"]'
}
can() {   # verb, object, namespace: prints yes or no; anything else is an error
  local word code=0
  word=$(kubectl auth can-i "$1" "$2" -n "$3" --as="$SA" --as-group=system:serviceaccounts \
    --as-group=system:serviceaccounts:cert-manager --as-group=system:authenticated) || code=$?
  case "$word:$code" in yes:0 | no:1) echo "$3 $1 $2: $word" ;; *) echo "$3 $1 $2: CHECK FAILED" >&2; return 1 ;; esac
}
access() {
  local namespaces namespace verb
  grants || return 1
  namespaces=$(kubectl get namespaces -o json | jq -er '.items[].metadata.name') || return 1
  for namespace in $namespaces; do
    for verb in get list watch; do can "$verb" secrets "$namespace" || return 1; done
  done
  can get secret/ok-shared-internal-ca vault
}
bundles() {   # hashes of the CA bundles in cert-manager's two webhooks; a missing or empty bundle is an error
  local kind bundle
  for kind in validating mutating; do
    bundle=$(kubectl get "${kind}webhookconfiguration" cert-manager-webhook -o json |
      jq -er '[.webhooks[].clientConfig.caBundle // ""] | if length > 0 and all(. != "") then join(" ") else error("empty CA bundle") end') || return 1
    echo "$kind $(sha256sum <<< "$bundle")"
  done
}
admission() {   # the webhook itself must deny an invalid Certificate; nothing is stored
  local answer
  answer=$(kubectl create --dry-run=server -f - 2>&1 <<'E'
apiVersion: cert-manager.io/v1
kind: Certificate
metadata: {name: invalid, namespace: default}
spec: {secretName: invalid, dnsNames: [invalid.example.test], issuerRef: {name: none}, duration: 1h, renewBefore: 2h}
E
  ) && { echo 'CHECK FAILED: accepted' >&2; return 1; }
  grep -F 'admission webhook "webhook.cert-manager.io" denied the request' <<< "$answer" || { echo "CHECK FAILED: $answer" >&2; return 1; }
}
injector() {   # the only cainjector Pod leads and works, and its log has no "forbidden"; it lists Secrets only once it leads
  local pod holder log end
  kubectl -n cert-manager rollout status deployment/cert-manager-cainjector --timeout=3m || return 1
  end=$((SECONDS + 180))
  until pod=$(kubectl -n cert-manager get pods -l app.kubernetes.io/component=cainjector -o json |
        jq -er '[.items[].metadata | select(.deletionTimestamp == null) | .name] | if length == 1 then .[0] else empty end') &&
      holder=$(kubectl -n kube-system get lease cert-manager-cainjector-leader-election -o json | jq -er .spec.holderIdentity) &&
      [[ $holder == "${pod}_"* ]] && log=$(kubectl -n cert-manager logs "$pod") && grep -q 'Starting workers' <<< "$log"; do
    [ "$SECONDS" -lt "$end" ] || { echo "CHECK FAILED: no single, leading and working cainjector Pod (Pod: ${pod:-none}, lease: ${holder:-none})" >&2; return 1; }
    sleep 5
  done
  if grep -i forbidden <<< "$log"; then echo 'CHECK FAILED: forbidden' >&2; return 1; fi
  echo "leader: $holder"
  kubectl -n cert-manager get pods -o custom-columns=NAME:.metadata.name,UID:.metadata.uid
}
```

## Before the upgrade

Stop if a command fails, if the release is not revision 1 of `cert-manager-v1.17.2`, if a user value other than `crds.enabled` is set, or if the second command names a source outside `cert-manager`.

```bash
helm -n cert-manager history cert-manager && helm -n cert-manager get values cert-manager
kubectl get validatingwebhookconfigurations,mutatingwebhookconfigurations,apiservices,customresourcedefinitions -o json |
  jq -r '.items[] | .kind as $kind | .metadata | .name as $name | (.annotations // {}) | to_entries[] |
    select(.key | startswith("cert-manager.io/inject-ca-from")) | "\($kind)/\($name) \(.value)"'
BUNDLES=$(bundles) && ACCESS=$(access) && echo "$BUNDLES" && echo "$ACCESS" && injector && admission && echo 'ALL CHECKS RAN'
```

Compare the live objects with the stored manifest (`helm -n cert-manager get manifest cert-manager | kubectl diff -f -` shows nothing), then preview the change:

```bash
UPGRADE=(helm -n cert-manager upgrade cert-manager cert-manager-v1.17.2.tgz --reset-values -f values.yaml --post-renderer ./post-render)
diff <(helm -n cert-manager get manifest cert-manager) <("${UPGRADE[@]}" --dry-run=server --hide-secret -o json | jq -r .manifest)
```

Exactly four differences are allowed: the Secret rule removed from `ClusterRole/cert-manager-cainjector`, the argument `--namespace=cert-manager` added to its Deployment, and one new Role and one new RoleBinding, both named `cert-manager-cainjector-source-secrets`.

## Upgrade and check

```bash
"${UPGRADE[@]}" --wait --timeout 5m
```

```bash
access && injector && admission && [ -n "$BUNDLES" ] && [ "$(bundles)" = "$BUNDLES" ] && echo 'ALL CHECKS RAN, bundles unchanged'
```

Expected, besides the last line:

- one grant only: `RoleBinding/cert-manager-cainjector-source-secrets` in `cert-manager`;
- `yes` for `cert-manager` and `no` everywhere else, also for the named Secret in `vault`. A generic `no` cannot rule out a grant for single names; the list of grants does;
- only the cainjector Pod has a new UID. `injector` waits up to three minutes until it leads.

Roll back if a check fails or any result differs. Do not widen the Role by hand.

## Rollback

Use the revision from the history above. This restores the cluster-wide access and removes the Role and the RoleBinding. Helm does not undo a CA rotation.

```bash
helm -n cert-manager rollback cert-manager 1 --wait --timeout 5m
```

```bash
LEFT=$(kubectl -n cert-manager get role,rolebinding cert-manager-cainjector-source-secrets --ignore-not-found -o name) && [ -z "$LEFT" ] &&
  [ -n "$ACCESS" ] && [ "$(access)" = "$ACCESS" ] && injector && admission && [ -n "$BUNDLES" ] && [ "$(bundles)" = "$BUNDLES" ] &&
  echo 'ALL CHECKS RAN, access and bundles as before'
```

## Test

From the repository root:

```bash
python3 -m unittest discover -s platform/networking/cert-manager/ok-shared-cainjector
```
