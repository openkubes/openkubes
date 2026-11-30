SHELL := /bin/bash
.DEFAULT_GOAL := admission-debug
.NOTPARALLEL:
K := kubectl --kubeconfig .runtime/kubeconfig --context kind-ok-hitl-hotl-lab

help: ## Show independent admission diagnostic target
	@awk 'BEGIN {FS=":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "%-22s %s\n",$$1,$$2}' $(MAKEFILE_LIST)

admission-debug: ## Read admission setup while the installer is running; no script edits required
	@umask 077; \
	test "$$(kubectl --kubeconfig .runtime/kubeconfig config current-context)" = kind-ok-hitl-hotl-lab && \
	test "$$(kubectl --kubeconfig .runtime/kubeconfig config view --minify -o json | jq -r '.clusters[0].cluster.server')" = "$$(jq -r .server .runtime/owner.json)" && \
	test "$$(docker inspect ok-hitl-hotl-lab-control-plane --format '{{.Id}}')" = "$$(jq -r .container_id .runtime/owner.json)" && \
	test "$$($(K) get namespace kube-system -o jsonpath='{.metadata.uid}')" = "$$(jq -r .cluster_uid .runtime/owner.json)" && \
	$(K) get pods,jobs,deployments -n kyverno -o json > "$$(cat .runtime/evidence-dir)/admission-setup-state.json" && \
	$(K) get events -n kyverno -o json > "$$(cat .runtime/evidence-dir)/admission-setup-events.json"
	@$(K) logs -n kyverno -l app.kubernetes.io/component=admission-controller --all-containers --tail=120 > "$$(cat .runtime/evidence-dir)/admission-setup.log" 2>&1 || true
	@docker exec ok-hitl-hotl-lab-control-plane journalctl --no-pager -u containerd -n 80 > "$$(cat .runtime/evidence-dir)/admission-image-pull.log" 2>&1
	@jq '[.items[]|{kind,name:.metadata.name,phase:.status.phase,ready:.status.readyReplicas,states:[.status.containerStatuses[]?.state]}]' "$$(cat .runtime/evidence-dir)/admission-setup-state.json"

admission-cli-cases: admission-debug ## Prepare private real workload inputs for offline CLI checks
	@mkdir -p .runtime/admission-cli
	@$(K) get deployment repair-once -n kagent-lab -o json > .runtime/admission-cli/base.json
	@$(K) create --dry-run=client -f manifests/admission-policy.yaml -o json > .runtime/admission-cli/policy.json
	@cp .runtime/admission-cli/policy.json .runtime/admission-cli/policy.yaml
	@jq --arg case baseline -f tests/admission-cases.jq .runtime/admission-cli/base.json > .runtime/admission-cli/good.json
	@jq --arg case secret-volume -f tests/admission-cases.jq .runtime/admission-cli/base.json > .runtime/admission-cli/bad.json
	@jq '(.spec.validations[]|select(.message|startswith("OK236 secret references"))|.expression)="true"' .runtime/admission-cli/policy.json > .runtime/admission-cli/mutant.yaml

admission-cli-inspect: admission-cli-cases ## Inspect isolated policy evaluation before asserting outcomes
	@bash tests/admission-cli.sh "$$(cat .runtime/kyverno-cli-image)" "$$(pwd)/.runtime/admission-cli" "$$(cat .runtime/evidence-dir)"

.PHONY: help admission-debug admission-cli-cases admission-cli-inspect
