#!/bin/sh
# Mutation test for the policy registry and ok-jcs-v1 (productization Step 4).
# Each mutant breaks exactly one guard. It must still compile (go vet passes),
# and `go test ./internal/...` must then fail. Runs inside the pinned builder
# with --network none (make mutation); never on the host.
set -eu
pass=0
failed=0

mutant() { # name file old new
  name=$1 file=$2 old=$3 new=$4
  rm -rf /tmp/m && mkdir /tmp/m
  tar -C /src --exclude=./.runtime -cf - . | tar -C /tmp/m -xf -
  count=$(OLD="$old" awk 'BEGIN{o=ENVIRON["OLD"]} {s=$0; while ((i=index(s,o))>0) {n++; s=substr(s,i+length(o))}} END{print n+0}' "/tmp/m/$file")
  if [ "$count" != 1 ]; then
    echo "BROKEN MUTATION $name: pattern occurs $count times in $file"; failed=$((failed+1)); return
  fi
  OLD="$old" NEW="$new" awk 'BEGIN{o=ENVIRON["OLD"]; r=ENVIRON["NEW"]} {i=index($0,o); if (i>0) {$0=substr($0,1,i-1) r substr($0,i+length(o))} print}' "/tmp/m/$file" > /tmp/m/.mut && mv /tmp/m/.mut "/tmp/m/$file"
  if diff -q "/src/$file" "/tmp/m/$file" >/dev/null; then
    echo "BROKEN MUTATION $name: no change"; failed=$((failed+1)); return
  fi
  if ! (cd /tmp/m && go vet ./internal/... >/tmp/vet.log 2>&1); then
    echo "BROKEN MUTATION $name: mutant does not compile"; sed -n 1,5p /tmp/vet.log; failed=$((failed+1)); return
  fi
  if (cd /tmp/m && go test -count=1 ./internal/... >/tmp/test.log 2>&1); then
    echo "SURVIVED $name"; failed=$((failed+1))
  else
    echo "killed   $name"; pass=$((pass+1))
  fi
}

P=internal/policy
J=internal/jcs/jcs.go
mutant "P1 single production approver" $P/load.go 'if q.n < 2 {' 'if q.n < 1 {'
mutant "P2 rule namespace unchecked" $P/load.go 'if !slices.Contains(s.Namespaces, r.Target.Namespace) {' 'if false {'
mutant "P3 control-plane namespace governable" $P/load.go 'slices.Contains(reservedNamespaces, ns) || slices.Contains(rt.ControlPlaneNamespaces, ns)' 'slices.Contains(reservedNamespaces, ns)'
mutant "P4 duplicate rule names" $P/load.go 'if names[r.Name] {' 'if false {'
mutant "P5 tier floor in loader" $P/load.go 'if r.Tier.rank() < a.floor.rank() {' 'if false {'
mutant "P6 single-replica HOTL" $P/load.go 'if q.MinReplicas < 2 {' 'if q.MinReplicas < 1 {'
mutant "P7 standing on other rules" $P/load.go 'if !hotlRestore && r.Standing != nil {' 'if false {'
mutant "P8 image rule without allow-list" $P/load.go 'if s.Images == nil {' 'if false {'
mutant "P9 PR target outside owner" $P/load.go '} else if !targetWithin(r.Target, o.Target) {' '} else if false {'
mutant "P10 inverted replica bounds" $P/load.go 'if r.Scale.Replicas.Min > r.Scale.Replicas.Max {' 'if false {'
mutant "schema validation skipped" $P/load.go 'if err := schema.Validate(inst); err != nil {' 'if err := schema.Validate(inst); err != nil && false {'
mutant "typed decode accepts unknown fields" $P/load.go 'dec.DisallowUnknownFields()' '// mutated'
mutant "refuseWhenAutoscaled default off" $P/load.go 'v := plain{RefuseWhenAutoscaled: true}' 'v := plain{}'
mutant "invalid target names accepted" $P/evaluate.go 'if !dnsLabel.MatchString(obj.Namespace) || !dnsSubdomain.MatchString(obj.Name) {' 'if false {'
mutant "namespace step skipped" $P/evaluate.go 'if !slices.Contains(p.Spec.Namespaces, obj.Namespace) {' 'if false {'
mutant "ambiguous rules: first wins" $P/evaluate.go 'return deny(ReasonPolicyAmbiguous)' 'continue'
mutant "tier floor in evaluation" $P/evaluate.go 'if match.Tier == Denied || match.Tier.rank() < spec.floor.rank() {' 'if match.Tier == Denied || match.Tier.rank() < spec.floor.rank()-9 {'
mutant "GitOps objects mutable" $P/evaluate.go 'if managed && action != ProposeGitPR {' 'if managed && false {'
mutant "PR without declared owner" $P/evaluate.go 'if action == ProposeGitPR && !slices.Contains(owners, match.GitPR.Owner) {' 'if false {'
mutant "Helm heuristic dropped" $P/evaluate.go 'return labels["app.kubernetes.io/managed-by"] == "Helm"' 'return false'
mutant "Flux HelmRelease heuristic dropped" $P/evaluate.go '"kustomize.toolkit.fluxcd.io/name", "helm.toolkit.fluxcd.io/name"}' '"kustomize.toolkit.fluxcd.io/name"}'
mutant "GitOps eviction allowed" $P/evaluate.go 'if managed && action != ProposeGitPR {' 'if managed && action != ProposeGitPR && action != EvictUnhealthyPod {'
mutant "mandate on a HITL rule" $P/evaluate.go 'if d.Tier != HOTLEligible {' 'if false {'
mutant "mandate use cap" $P/evaluate.go 'req.MaxUses > maxUses' 'req.MaxUses > maxUses+90'
mutant "replica max unchecked" $P/evaluate.go 'if n < r.Scale.Replicas.Min || n > r.Scale.Replicas.Max {' 'if n < r.Scale.Replicas.Min {'
mutant "registry prefix without boundary" $P/image.go 'switch norm[len(prefix)] {' "switch byte('/') {"
mutant "registry prefix admits other port" $P/image.go 'return strings.Contains(prefix, "/")' 'return true'
mutant "digest requirement ignored" $P/image.go 'if p.Spec.Images.RequireDigest {' 'if false {'
mutant "repository syntax unchecked" $P/image.go 'if !imagePathPart.MatchString(p) {' 'if false {'
mutant "JCS keys not UTF-16 sorted" $J 'utf16.Encode([]rune(a)), utf16.Encode([]rune(b))' 'utf16.Encode([]rune(a))[:0], utf16.Encode([]rune(b))[:0]'
mutant "JCS duplicate keys" $J 'if _, dup := o.values[key]; dup {' 'if _, dup := o.values[key]; dup && false {'
mutant "JCS integer range" $J 'if err != nil || n > maxSafeInteger || n < -maxSafeInteger {' 'if err != nil {'
mutant "JCS control characters raw" $J 'if r < 0x20 {' 'if r < 0 {'
mutant "JCS invalid UTF-8" $J 'if !utf8.Valid(data) {' 'if !utf8.Valid(data) && false {'

echo "mutation: $pass killed, $failed failed"
[ "$failed" = 0 ]
