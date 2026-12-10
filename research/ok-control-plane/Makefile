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
GO_DIRS := cmd internal spec /kagent-hitl-hotl-lab/executor/operatorui
# The lab executor is the parity baseline (Step 4): its fixture is mounted read-only.
LAB_PARITY := $(CURDIR)/../kagent-hitl-hotl-lab/executor/testdata/policy-parity.json
REPAIR_FIXTURE := $(CURDIR)/../kagent-hitl-hotl-lab/tests/fixtures/repair-ledger-verified.json
LAB_EXECUTOR := $(CURDIR)/../kagent-hitl-hotl-lab/executor
MOUNTS := -v "$(CURDIR):/src" -v "$(LAB_EXECUTOR):/kagent-hitl-hotl-lab/executor" -v "$(RUNTIME)/gomodcache:/go/pkg/mod" -v "$(RUNTIME)/gocache:/root/.cache/go-build" \
	-v "$(LAB_PARITY):/parity/policy-parity.json:ro" -e OK_LAB_PARITY_FIXTURE=/parity/policy-parity.json \
	-v "$(REPAIR_FIXTURE):/parity/repair-ledger-verified.json:ro" -e OK_LAB_REPAIR_FIXTURE=/parity/repair-ledger-verified.json -w /src
OFFLINE_RUN := docker run --rm --network none -e GOTOOLCHAIN=local -e GOFLAGS=-mod=mod -e GOPROXY=off -e GOSUMDB=off $(MOUNTS)
OFFLINE := $(OFFLINE_RUN) $(GO_BUILD_IMAGE)
ONLINE := docker run --rm -e GOTOOLCHAIN=local -e GOFLAGS=-mod=mod $(MOUNTS) $(GO_BUILD_IMAGE)

# envtest (Step 7): a real kube-apiserver and etcd for internal/kube, matching
# the lab's kind node (v1.34). sha512 values are the ones published in
# kubernetes-sigs/controller-tools envtest-releases.yaml.
ENVTEST_K8S := 1.34.1
ENVTEST_ARCH := $(if $(filter arm64 aarch64,$(shell uname -m)),arm64,amd64)
ENVTEST_SHA512_arm64 := bf13d2456183e66d084e28e1c9eed6a408fb77a06d8d1fd0461a7d9bc0c90b63d29ea67870b28f80d1f992acb026007d6f43987753c859c81d6a78bc1ca2c903
ENVTEST_SHA512_amd64 := c5e7c237ae18a8c65d0df1214b864ecd19aa9ff4f1383dbd477c202546d778c0f74efe15750ec38f57d8de26ba17cd62f404446cdd3c975399a5d4589de35cdd
ENVTEST_DIR := $(RUNTIME)/envtest/$(ENVTEST_K8S)-linux-$(ENVTEST_ARCH)
ENVTEST_RUN := $(OFFLINE_RUN) -v "$(ENVTEST_DIR):/envtest:ro" -e KUBEBUILDER_ASSETS=/envtest $(GO_BUILD_IMAGE)

.PHONY: help deps envtest-assets fmt fmt-check vet test envtest build verify store-check spec-lint mutation image console
help:
	@awk 'BEGIN {FS = ": ## "} /^[a-z-]+: ## / {printf "%-12s %s\n", $$1, $$2}' Makefile

$(RUNTIME):
	@mkdir -p "$(RUNTIME)/gomodcache" "$(RUNTIME)/gocache"

deps: envtest-assets | $(RUNTIME) ## NETWORK: resolve and pin modules into go.sum and the local module cache
	@$(ONLINE) sh -ec 'go mod tidy && go mod download all && go mod verify'

envtest-assets: | $(RUNTIME) ## NETWORK: download the pinned envtest kube-apiserver and etcd (sha512-checked)
	@bash tests/envtest-assets.sh "$(ENVTEST_K8S)" "$(ENVTEST_ARCH)" "$(ENVTEST_SHA512_$(ENVTEST_ARCH))" "$(ENVTEST_DIR)"

fmt: | $(RUNTIME) ## Format Go sources
	@$(OFFLINE) gofmt -w $(GO_DIRS)

fmt-check: | $(RUNTIME) ## Fail on unformatted Go sources
	@out="$$($(OFFLINE) gofmt -l $(GO_DIRS))" || exit $$?; if [ -n "$$out" ]; then echo "unformatted: $$out"; exit 1; fi

vet: | $(RUNTIME) ## go vet, offline (including the envtest-tagged files)
	@$(OFFLINE) sh -ec 'go vet ./... && go vet -tags envtest ./internal/kube/'

test: | $(RUNTIME) ## Unit and contract tests, offline
	@$(OFFLINE) go test -count=1 ./...

envtest: | $(RUNTIME) ## internal/kube against a real kube-apiserver and etcd (RBAC on), offline
	@test -x "$(ENVTEST_DIR)/kube-apiserver" || { echo "envtest binaries missing in $(ENVTEST_DIR): run make envtest-assets"; exit 1; }
	@$(ENVTEST_RUN) go test -tags envtest -count=1 ./internal/kube/

build: | $(RUNTIME) ## Build binaries, offline
	@$(OFFLINE) go build -trimpath -o /dev/null ./...

IMAGE ?= ok-control-plane:lab
console: | $(RUNTIME) ## Build the native lab console for an explicit host OS and architecture
	@$(OFFLINE) sh -ec 'CGO_ENABLED=0 GOOS="$(HOST_GOOS)" GOARCH="$(HOST_GOARCH)" go build -trimpath -o .runtime/bin/operator-ui ./cmd/lab-console'

image: | $(RUNTIME) ## Build the lab image: a static binary in scratch, offline (Step 9a)
	@$(OFFLINE) sh -ec 'CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o .runtime/bin/ok-control-plane ./cmd/ok-control-plane'
	@docker build --network none -q -t "$(IMAGE)" -f Dockerfile .runtime/bin

mutation: | $(RUNTIME) ## Break each policy/JCS/store/engine/kube guard once; every mutant must fail the tests, offline
	@$(OFFLINE) sh tests/go-mutations.sh

store-check: ## Ledger schema guards and their mutation test (needs sqlite3)
	@bash spec/store/smoke-test.sh | tail -1
	@bash spec/store/mutation-test.sh

spec-lint: ## Lint the YAML contract artifacts (needs yamllint)
	@yamllint -d '{extends: default, rules: {document-start: disable, line-length: disable}}' spec/api.openapi.yaml spec/examples/*.yaml

verify: fmt-check vet test envtest build mutation store-check spec-lint ## Everything above, offline: the module's gate
	@echo "verify: PASS"
