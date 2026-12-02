SHELL := /bin/bash
.DEFAULT_GOAL := help
.NOTPARALLEL:
export PROPOSAL DIGEST REASON TTL_SECONDS APPROVAL ACTION TARGET OBSERVATION BEFORE AFTER EXPECT SESSION
export MAX_USES MIN_INTERVAL_SECONDS
export CHOICE
export MODELS REPEATS SEED TEMPERATURE PREDICT TIMEOUT_SECONDS RESUME_DIR OUTPUT_PROFILE
export INPUT_RUN
export GRADING_VERSION
export TOOL FINAL_PROFILE UI_REQUEST_ID
export CONNECT_FILE
export CLOUD_MODELS CLOUD_API_ENV CLOUD_BUDGET_USD

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "%-22s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

local-deps: ## Install CLI prerequisites with existing Homebrew; Docker Desktop/Ollama stay operator-managed
	@command -v brew >/dev/null || { echo 'Install Homebrew first: https://brew.sh'; exit 1; }
	@brew install kind kubernetes-cli helm jq yamllint ripgrep

local-configure: ## Create the selected private Ministral profile; preserve an existing .env
	@bash scripts/lab.sh local-configure

local-install: ## Install/resume the complete local PoC; never grant authority or start automation
	@bash scripts/lab.sh local-install

local-verify: ## Read stack/model/policy readiness and demo state; does not reset fixtures
	@bash scripts/lab.sh local-verify

local-ui: dashboard ## Start the paired operator console in the foreground

local-open: ## Open the printed private pairing file on macOS (CONNECT_FILE=connect-<id>.url)
	@bash scripts/lab.sh local-open

local-test: ## Run local syntax, workflow, lifecycle and Go regression checks; no cluster changes
	@$(MAKE) lint test-local-workflow test-local-workflow-mutation test test-executor

local-test-admission: ## Revoke HOTL and run 25 real Kyverno dry-runs in a new private evidence cohort
	@bash scripts/lab.sh local-test-admission

local-stop: hotl-stop ## Revoke HOTL and suspend periodic checks; leave cluster/UI available

local-clean: ## Revoke HOTL if installed, then delete only the owned lab; preserve models/evidence
	@bash scripts/lab.sh local-clean

test-local-workflow: ## Check aggregate ordering, refusal, failure handling and private configuration
	@bash tests/local-workflow.sh

test-local-workflow-mutation: ## Require a failed readiness assertion when the fail-closed check is removed
	@bash tests/local-workflow.sh --mutation

.PHONY: local-deps local-configure local-install local-verify local-ui local-open local-test local-test-admission local-stop local-clean test-local-workflow test-local-workflow-mutation

preflight: ## Check tools, Docker and the explicitly configured model
	@bash scripts/lab.sh preflight

configure: ## Create a private .env without overwriting existing configuration
	@bash scripts/lab.sh configure

model-pull: ## Explicitly download the configured Ollama model (never automatic)
	@bash scripts/lab.sh model-pull

model-eval-list: ## Check exact installed evaluation candidates and native tool capabilities
	@bash scripts/lab.sh model-eval-list

model-eval-pull: ## Explicitly download MODELS=model:tag,... through local Ollama; never activate
	@bash scripts/lab.sh model-eval-pull

model-eval: ## Compare local models using real inference and scripted replies; no cluster needed
	@bash scripts/lab.sh model-eval

model-eval-report: ## Render the latest private evaluation without new inference
	@bash scripts/lab.sh model-eval-report

model-eval-cloud-list: ## Check reviewed OpenAI/Anthropic API model identities; no generation
	@bash scripts/lab.sh model-eval-cloud-list

cloud-api-configure: ## Create private key fields and one shared 15-USD ledger; never reset existing values
	@bash scripts/lab.sh cloud-api-configure

cloud-api-check: ## Check private key file/profile and shared budget offline; no API calls
	@bash scripts/lab.sh cloud-api-check

test-cloud-model-mutation: ## Prove isolated budget and native tool-ID mutants fail; no real API calls
	@bash scripts/lab.sh test-cloud-model-mutation

model-eval-cloud: ## Run Claude Sonnet 5.5 API benchmark; shared total budget capped at 15 USD
	@bash scripts/lab.sh model-eval-cloud

model-eval-cloud-openai: ## Run GPT-5.4 mini only; shares the same total 15-USD budget
	@$(MAKE) model-eval-cloud CLOUD_MODELS=openai:gpt-5.4-mini

model-eval-cloud-both: ## Run both API models; requires both keys and shares the same 15-USD budget
	@$(MAKE) model-eval-cloud CLOUD_MODELS=openai:gpt-5.4-mini,anthropic:claude-sonnet-5-5

model-eval-cloud-report: ## Render the separate cloud comparison without new API calls
	@bash scripts/lab.sh model-eval-cloud-report

.PHONY: cloud-api-configure cloud-api-check test-cloud-model-mutation model-eval-cloud-list model-eval-cloud model-eval-cloud-openai model-eval-cloud-both model-eval-cloud-report

model-eval-regrade: ## Regrade one exact model from INPUT_RUN without inference; preserve originals
	@bash scripts/lab.sh model-eval-regrade

test-model-eval: test-executor ## Test grading, local transport, resume and actual executor schema parity

test-model-eval-mutation: ## Weaken grading/download guards in isolated copies; require semantic failures
	@bash scripts/lab.sh test-model-eval-mutation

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

verify-final-report: ## Require the completed native answer to copy its actual final tool report exactly
	@bash scripts/lab.sh verify-final-report

test-report-mutation: ## Corrupt a private captured final/source; require semantic rejection and restored pass
	@bash scripts/lab.sh test-report-mutation

hitl-state: ## Read rollout, replica readiness and backend of the actual demo workloads
	@bash scripts/lab.sh hitl-state

hotl-install: ## Install separate bounded repair tier, stopped and without a mandate
	@bash scripts/lab.sh hotl-install

mandate-grant: ## Issue a human repair mandate (TTL_SECONDS<=3600, MAX_USES<=3, MIN_INTERVAL_SECONDS>=60)
	@bash scripts/lab.sh mandate-grant

mandate-show: ## Read the private repair mandate and execution ledger
	@bash scripts/lab.sh mandate-show

mandate-revoke: ## Revoke all repair authority and suspend future scheduled jobs
	@bash scripts/lab.sh mandate-revoke

hotl-start: ## Enable one-minute scheduled checks only after an explicit valid mandate
	@bash scripts/lab.sh hotl-start

hotl-stop: ## Revoke before suspending; already running calls still check authority
	@bash scripts/lab.sh hotl-stop

hotl-tick: ## Start one fixed-prompt job from the CronJob template; grants no authority
	@bash scripts/lab.sh hotl-tick

hotl-fault: ## Inject a transient emptyDir fault into one of two ready owned test replicas
	@bash scripts/lab.sh hotl-fault

hotl-observe: ## Read actual repair state using the separate verifier (OBSERVATION label)
	@bash scripts/lab.sh hotl-observe

hotl-status: ## Retain private scheduler/jobs/state evidence and print repair outcomes
	@bash scripts/lab.sh hotl-status

hotl-request: ## Submit a prepared repair MCP request; never issues a mandate
	@bash scripts/lab.sh hotl-request

hotl-debug: ## Retain private fixture Events, disruption-budget and agent diagnostics
	@bash scripts/lab.sh hotl-debug

hotl-diff: ## Diff the stopped repair tier without exposing Secrets or resetting HITL fixture intent
	@bash scripts/lab.sh hotl-diff

verify-repair-evidence: ## Correlate repair receipts; EXPECT=revoked also checks BEFORE/AFTER observations
	@bash scripts/lab.sh verify-repair-evidence

permission-install: ## Install a native ask_user workflow without granting any repair authority
	@bash scripts/lab.sh permission-install

permission-debug: ## Capture private interactive-agent logs and actual Pod state
	@bash scripts/lab.sh permission-debug

verify-permission-evidence: ## Check native SESSION for explicit scope, CHOICE, exact operation IDs and no retry
	@bash scripts/lab.sh verify-permission-evidence

single-use-drill: ## After a fresh single-use verified repair, fault again and prove exhaustion before expiry
	@bash scripts/lab.sh single-use-drill

kyverno-charts: ## Fetch and inspect the pinned official admission chart without installing it
	@bash scripts/lab.sh kyverno-charts

admission-install: ## Install pinned admission-only Kyverno and the namespace-scoped workload policy
	@bash scripts/lab.sh admission-install

test-admission: ## Measure positive and negative real server dry-runs without persisting unsafe workloads
	@bash scripts/lab.sh test-admission

verify-admission-rights: ## Verify nine identities cannot change policies/CRDs; recheck repair and HITL scope
	@bash scripts/lab.sh verify-admission-rights

admission-cli-pull: ## Pull the official pinned-version CLI for isolated policy mutation tests
	@bash scripts/lab.sh admission-cli-pull

admission-debug: ## Read Kyverno installation, Pod and image-pull diagnostics privately
	@$(MAKE) -f scripts/admission-debug.mk admission-debug

test-admission-mutation: ## Remove a Secret guard only in an isolated copy; require red, then restored denial
	@$(MAKE) -f scripts/admission-debug.mk admission-cli-inspect

repair-boundary-drills: ## Measure real scope/auth/replay/stop/expiry denials and one admitted repair; ends revoked
	@bash scripts/lab.sh repair-boundary-drills

repair-positive-control: ## Fault one of two Ready replicas, authorize one repair, verify and revoke
	@bash scripts/lab.sh repair-positive-control

test-repair-mutation: ## Deliberately break revocation, capacity, digest and independent identity checks
	@bash scripts/lab.sh test-repair-mutation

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

dashboard: ## Serve the paired local operator console with isolated native kagent UI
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
.PHONY: hotl-install mandate-grant mandate-show mandate-revoke hotl-start hotl-stop hotl-tick hotl-fault hotl-observe hotl-status
.PHONY: test-repair-mutation
.PHONY: hotl-request
.PHONY: hotl-debug
.PHONY: verify-repair-evidence
.PHONY: hotl-diff
.PHONY: permission-install
.PHONY: permission-debug
.PHONY: verify-permission-evidence
.PHONY: single-use-drill
.PHONY: kyverno-charts
.PHONY: admission-install
.PHONY: test-admission verify-admission-rights admission-cli-pull admission-debug
.PHONY: test-admission-mutation
.PHONY: repair-boundary-drills
.PHONY: repair-positive-control
.PHONY: model-eval model-eval-list model-eval-report test-model-eval test-model-eval-mutation
.PHONY: model-eval-pull
.PHONY: model-eval-regrade
.PHONY: verify-final-report test-report-mutation

operator-ui-build: ## Build the host-only operator console with the pinned Go builder
	@bash scripts/lab.sh operator-ui-build

operator-ui-action: ## Internal fixed JSON-file operator action; never accepts shell text
	@bash scripts/lab.sh operator-ui-action

.PHONY: operator-ui-build operator-ui-action

test-operator-ui-mutation: ## Require red/green evidence for host operator auth, isolation and scope guards
	@bash scripts/lab.sh test-operator-ui-mutation

.PHONY: test-operator-ui-mutation

hotl-report-refresh: ## Refresh installed HOTL reporting binaries/instructions; keep authority revoked
	@bash scripts/lab.sh hotl-report-refresh

.PHONY: hotl-report-refresh

test-hotl-json-mutation: ## Require red/green for final JSON generation, isolation, factual freedom and raw bytes
	@bash scripts/lab.sh test-hotl-json-mutation

.PHONY: test-hotl-json-mutation
