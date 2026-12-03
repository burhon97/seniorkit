# SeniorKit tasks. Run `make help` for the list.
GO_MODULES := cli packs
VERSION    ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT     ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE       ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
BUILDINFO  := github.com/burhon97/senior-kit/cli/internal/buildinfo
LDFLAGS    := -s -w -X $(BUILDINFO).Version=$(VERSION) -X $(BUILDINFO).Commit=$(COMMIT) -X $(BUILDINFO).Date=$(DATE)

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show available targets
	@awk 'BEGIN{FS=":.*## "} /^[a-zA-Z_-]+:.*## /{printf "  %-16s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: lint
lint: lint-go ## Lint everything

.PHONY: lint-go
lint-go: ## golangci-lint every Go module
	@set -e; for m in $(GO_MODULES); do echo "==> lint $$m"; (cd $$m && golangci-lint run --config ../.golangci.yml ./...); done

.PHONY: test
test: test-go ## Run all tests

.PHONY: test-go
test-go: ## go test -race every Go module
	@set -e; for m in $(GO_MODULES); do echo "==> test $$m"; (cd $$m && go test -race -count=1 ./...); done

.PHONY: build
build: build-cli ## Build all artifacts

.PHONY: build-cli
build-cli: ## Static seniorkit binary into bin/
	cd cli && CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o ../bin/seniorkit ./cmd/seniorkit

FUZZTIME ?= 10m
FUZZ_TARGETS := cli/internal/merge:FuzzMerge cli/internal/settings:FuzzMerge cli/internal/model:FuzzCompile \
	cli/internal/pack:FuzzLoad cli/internal/hook:FuzzParseInput cli/internal/hook:FuzzParseCommit

.PHONY: fuzz
fuzz: ## Fuzz every parser for FUZZTIME each (default 10m)
	@set -e; for t in $(FUZZ_TARGETS); do pkg=$${t%%:*}; fn=$${t##*:}; mod=$${pkg%%/*}; \
		echo "==> $$fn ($$pkg)"; (cd $$mod && go test ./$${pkg#*/} -run '^$$' -fuzz "^$$fn\$$" -fuzztime $(FUZZTIME)); done

GORELEASER := docker run --rm -v "$(CURDIR)":/src -w /src goreleaser/goreleaser:v2.18.3

.PHONY: release-dry
release-dry: ## Build every release archive into dist/ without signing or publishing
	$(GORELEASER) check
	$(GORELEASER) release --snapshot --clean --skip=sign,sbom,publish

.PHONY: vuln
vuln: ## govulncheck every Go module
	@set -e; for m in $(GO_MODULES); do echo "==> govulncheck $$m"; (cd $$m && govulncheck ./...); done

.PHONY: verify-mvp
verify-mvp: build-cli ## Check the success criteria (SC1-SC8, SC11, SC14, SC15, SC17-SC33) against every fixture
	cd cli && go run ./test/verifymvp -bin ../bin/seniorkit -fixtures ../testdata/fixtures -cli .
