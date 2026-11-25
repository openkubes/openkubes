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

.PHONY: help preflight configure model-pull
