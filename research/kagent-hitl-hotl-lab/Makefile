SHELL := /bin/bash
.DEFAULT_GOAL := help
.NOTPARALLEL:
export PROPOSAL DIGEST REASON TTL_SECONDS APPROVAL ACTION TARGET OBSERVATION BEFORE AFTER EXPECT SESSION

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "%-22s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

preflight: ## Check tools, Docker and the explicitly configured model
	@bash scripts/lab.sh preflight

configure: ## Create a private .env without overwriting existing configuration
	@bash scripts/lab.sh configure

model-pull: ## Explicitly download the configured Ollama model (never automatic)
	@bash scripts/lab.sh model-pull

charts: ## Fetch and inspect the pinned official OCI charts without cluster access
	@bash scripts/lab.sh charts

upstream-source: ## Download the pinned upstream source for compatibility inspection only
	@mkdir -p .runtime/upstream
	@curl -fsSL --connect-timeout 10 --max-time 120 https://api.github.com/repos/kagent-dev/kagent/tarball/refs/tags/v0.9.12 -o .runtime/upstream/kagent.tar.gz
	@tar -xzf .runtime/upstream/kagent.tar.gz --strip-components=1 -C .runtime/upstream

network-charts: ## Fetch the pinned CNI chart without installing anything
	@bash scripts/lab.sh network-charts

network-debug: ## Read CNI startup diagnostics from the dedicated lab context
	@test "$$(kubectl --kubeconfig .runtime/kubeconfig config current-context)" = kind-ok-hitl-hotl-lab
	@kubectl --kubeconfig .runtime/kubeconfig --context kind-ok-hitl-hotl-lab -n kube-system get pods -o json > "$$(cat .runtime/evidence-dir)/network-pods.json"
	@kubectl --kubeconfig .runtime/kubeconfig --context kind-ok-hitl-hotl-lab -n kube-system get events -o json > "$$(cat .runtime/evidence-dir)/network-events.json"
	@kubectl --kubeconfig .runtime/kubeconfig --context kind-ok-hitl-hotl-lab -n kube-system logs daemonset/cilium --all-containers --tail=80 > "$$(cat .runtime/evidence-dir)/network.log" 2>&1 || true

builder-pull: ## Pull the official pinned Go builder; no host Go installation
	@bash scripts/lab.sh builder-pull

build-executor: ## Test and build the local gateway/executor image
	@bash scripts/lab.sh build-executor

fmt-executor: ## Format Go source using the containerized builder
	@bash scripts/lab.sh fmt-executor

test-executor: ## Test authorization, replay, durability and management-route rejection
	@bash scripts/lab.sh test-executor

test-executor-mutation: ## Deliberately break digest validation and require a failing test
	@bash scripts/lab.sh test-executor-mutation

verify-isolation: ## Prove agent network isolation using positive and negative controls
	@bash scripts/lab.sh verify-isolation

hitl-install: ## Enable narrow HITL only after live isolation and identity checks pass
	@bash scripts/lab.sh hitl-install

approval-show: ## Read the independent private authorization ledger
	@bash scripts/lab.sh approval-show

approval-grant: ## Record one approval for exact PROPOSAL and DIGEST (TTL_SECONDS <= 120)
	@bash scripts/lab.sh approval-grant

approval-reject: ## Reject exact PROPOSAL and DIGEST with REASON
	@bash scripts/lab.sh approval-reject

approval-revoke: ## Revoke the recorded APPROVAL ID
	@bash scripts/lab.sh approval-revoke

observe: ## Read actual state with the separate verifier (ACTION, TARGET, OBSERVATION)
	@bash scripts/lab.sh observe

mcp-request: ## Submit the locally prepared private MCP request; never grants authority
	@bash scripts/lab.sh mcp-request

verify-evidence: ## Correlate PROPOSAL, BEFORE/AFTER observation labels and EXPECT outcome
	@bash scripts/lab.sh verify-evidence

capture-session: ## Capture native UI history and tasks for SESSION outside Git
	@bash scripts/lab.sh capture-session

boundary-drills: ## Deny real unapproved/expired/revoked/mismatched requests against the initial backend
	@bash scripts/lab.sh boundary-drills

hitl-debug: ## Capture private executor, gateway and HITL runtime diagnostics
	@bash scripts/lab.sh hitl-debug

verify-hitl: ## Measure named, namespace and cluster-scope rights of HITL identities
	@bash scripts/lab.sh verify-hitl

verify-session: ## Check SESSION and exact PROPOSAL/REASON for a completed rejection without retry
	@bash scripts/lab.sh verify-session

hitl-state: ## Read rollout, replica readiness and backend of the actual demo workloads
	@bash scripts/lab.sh hitl-state

up: ## Create the owned kind cluster and install read-only kagent
	@bash scripts/lab.sh up

install: up ## Install the pinned read-only lab

upgrade: up ## Reconcile the same pinned lab version; never upgrade to 1.x

verify: ## Verify readiness, model connectivity and actual read-only identity rights
	@bash scripts/lab.sh verify

fixtures: ## Install healthy/crashing/image-pull fixtures, Ingress and read-only agent
	@bash scripts/lab.sh fixtures

invoke-inspector: ## Run one real read-only A2A diagnosis and retain private evidence
	@bash scripts/lab.sh invoke-inspector

diff: ## Show read-only differences for the lab manifests
	@bash scripts/lab.sh diff

debug: ## Capture private diagnostic output outside the repository
	@bash scripts/lab.sh debug

dashboard: ## Forward the native kagent UI to loopback only (Ctrl-C to stop)
	@bash scripts/lab.sh dashboard

clean: ## Remove only the owned disposable cluster; preserve evidence and models
	@bash scripts/lab.sh clean

lint: ## Check shell syntax and versioned YAML
	@for script in scripts/*.sh tests/*.sh; do bash -n "$$script" || exit; done
	@yamllint -d '{extends: default, rules: {document-start: disable, line-length: disable}}' manifests/*.yaml

test: ## Run isolated lifecycle safety tests without a real cluster
	@bash tests/safety.sh

test-mutation: ## Prove safety tests fail when the cleanup guard is deliberately broken
	@bash tests/safety.sh --mutation

.PHONY: help preflight configure model-pull charts upstream-source up install upgrade verify fixtures invoke-inspector diff debug dashboard clean lint test test-mutation
.PHONY: network-charts builder-pull build-executor fmt-executor test-executor test-executor-mutation
.PHONY: network-debug verify-isolation hitl-install approval-show approval-grant approval-reject approval-revoke observe mcp-request verify-evidence
.PHONY: capture-session
.PHONY: boundary-drills
.PHONY: hitl-debug
.PHONY: verify-hitl
.PHONY: verify-session
.PHONY: hitl-state
