# Everyday commands for the local demo. Research runbooks use the included targets.
.DEFAULT_GOAL := help

.PHONY: help local-install local-resume local-open local-pause local-verify local-test
help:
	@awk 'BEGIN {FS = ": ## "} /^[a-z-]+: ## / {printf "%-16s %s\n", $$1, $$2}' Makefile

local-install: ## Install the lab for the first time
	@bash scripts/lab.sh local-install

local-resume: ## Start the lab and console
	@bash scripts/lab.sh local-resume

local-open: ## Open the console in the default browser
	@bash scripts/lab.sh local-open

local-pause: ## Pause the lab and keep its state
	@bash scripts/lab.sh local-pause

local-verify: ## Check lab readiness without changes
	@bash scripts/lab.sh local-verify

local-test: ## Run local regression checks
	@$(MAKE) lint test-local-workflow test-local-workflow-mutation test test-executor
	@bash tests/operator-hitl.sh

include scripts/lab-research.mk
