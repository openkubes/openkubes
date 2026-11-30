SHELL := /bin/bash
.DEFAULT_GOAL := help
.NOTPARALLEL:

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
	@bash -n scripts/lab.sh
	@yamllint -d '{extends: default, rules: {document-start: disable, line-length: disable}}' manifests/*.yaml

test: ## Run isolated lifecycle safety tests without a real cluster
	@bash tests/safety.sh

test-mutation: ## Prove safety tests fail when the cleanup guard is deliberately broken
	@bash tests/safety.sh --mutation

.PHONY: help preflight configure model-pull charts upstream-source up install upgrade verify fixtures invoke-inspector diff debug dashboard clean lint test test-mutation
