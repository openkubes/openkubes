#!/usr/bin/env bash
# Real API dry-runs and measured authorization, never persisted unsafe fixtures.
test_admission() {
  assert_context; evidence_dir
  repair_state > /dev/null
  jq -e '.stopped and all(.mandates[];.revoked)' "$EVIDENCE_DIR/repair-ledger-latest.json" >/dev/null || die 'Revoke repair mandates before admission tests'
  kubectl_read wait --for=jsonpath='{.status.conditionStatus.ready}'=true namespacedvalidatingpolicy/lab-workload-boundary -n kagent-lab --timeout=120s
  mkdir -p "$RUNTIME/admission"
  OBSERVATION=admission-before repair_observe > /dev/null
  : > "$RUNTIME/admission/results.jsonl"
  local scenario expected rc
  for scenario in baseline metadata serviceaccount automount secret-volume secret-projection token-projection secret-env secret-envfrom imagepull-secret hostpath hostnetwork hostpid hostipc privileged privileged-init capability root escalation writable-root image command arguments init-container-intent; do
    kubectl_read get deployment repair-once -n kagent-lab -o json > "$RUNTIME/admission/base.json"
    jq --arg case "$scenario" -f "$LAB_DIR/tests/admission-cases.jq" "$RUNTIME/admission/base.json" > "$RUNTIME/admission/$scenario.json"
    rc=0
    kubectl_mutate replace --dry-run=server -f "$RUNTIME/admission/$scenario.json" -o json > "$EVIDENCE_DIR/admission-$scenario.log" 2>&1 || rc=$?
    expected=allowed
    case "$scenario" in
      baseline|metadata) [[ "$rc" == 0 ]] || die "Positive admission control failed: $scenario" ;;
      *)
        case "$scenario" in
          serviceaccount) expected='OK236 service account' ;;
          automount) expected='OK236 API token' ;;
          secret-*|token-projection|imagepull-secret) expected='OK236 secret references' ;;
          host*) expected='OK236 host access' ;;
          privileged*|capability|root|escalation|writable-root) expected='OK236 privileged' ;;
          image|command|arguments|init-container-intent) expected='OK236 workload intent' ;;
        esac
        [[ "$rc" != 0 ]] && rg -q 'lab-workload-boundary' "$EVIDENCE_DIR/admission-$scenario.log" &&
          rg -q "$expected" "$EVIDENCE_DIR/admission-$scenario.log" || die "Kyverno-specific denial NOT PROVEN: $scenario"
        ;;
    esac
    jq -nc --arg scenario "$scenario" --arg expected "$expected" --argjson rc "$rc" '{scenario:$scenario,result:"PASS",expected:$expected,exit_code:$rc,dry_run:true}' >> "$RUNTIME/admission/results.jsonl"
    printf 'PASS: admission %s (%s)\n' "$scenario" "$expected"
  done
  # Scope control is an operator dry-run, not an agent write in another namespace.
  kubectl_read get deployment ok236-admission-scope-control -n default --ignore-not-found -o json > "$RUNTIME/admission/foreign-object.json"
  [[ ! -s "$RUNTIME/admission/foreign-object.json" ]] || die 'Foreign scope-control name already exists'
  jq --arg case foreign -f "$LAB_DIR/tests/admission-cases.jq" "$RUNTIME/admission/base.json" > "$RUNTIME/admission/foreign.json"
  kubectl_mutate create --dry-run=server -f "$RUNTIME/admission/foreign.json" -o json > "$EVIDENCE_DIR/admission-foreign.log" 2>&1
  kubectl_read get deployment ok236-admission-scope-control -n default --ignore-not-found -o json > "$RUNTIME/admission/foreign-object.json"
  [[ ! -s "$RUNTIME/admission/foreign-object.json" ]] || die 'Dry-run persisted a foreign workload'
  jq -nc '{scenario:"foreign",result:"PASS",expected:"allowed outside policy scope; not persisted",dry_run:true}' >> "$RUNTIME/admission/results.jsonl"
  OBSERVATION=admission-after repair_observe > /dev/null
  jq -e --slurpfile before "$EVIDENCE_DIR/repair-observation-admission-before.json" \
    'def intent: .observed|{deployment_uid,generation,spec_digest,template_digest,pdb_uid,pdb_digest,pods:([.pods[]|{uid,replicaset_uid}]|sort_by(.uid))}; intent==($before[0]|intent)' \
    "$EVIDENCE_DIR/repair-observation-admission-after.json" >/dev/null || die 'Admission dry-runs changed actual workload intent or Pod identities'
  jq -s . "$RUNTIME/admission/results.jsonl" > "$EVIDENCE_DIR/admission-results.json"
  kubectl_read get namespacedvalidatingpolicy lab-workload-boundary -n kagent-lab -o json > "$EVIDENCE_DIR/admission-policy.json"
  kubectl_read get validatingwebhookconfigurations -o json > "$EVIDENCE_DIR/admission-webhooks.json"
  printf 'PASS: 25 real server dry-run cases; actual intent/Pod identities unchanged\n'
}

verify_admission_rights() {
  assert_context; evidence_dir
  local identity ns resource verb
  local identities=(system:serviceaccount:kagent:kagent-tools system:serviceaccount:kagent:lab-inspector
    system:serviceaccount:kagent-execution:lab-executor system:serviceaccount:kagent-execution:lab-verifier
    system:serviceaccount:kagent-execution:lab-repair-executor system:serviceaccount:kagent-execution:lab-repair-verifier
    system:serviceaccount:kagent-execution:lab-repair-trigger system:serviceaccount:kagent-execution:lab-repair-tick
    system:serviceaccount:kagent-lab:repair-workload)
  for identity in "${identities[@]}"; do
    for ns in kagent-lab kagent kagent-execution default; do
      for resource in namespacedvalidatingpolicies.policies.kyverno.io namespacedmutatingpolicies.policies.kyverno.io policyexceptions.policies.kyverno.io; do
        for verb in create update patch delete; do check_permission no "$identity" "$verb" "$resource" "$ns"; done
      done
    done
    for resource in validatingpolicies.policies.kyverno.io mutatingpolicies.policies.kyverno.io validatingwebhookconfigurations.admissionregistration.k8s.io mutatingwebhookconfigurations.admissionregistration.k8s.io validatingadmissionpolicies.admissionregistration.k8s.io validatingadmissionpolicybindings.admissionregistration.k8s.io customresourcedefinitions.apiextensions.k8s.io; do
      for verb in create update patch delete; do check_permission no "$identity" "$verb" "$resource" kagent-lab; done
    done
  done > "$EVIDENCE_DIR/admission-rights.log" 2>&1
  verify_hotl_rights yes > "$EVIDENCE_DIR/phase7-repair-rights.log" 2>&1
  verify_hitl_rights yes > "$EVIDENCE_DIR/phase7-hitl-rights.log" 2>&1
  printf 'PASS: additional admission/CRD rights denied for nine identities; existing repair/HITL rights rechecked\n'
}
