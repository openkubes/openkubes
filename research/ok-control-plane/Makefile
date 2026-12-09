# Developer/CI targets only. Product binaries never run make or bash (brief rule 3).
#
# Dependency strategy (decision D3): `make deps` is the only target with network
# access. It resolves modules into .runtime/gomodcache and pins them in go.sum.
# Every other target runs in the pinned builder with --network none and
# GOPROXY=off, so a build or test can never fetch code.
SHELL := /bin/bash
.DEFAULT_GOAL := help

GO_BUILD_IMAGE ?= golang:1.27.3-alpine@sha256:fa3d596898d9f126af7c01d14ee7597bab3f39cccf392ef36b69fe77cd681f18
RUNTIME := $(CURDIR)/.runtime
GO_DIRS := cmd internal spec
# The lab executor is the parity baseline (Step 4): its fixture is mounted read-only.
LAB_PARITY := $(CURDIR)/../kagent-hitl-hotl-lab/executor/testdata/policy-parity.json
MOUNTS := -v "$(CURDIR):/src" -v "$(RUNTIME)/gomodcache:/go/pkg/mod" -v "$(RUNTIME)/gocache:/root/.cache/go-build" \
	-v "$(LAB_PARITY):/parity/policy-parity.json:ro" -e OK_LAB_PARITY_FIXTURE=/parity/policy-parity.json -w /src
OFFLINE := docker run --rm --network none -e GOTOOLCHAIN=local -e GOFLAGS=-mod=mod -e GOPROXY=off -e GOSUMDB=off $(MOUNTS) $(GO_BUILD_IMAGE)
ONLINE := docker run --rm -e GOTOOLCHAIN=local -e GOFLAGS=-mod=mod $(MOUNTS) $(GO_BUILD_IMAGE)

.PHONY: help deps fmt fmt-check vet test build verify store-check spec-lint mutation
help:
	@awk 'BEGIN {FS = ": ## "} /^[a-z-]+: ## / {printf "%-12s %s\n", $$1, $$2}' Makefile

$(RUNTIME):
	@mkdir -p "$(RUNTIME)/gomodcache" "$(RUNTIME)/gocache"

deps: | $(RUNTIME) ## NETWORK: resolve and pin modules into go.sum and the local module cache
	@$(ONLINE) sh -ec 'go mod tidy && go mod download all && go mod verify'

fmt: | $(RUNTIME) ## Format Go sources
	@$(OFFLINE) gofmt -w $(GO_DIRS)

fmt-check: | $(RUNTIME) ## Fail on unformatted Go sources
	@out="$$($(OFFLINE) gofmt -l $(GO_DIRS))"; if [ -n "$$out" ]; then echo "unformatted: $$out"; exit 1; fi

vet: | $(RUNTIME) ## go vet, offline
	@$(OFFLINE) go vet ./...

test: | $(RUNTIME) ## Unit and contract tests, offline
	@$(OFFLINE) go test -count=1 ./...

build: | $(RUNTIME) ## Build binaries, offline
	@$(OFFLINE) go build -trimpath -o /dev/null ./...

mutation: | $(RUNTIME) ## Break each policy/JCS/store/engine guard once; every mutant must fail the tests, offline
	@$(OFFLINE) sh tests/go-mutations.sh

store-check: ## Ledger schema guards and their mutation test (needs sqlite3)
	@bash spec/store/smoke-test.sh | tail -1
	@bash spec/store/mutation-test.sh

spec-lint: ## Lint the YAML contract artifacts (needs yamllint)
	@yamllint -d '{extends: default, rules: {document-start: disable, line-length: disable}}' spec/api.openapi.yaml spec/examples/*.yaml

verify: fmt-check vet test build mutation store-check spec-lint ## Everything above, offline: the module's gate
	@echo "verify: PASS"
