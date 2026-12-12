#!/bin/sh
# Mutation test for the policy registry and ok-jcs-v1 (Step 4), the ledger
# store (Step 5), the authorization engine (Step 6), the client-go adapter
# (Step 7, unit tests only), reconciliation (Step 8) and the lab cut-over
# (Step 9a: labcompat, remote witness; Step 9b: HOTL detector tier). Each mutant breaks exactly one guard. It must still compile
# (go vet passes), and the tests of the package it names (default
# ./internal/...) must then fail. Runs inside the pinned builder
# with --network none (make mutation); never on the host.
set -eu
pass=0
failed=0
ln -s /kagent-hitl-hotl-lab /tmp/kagent-hitl-hotl-lab

mutant() { # name file old new [package]
  name=$1 file=$2 old=$3 new=$4 pkg=${5:-./internal/...}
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
  if ! (cd /tmp/m && go vet "$pkg" >/tmp/vet.log 2>&1); then
    echo "BROKEN MUTATION $name: mutant does not compile"; sed -n 1,5p /tmp/vet.log; failed=$((failed+1)); return
  fi
  if (cd /tmp/m && go test -count=1 "$pkg" >/tmp/test.log 2>&1); then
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

S=internal/store
st() { mutant "$1" "$S/$2" "$3" "$4" ./internal/store/; }
st "per-connection settings dropped" sqlite.go 'q.Add("_pragma", "foreign_keys(1)")' 'q.Add("_pragma", "foreign_keys(0)")'
st "deferred write transactions" sqlite.go 'q.Set("_txlock", "immediate")' 'q.Set("_txlock", "deferred")'
st "migration checksum ignored" sqlite.go 'if v != schemaVersion || c != checksum {' 'if false {'
st "expired lease renewed" sqlite.go 'WHERE profile = ? AND holder = ? AND expires_at > ?' 'WHERE profile = ? AND holder = ? AND expires_at <> ?'
st "claim without the lease" claim.go 'if errors.Is(err, sql.ErrNoRows) || (err == nil && (holder != req.Holder || leaseExp <= nowTS)) {' 'if errors.Is(err, sql.ErrNoRows) {'
st "claim under a changed policy" claim.go 'case p.policy != policy:' 'case false:'
st "claim of an expired proposal" claim.go 'case p.expires <= nowTS:' 'case false:'
st "authorization of another proposal" claim.go 'case a.ProposalID != req.ProposalID || a.ProposalDigest != p.digest || a.ReviewDigest != p.review:' 'case false:'
st "revoked authorization in preflight" claim.go 'case a.Status != "ISSUED":' 'case false:'
st "expired authorization" claim.go 'case a.ExpiresAt <= nowTS:' 'case false:'
st "mandate for another target" claim.go 'case m.Target != f.target || m.Action != p.action || m.RuleName != p.rule || m.ClusterUID != p.cluster:' 'case false:'
st "expired mandate" claim.go 'case m.ExpiresAt <= nowTS:' 'case false:'
st "mandate interval" claim.go 'now.Before(next) {' 'now.Before(next) && false {'
st "mandate uses not counted" claim.go 'SET uses = uses + 1,' 'SET uses = uses + 0,'
st "blocked target in preflight" claim.go 'AND target_name = ? AND cleared_at IS NULL' 'AND target_name = ? AND cleared_at IS NULL AND 0'
st "UNKNOWN clears the block" claim.go 'if r.Status == StatusNotSubmitted || r.Status == StatusRefused {' 'if r.Status != StatusAppliedUnverified {'
st "UNKNOWN keeps the mandate" claim.go 'if r.Status == StatusUnknown {' 'if false {'
st "crash keeps the mandate" claim.go 's.suspendMandate(ctx, tx, mandateID, id,' 's.suspendMandate(ctx, tx, sql.NullString{}, id,'
st "decision digest unchecked" authority.go 'if d.SubjectDigest != digest || (d.SubjectType == "proposal" && d.ReviewDigest != review) {' 'if (d.SubjectDigest != digest || (d.SubjectType == "proposal" && d.ReviewDigest != review)) && false {'
st "services decide" authority.go 'if d.Actor.AuthMethod != "oidc" && d.Actor.AuthMethod != "dev" {' 'if false {'
st "too few approvals" authority.go 'if approve < required {' 'if approve < 0 {'
st "proposal digest trusted" authority.go 'if d != p.Digest || rd != p.ReviewDigest {' 'if (d != p.Digest || rd != p.ReviewDigest) && false {'
st "mandate digest trusted" authority.go 'if d != m.Digest {' 'if d != m.Digest && false {'
st "attestation before the claim" verify.go 'case a.ObservedAt <= op.ClaimedAt:' 'case false:'
st "any attestation verifies" verify.go 'if opOf != operationID || purpose != "verification" || verdict != "SATISFIED" {' 'if false {'
st "verify from any status" verify.go "SET status = 'VERIFIED' WHERE id = ? AND status = 'APPLIED_UNVERIFIED'" "SET status = 'VERIFIED' WHERE id = ?"
st "reconcile a finished operation" verify.go 'if op.Status != StatusUnknown && op.Status != StatusUnverified {' 'if false {'
st "stale reconciliation evidence" verify.go 'if s.now().Sub(observed) > r.MaxAttestationAge {' 'if s.now().Sub(observed) > r.MaxAttestationAge && false {'
st "reconciliation approvals ignored" verify.go 'approvals(ctx, tx, "reconciliation", id, binding, approvalsRequired)' 'approvals(ctx, tx, "reconciliation", id, binding, 0)'
st "chain hash unchecked" events.go 'if h != e.hash {' 'if h != e.hash && false {'
st "chain link unchecked" events.go 'if e.prevHash != prev {' 'if false {'
st "truncated tail undetected" events.go 'if highWater != maxSeq || count != maxSeq {' 'if count != maxSeq {'
st "window not anchored" events.go 'if from > 1 {' 'if false {'
st "export signature unchecked" events.go 'if !ed25519.Verify(pub, signed[:], sig) {' 'if !ed25519.Verify(pub, signed[:], sig) && false {'
st "export chain unchecked" events.go 'if h != stored {' 'if h != stored && false {'
st "archive ignores open blocks" archive.go 'AND NOT EXISTS (SELECT 1 FROM blocks b WHERE b.operation_id = o.id AND b.cleared_at IS NULL)))' 'AND 1))'
st "archive flag left set" archive.go 'UPDATE maintenance SET archive_in_progress = 0' 'UPDATE maintenance SET archive_in_progress = 1'

E=internal/engine
en() { mutant "$1" "$E/$2" "$3" "$4" ./internal/engine/; }
en "5xx classified REFUSED" types.go 'if errors.As(err, &api) && api.Code >= 400 && api.Code < 500 {' 'if errors.As(err, &api) && api.Code >= 400 {'
en "3xx classified REFUSED" types.go 'api.Code >= 400 && api.Code < 500' 'api.Code >= 300 && api.Code < 500'
en "any error NOT_SUBMITTED" types.go 'if errors.As(err, &notSent) {' 'if errors.As(err, &notSent) || err != nil {'
en "preflight skipped" engine.go 'if err := st.Preflight(ctx, req); err != nil {' 'if err := st.Preflight(ctx, req); err != nil && false {'
en "revalidation skipped" engine.go 'if err := e.revalidate(ctx, p, m); err != nil {' 'if err := e.revalidate(ctx, p, m); err != nil && false {'
en "revalidation ignores before" engine.go 'fresh.Before != p.Before ||' 'false ||'
en "latest deadline wins" engine.go 'if i == 0 || t.Before(deadline) {' 'if i == 0 || t.After(deadline) {'
en "outcome lost on cancel" engine.go 'ctx = context.WithoutCancel(ctx)' '_ = context.WithoutCancel(ctx)'
en "detector origin via Propose" engine.go 'if req.Origin != "human" && req.Origin != "agent" {' 'if false {'
en "detector interval ignored" engine.go 'due := !seen || !now.Before(last.Add(time.Duration(m.MinIntervalSeconds)*time.Second))' 'due := !seen || !now.Before(last)'
en "verify deadline ignored" engine.go 'if !e.now().Before(resultAt.Add(' 'if false && !e.now().Before(resultAt.Add('
en "NOT_SATISFIED marked verified" engine.go 'if att.Verdict != "SATISFIED" {' 'if false {'
en "witness signature unchecked" witness.go 'if !ed25519.Verify(key.Key, s.Payload, s.Signature) {' 'if false {'
en "witness identity unchecked" witness.go 'o.Schema != ObservationSchema || o.Witness != key.Identity' 'o.Schema != ObservationSchema'
en "observation for another operation" witness.go 'o.OperationID != req.OperationID ||' 'false ||'
en "observation for another cluster" witness.go 'o.ClusterUID != req.ClusterUID ||' 'false ||'
en "observation for another target" witness.go 'o.Target != req.Target ||' 'false ||'
en "observation from the future" witness.go 'observedAt.After(now.Add(maxClockSkew)) ||' 'false ||'
en "patch without uid precondition" kube.go 'out := []PatchOp{{Op: "test", Path: "/metadata/uid", Value: uid}, {Op: "test", Path: "/metadata/resourceVersion", Value: version}}' 'out := []PatchOp{{Op: "test", Path: "/metadata/resourceVersion", Value: version + uid[:0]}}'
en "patch without version precondition" kube.go 'out := []PatchOp{{Op: "test", Path: "/metadata/uid", Value: uid}, {Op: "test", Path: "/metadata/resourceVersion", Value: version}}' 'out := []PatchOp{{Op: "test", Path: "/metadata/uid", Value: uid + version[:0]}}'
en "no transition annotation" kube.go '	if get(o, "metadata", "annotations") == nil {' '	if get(o, "metadata", "annotations") == nil && false {
	} else if false {'
en "paused deployment" kube.go 'get(d, "spec", "paused") == true' 'false'
en "selector expressions ignored" kube.go 'if len(sel) != 1 || len(labels) == 0' 'if len(labels) == 0'
en "min replicas" kube.go 'if q.MinReplicas > 0 && replicas < q.MinReplicas {' 'if false {'
en "unsafe template" kube.go 'if q.PodTemplateProfile == "stateless-unprivileged" && !safePodSpec(' 'if false && !safePodSpec('
en "privileged container" kube.go 'if sc["privileged"] == true ||' 'if false ||'
en "host network" kube.go '[]string{"hostNetwork", "hostPID", "hostIPC", "shareProcessNamespace"}' '[]string{"hostPID", "hostIPC", "shareProcessNamespace"}'
en "replica bounds unchecked" patch_plugins.go 'if err := env.Rule.CheckReplicas(*p.Replicas); err != nil {' 'if err := env.Rule.CheckReplicas(*p.Replicas); err != nil && false {'
en "image registry unchecked" patch_plugins.go 'if err := env.Policy.CheckImage(p.Image); err != nil {' 'if err := env.Policy.CheckImage(p.Image); err != nil && false {'
en "ingress host" patch_plugins.go 'if rule["host"] != q.Host {' 'if false {'
en "ingress current backend" patch_plugins.go 'if env.Rule.CheckIngressBackend(current) != nil {' 'if false {'
en "ingress service scope" patch_plugins.go 'digest(stringMap(svc, "spec", "selector")) != digest(bs.Selector)' 'false'
en "restore any template under mandate" hotl_plugins.go '!safePodSpec(obj(rev.template, "spec")) || digest(rev.template) != pins.TemplateDigest {' '!safePodSpec(obj(rev.template, "spec")) {'
en "restore revision without Ready pod" hotl_plugins.go 'case target.ready < 1:' 'case false:'
en "mandate on unstable rollout" hotl_plugins.go 'if !r.stable || r.updated != r.desired || r.ready != r.desired || r.blocked {' 'if false {'
en "evict pins unchecked" hotl_plugins.go 'if !decodeInto(jsonRaw(m.Pins), &pins) || pins != v.pins {' 'if !decodeInto(jsonRaw(m.Pins), &pins) {'
en "evict foreign owner" hotl_plugins.go 'if !owners[controllerUID(p, "ReplicaSet")] {' 'if false {'
en "evict capacity" hotl_plugins.go 'if ready != len(v.pods)-1 || ready < v.minimum || c.UID == "" {' 'if c.UID == "" {'
en "evict budget health" hotl_plugins.go 'v.minimum < 1 || v.current < v.minimum' 'v.minimum < 1'
en "evict verify keeps evicted pod" hotl_plugins.go 'if str(pod, "metadata", "uid") == want.Evicted ||' 'if false ||'
en "evict verify loses ready pod" hotl_plugins.go '		if !readyNow[uid] {' '		if !readyNow[uid] && false {'
en "revalidation compares nothing" engine.go 'if fresh.Target != p.Target || fresh.Before != p.Before || fresh.Request != p.Request || fresh.Expected != p.Expected || fresh.Parameters != p.Parameters {' 'if false {'
en "post-claim expiry ignored" engine.go 'if err != nil || !e.now().Before(deadline) {' 'if err != nil || deadline.IsZero() {'
en "authorization expiry not in deadline" engine.go 'expires = append(expires, a.ExpiresAt)' 'expires = append(expires, a.IssuedAt[:0]+p.ExpiresAt)'
en "witness payload not canonical" witness.go 'if err != nil || !bytes.Equal(canonical, s.Payload) {' 'if err != nil || len(canonical) < 0 {'
en "witness payload unknown fields" witness.go 'dec.DisallowUnknownFields()' '// mutated'
en "observation before the claim" witness.go '!observedAt.After(claimed) ||' 'claimed.IsZero() ||'
en "autoscaler ignored" kube.go 'str(h, "spec", "scaleTargetRef", "name") == name {' 'str(h, "spec", "scaleTargetRef", "name") == name && false {'
en "two PDBs" kube.go 'return nil, refuse("DISRUPTION_PROTECTION_NOT_PROVEN", "more than one PodDisruptionBudget selects %s", name)' 'continue'
en "stale PDB" kube.go 'observed != gen ||' 'observed < gen-1000 ||'
en "unknown parameters accepted" kube.go 'dec.DisallowUnknownFields()' '// mutated'
en "scale verify without annotation" patch_plugins.go 'return ok && n == want.Replicas && str(d, "metadata", "uid") == p.Target.UID && annotated(d, tx)' 'return ok && n == want.Replicas && str(d, "metadata", "uid") == p.Target.UID && len(tx) >= 0'
en "restore when rollout healthy" hotl_plugins.go 'if !r.blocked {' 'if false {'
en "evict exit-code signal" hotl_plugins.go 'ok && slices.Contains(q.FixtureExitCodes, code)' 'ok && slices.Contains(q.FixtureExitCodes, code+1000)'
en "unauthenticated proposer" engine.go 'if req.Proposer.ISS == "" || req.Proposer.SUB == "" || !slices.Contains([]string{"oidc", "dev", "service"}, req.Proposer.AuthMethod) {' 'if slices.Contains([]string{}, req.Proposer.AuthMethod) {'

# Reconciliation (Step 8).
en "reconcile without role" reconcile.go 'case !slices.Contains(p.Roles, RoleReconciler):' 'case !slices.Contains(p.Roles, RoleReconciler) && len(p.Roles) > 99:'
en "anonymous reconciler" reconcile.go 'case p.ISS == "" || p.SUB == "":' 'case false:'
en "dev reconciler in production" reconcile.go '(p.AuthMethod != "dev" || e.cfg.Policy.Spec.Environment != "lab")' '(p.AuthMethod != "dev")'
en "service principal reconciles" reconcile.go 'case p.AuthMethod != "oidc" && (p.AuthMethod != "dev" || e.cfg.Policy.Spec.Environment != "lab"):' 'case p.AuthMethod != "oidc" && p.AuthMethod != "dev" && p.AuthMethod != "service":'
en "evidence for any operation" reconcile.go 'if op.Status != store.StatusUnknown && op.Status != store.StatusUnverified {' 'if false {'
en "acknowledged payload unchecked" reconcile.go 'case att.PayloadDigest != a.PayloadDigest:' 'case false:'
en "unbounded note" reconcile.go 'if a.Note == "" || len(a.Note) > maxNote {' 'if a.Note == "" {'
en "requester approval not counted" reconcile.go 'SubjectDigest: rec.BindingDigest, Verdict: "approve", Actor: a.By}' 'SubjectDigest: rec.BindingDigest, Verdict: "reject", Reason: "x", Actor: a.By}'
en "reconciliation quorum ignored" reconcile.go 'CompleteReconciliation(ctx, id, e.cfg.Policy.Spec.Approvals.Reconciliation.Required)' 'CompleteReconciliation(ctx, id, 1)'
en "reject without reason" reconcile.go '(d.Verdict == "reject" && d.Reason == "")' 'false'
en "Decide bypasses reconciler role" engine.go 'if d.SubjectType == "reconciliation" {' 'if false {'
en "recreated target matches" suggest.go 'case target == nil || str(target, "metadata", "uid") != uid:' 'case target == nil:'
en "unannotated change matches intended" suggest.go 'case annotated(target, tx) && intended:' 'case intended:'
en "third value matches before" suggest.go 'case before && !intended:' 'case !intended:'
en "scale generation ignored" suggest.go 'ok && n == before.Replicas && gen == before.Generation' 'ok && n == before.Replicas && gen >= 0'
en "evict spec change ignored" suggest.go 'case spec != want.Pins.SpecDigest:' 'case false:'
en "evicted pod presence ignored" suggest.go 'present = present || str(pod, "metadata", "uid") == want.Evicted' 'present = present && str(pod, "metadata", "uid") == want.Evicted'
st "repeat decision by one actor" authority.go 'if earlier > 0 {' 'if false {'
st "duplicate reconciliation" verify.go 'if dup > 0 {' 'if false {'

# Lab cut-over (Step 9a).
L=internal/labcompat
lc() { mutant "$1" "$L/$2" "$3" "$4" ./internal/labcompat/; }
R=internal/remote
rt() { mutant "$1" "$R/$2" "$3" "$4" ./internal/remote/; }
lc "executed digest unchecked" hitl.go '	if digest != p.Digest {' '	if false {'
lc "displayed change unchecked" hitl.go '	if !sameChange(p.Change, displayed) {' '	if false {'
lc "expired authority not named" hitl.go '		case store.CodeAuthorizationState, store.CodeAuthorizationExpiry:' '		case "MUTATED":'
lc "standing approval accepted" hitl.go '	if v.Decision != "approve" || v.Mode != "one-time" {' '	if v.Decision != "approve" {'
lc "long approval TTL accepted" hitl.go '	if v.TTL <= 0 || v.TTL > 120 {' '	if v.TTL <= 0 {'
lc "operator TTL ignored" hitl.go 'h.Engine.AuthorizeWithin(ctx, p.ID, time.Duration(v.TTL)*time.Second)' 'h.Engine.AuthorizeWithin(ctx, p.ID, 0)'
lc "rejection without reason" hitl.go '		if v.Reason == "" {' '		if false {'
lc "decision digest unchecked" hitl.go '	if err != nil || p.Digest != v.Digest || p.Proposer.SUB != h.Agent.SUB {' '	if err != nil {'
lc "denials not recorded" hitl.go 'store.Event{Kind: "DENIED"' 'store.Event{Kind: "NOTED"'
lc "foreign namespace reaches the engine" wire.go '	if c.Namespace != labNamespace {' '	if false {'
lc "MCP without key" mcp.go '		if !remote.Authorized(r, key) {' '		if false {'
lc "admin without key" hitl.go '		if !remote.Authorized(r, operatorKey) {' '		if false {'
lc "observe without key" observe.go '		if !remote.Authorized(r, operatorKey) {' '		if false {'
lc "observe any namespace" observe.go '	if c.Namespace != labNamespace || !resourceName.MatchString(c.Name) {' '	if !resourceName.MatchString(c.Name) {'
lc "applied shown verified" ledger.go '		if op.Status == store.StatusAppliedUnverified {' '		if false {'
lc "diagnose writes" hitl.go '			if name != "inspect_deployment" && !(name == "inspect_resource" && h.ResourceReader != nil) {' '			if false {'
lc "sidecar error swallowed" diagnose.go '	if out.Result.IsError {' '	if false {'
# Step 9b: HOTL detector tier (labcompat hotl.go, repair.go).
lc "grant TTL above 1h" hotl.go 'g.TTL > 3600' 'g.TTL > 3601'
lc "grant TTL below 60 s" hotl.go 'g.TTL < 60' 'g.TTL < 59'
lc "grant uses above 10" hotl.go 'g.Uses > 10' 'g.Uses > 11'
lc "grant interval below 60" hotl.go 'g.Interval < 60' 'g.Interval < 59'
lc "grant against stale review" hotl.go '	if g.Binding != "" && g.Binding != s.Binding {' '	if false {'
lc "grant on unhealthy baseline" hotl.go '			if !p.Ready || p.Deleting || p.Phase != "Running" {' '			if (!p.Ready || p.Deleting || p.Phase != "Running") && false {'
lc "parallel mandate limit" hotl.go '	if parallel >= maxParallelMandates {' '	if false {'
lc "review changed during grant" hotl.go '	if err == nil && after.Binding != s.Binding {' '	if err == nil && after.Binding != s.Binding && false {'
lc "grant without baseline proof" hotl.go 'len(s.Pods) < 2 || len(s.Pods) != s.DeploymentReplicas {' 'len(s.Pods) < 2 {'
lc "old mandate not superseded" hotl.go '		if old.Target.Name == name {' '		if false {'
lc "agent write tool accepted" hotl.go '	if name != "inspect_repair" {' '	if false {'
lc "agent namespace unchecked" hotl.go '	if v.Namespace != labNamespace {' '	if false {'
lc "agent reads unmandated deployment" hotl.go 'if !slices.ContainsFunc(active, func(m store.Mandate) bool { return m.Target.Name == name }) {' 'if false {'
lc "historical repair attributed to fresh mandate" hotl.go 'if mandates[op.MandateID] && (last == nil || op.Created.After(last.Created)) {' 'if l.Mandates[op.MandateID].DeploymentName == name && (last == nil || op.Created.After(last.Created)) {'
lc "converging repair reported healthy" hotl.go '	case last != nil && last.Status == string(store.StatusAppliedUnverified):' '	case false:'
lc "missing replica counted healthy" hotl.go 'healthy := len(s.Pods) > 0 && len(s.Pods) == s.DeploymentReplicas' 'healthy := len(s.Pods) > 0'
lc "unfinished readback shown" hotl.go '			r.Witness = nil // a NOT_SATISFIED' '			_ = r // a NOT_SATISFIED'
lc "exhausted mandate shown live" hotl.go 'r.Revoked = m.Status != "ACTIVE" && m.Status != "PENDING_APPROVAL"' 'r.Revoked = m.Status == "REVOKED"'
lc "stopped while authority live" hotl.go '			l.Stopped = false' '			_ = l'
lc "stop leaves mandates active" hotl.go '		if err := h.Store.RevokeMandate(ctx, m.ID, h.Operator, "MANDATE_REVOKED_OR_STOPPED"); err != nil {' '		if err := error(nil); err != nil && m.ID == "" {'
lc "detector refusal hidden" hotl.go '	case refused != nil && (last == nil || refused.At.After(last.Created)):' '	case false:'
lc "repair GitOps object" repair.go '	if gitOpsManaged(d) {' '	if false {'
lc "repair single replica" repair.go '	if replicas < 2 {' '	if replicas < 1 {'
lc "repair stale rollout observation" repair.go '	if integer(d, "status", "observedGeneration") != gen {' '	if false {'
lc "repair unstable rollout with budget" repair.go '	if updated != replicas {' '	if false {'
lc "prepare PDB without ready capacity" repair.go 'ready < 1 || (updated == replicas && ready != replicas)' '(updated == replicas && ready != replicas)'
lc "repair under autoscaler" repair.go '		if str(h, "spec", "scaleTargetRef", "kind") == "Deployment" && str(h, "spec", "scaleTargetRef", "name") == name {' '		if str(h, "spec", "scaleTargetRef", "kind") == "Deployment" && str(h, "spec", "scaleTargetRef", "name") == name && false {'
lc "repair without PDB" repair.go '		return s, fmt.Errorf("PDB_MISSING: create a PodDisruptionBudget for %s before granting repair", name)' '		_ = 0'
lc "repair unsafe pod" repair.go '		if !pattern.MatchString(str(p, "metadata", "name")) || !engine.SafePodSpec(spec) {' '		if (!pattern.MatchString(str(p, "metadata", "name")) || !engine.SafePodSpec(spec)) && false {'
lc "repair foreign owner" repair.go '		if v.Owner == "" {' '		if false {'
lc "repair observe unauthenticated" repair.go '		if !remote.Authorized(r, operatorKey) {' '		if !remote.Authorized(r, operatorKey) && false {'
lc "fixture exit code ignored" repair.go 'ok && code == 23 {' 'ok && code == 24 {'
mutant "view without mandates" internal/store/view.go '		if q.Mandates {' '		if false {' ./internal/labcompat/
mutant "view drops mandate events" internal/store/view.go 'FROM events WHERE mandate_id = ?' 'FROM events WHERE mandate_id = ? AND seq < 0' ./internal/labcompat/
rt "short keys authorize" witness.go 'return len(key) >= 32 && subtle' 'return len(key) >= 0 && subtle'
rt "witness without key" witness.go '		if !Authorized(r, key) {' '		if false {'
rt "witness follows redirects" witness.go 'error { return http.ErrUseLastResponse }}' 'error { return nil }}'
rt "reader serves a foreign namespace" reader.go 'request.Namespace != namespace ||' 'false ||'
rt "unknown request fields" witness.go '	d.DisallowUnknownFields()' '	// mutated'
mutant "operator TTL cannot shorten" "$E/engine.go" '	if maxTTL > 0 && maxTTL < ttl {' '	if false {' ./internal/labcompat/

K=internal/kube
kb() { mutant "$1" "$K/$2" "$3" "$4" ./internal/kube/; }
kb "write retried on Retry-After" writer.go 'res := req.AbsPath(path...).Body(body).MaxRetries(0).Do(ctx)' 'res := req.AbsPath(path...).Body(body).MaxRetries(1).Do(ctx)'
kb "redirect followed" writer.go 'error { return http.ErrUseLastResponse }' 'error { return nil }'
kb "any transport error NOT_SUBMITTED" writer.go 'if errors.As(err, &d) {' 'if errors.As(err, &d) || err != nil {'
kb "dial failure UNKNOWN" writer.go 'return nil, &dialError{err: err}' 'return nil, err'
kb "3xx as success" writer.go 'case code >= 200 && code < 300:' 'case code >= 200 && code < 400:'
kb "patch without preconditions" writer.go 'if !guarded(call.Patch) {' 'if false {'
kb "uid test alone suffices" writer.go 'return uid && version' 'return uid || version'
kb "empty test value accepted" writer.go 'if op.Op != "test" || !ok || v == "" {' 'if op.Op != "test" || !ok || len(v) < 0 {'
kb "eviction without preconditions" writer.go 'if call.UID == "" || call.Version == "" {' 'if false {'
kb "write name unchecked" writer.go 'if errs := validation.IsDNS1123Subdomain(call.Name); len(errs) > 0 {' 'if false {'
kb "write namespace unchecked" writer.go 'if errs := validation.IsDNS1123Label(call.Namespace); len(errs) > 0 {' 'if false {'
kb "Pod patchable" writer.go '"Ingress":    {"/apis/networking.k8s.io/v1", "ingresses"},' '"Ingress": {"/apis/networking.k8s.io/v1", "ingresses"}, "Pod": {"/api/v1", "pods"},'
kb "Secrets readable" reader.go '"Ingress":                 {Group: "networking.k8s.io", Version: "v1", Resource: "ingresses"},' '"Ingress": {Group: "networking.k8s.io", Version: "v1", Resource: "ingresses"}, "Secret": {Version: "v1", Resource: "secrets"},'
kb "read namespace unchecked" reader.go 'if errs := validation.IsDNS1123Label(namespace); len(errs) > 0 {' 'if false {'
kb "list answer trusted" reader.go 'if u.GetNamespace() != namespace || !sel.Matches(labels.Set(u.GetLabels())) {' 'if false {'
kb "get answer trusted" reader.go 'if u.GetNamespace() != namespace || u.GetName() != name {' 'if false {'
kb "missing object is an error" reader.go 'return nil, engine.ErrNotFound' 'return nil, err'
kb "selector unvalidated" reader.go 'sel, err := labels.ValidatedSelectorFromSet(selector)' 'sel, err := labels.SelectorFromSet(selector), error(nil)'
kb "witness for another cluster" witness.go 'if req.ClusterUID != w.clusterUID {' 'if false {'
kb "failed target read signed" witness.go 'case !errors.Is(err, engine.ErrNotFound):' 'case false:'
kb "failed object read signed" witness.go 'if err != nil && !errors.Is(err, engine.ErrNotFound) {' 'if false {'
kb "failed list signed" witness.go 'ref.Selector); err != nil {' 'ref.Selector); err != nil && false {'
kb "witness key unchecked" witness.go 'if len(wc.Key) != ed25519.PrivateKeySize || wc.KeyID == "" {' 'if wc.KeyID == "" {'
kb "writer may be witness" identity.go 'if n.Reader == n.Writer || n.Writer == n.Witness || n.Reader == n.Witness {' 'if n.Reader == n.Writer || n.Reader == n.Witness {'
kb "unanswered review ignored" identity.go '					errs = append(errs, err)' '					_ = err'
kb "writer permissions unchecked" identity.go 'check("writer", n.Writer, ids.Writer, forbiddenForAll)' '// mutated'
kb "witness may write" identity.go 'check("witness", n.Witness, ids.Witness, append(append([]Permission{}, forbiddenForAll...), writes...))' 'check("witness", n.Witness, ids.Witness, forbiddenForAll)'
kb "cluster-wide grants unchecked" identity.go 'for _, ns := range append([]string{""}, scope...) {' 'for _, ns := range scope {'
kb "anonymous identity" identity.go 'if r.Status.UserInfo.Username == "" {' 'if false {'
kb "empty scope" identity.go 'if len(scope) == 0 {' 'if false {'
kb "secret reads permitted" identity.go '{"get", "", "secrets", ""}, {"list", "", "secrets", ""},' '{"list", "", "secrets", ""},'
kb "cluster without UID" identity.go 'if ns.UID == "" {' 'if false {'

mutant "native console accepts foreign cluster" internal/labconsole/cluster.go 'if ns.Name != "kube-system" || string(ns.UID) != c.uid {' 'if ns.Name != "kube-system" {' ./internal/labconsole/
mutant "native console ignores failed health probe" internal/labconsole/cluster.go 'if response.StatusCode != http.StatusOK {' 'if false {' ./internal/labconsole/
mutant "PDB setup ignores reviewed deployment" internal/labconsole/hotl.go 'if pdbSetupBinding(d) != binding {' 'if false {' ./internal/labconsole/
mutant "native console follows operator redirects" internal/labconsole/client.go 'CheckRedirect: rejectRedirect' 'CheckRedirect: nil' ./internal/labconsole/
mutant "native confirmation ignores extra or duplicate arguments" internal/labconsole/hitl.go 'strictArguments(v.Args.Call.Args, args) != nil' 'false' ./internal/labconsole/

mutant "lab reconciliation drops the acknowledged digest" internal/labcompat/reconciliation.go 'PayloadDigest: req.PayloadDigest,' 'PayloadDigest: "",' ./internal/labcompat/
mutant "lab reconciliation acknowledges as the agent" internal/labcompat/reconciliation.go 'Note: req.Note, By: operator,' 'Note: req.Note, By: AgentPrincipal(),' ./internal/labcompat/

st "coordination allows claims before both tiers enroll" coordination.go 'if enrolled != 2 {' 'if false {'
st "coordination ignores another tier's block" coordination.go 'AND name = ? LIMIT 1' 'AND name = ? AND 0 LIMIT 1'

echo "mutation: $pass killed, $failed failed"
[ "$failed" = 0 ]
