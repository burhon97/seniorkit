# SeniorKit monorepo tasks. Run `make help` for the list.
GO_MODULES := cli backend packs
VERSION    ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT     ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE       ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
BUILDINFO  := github.com/burhon97/senior-kit/cli/internal/buildinfo
LDFLAGS    := -s -w -X $(BUILDINFO).Version=$(VERSION) -X $(BUILDINFO).Commit=$(COMMIT) -X $(BUILDINFO).Date=$(DATE)

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show available targets
	@awk 'BEGIN{FS=":.*## "} /^[a-zA-Z_-]+:.*## /{printf "  %-16s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: dev
dev: .env ## Start the full local stack (postgres, migrations, backend, frontend)
	docker compose up --build -d
	@echo "backend:  http://localhost:8080/healthz"
	@echo "frontend: http://localhost:5173"

# First run: copy .env.example and fill JWT_SECRET with a random value.
.env:
	@secret=$$(openssl rand -base64 48 | tr -d '\n'); \
	awk -v s="$$secret" '/^JWT_SECRET=$$/ { print "JWT_SECRET=" s; next } { print }' .env.example > .env
	@echo "created .env with a random JWT_SECRET"

.PHONY: down
down: ## Stop the local stack
	docker compose down

.PHONY: lint
lint: lint-go lint-frontend ## Lint everything

.PHONY: lint-go
lint-go: ## golangci-lint every Go module
	@set -e; for m in $(GO_MODULES); do echo "==> lint $$m"; (cd $$m && golangci-lint run --config ../.golangci.yml ./...); done

.PHONY: lint-frontend
lint-frontend: ## ESLint + steiger + FSD guard check
	cd frontend && pnpm lint && pnpm lint:guards

.PHONY: test
test: test-go test-frontend ## Run all tests

.PHONY: test-go
test-go: ## go test -race every Go module
	@set -e; for m in $(GO_MODULES); do echo "==> test $$m"; (cd $$m && go test -race -count=1 ./...); done

.PHONY: test-frontend
test-frontend: ## Vitest
	cd frontend && pnpm test

SQLC_IMAGE    := sqlc/sqlc:1.30.0
REDOCLY       := npx --yes @redocly/cli@2.72.1

.PHONY: gen
gen: gen-backend ## Regenerate sqlc queries, the OpenAPI server, and the frontend API types
	cd frontend && pnpm gen:api

.PHONY: gen-backend
gen-backend:
	docker run --rm -v "$(CURDIR)/backend":/src -w /src $(SQLC_IMAGE) generate
	cd backend && go tool oapi-codegen -config api/oapi-codegen.yaml api/openapi.yaml

.PHONY: gen-check
gen-check: gen-backend ## Fail if generated backend code is out of date (CI's frontend job checks the API types)
	docker run --rm -v "$(CURDIR)/backend":/src -w /src $(SQLC_IMAGE) vet
	git diff --exit-code -- backend/internal/repository/db backend/internal/apigen

.PHONY: lint-api
lint-api: ## Lint the OpenAPI spec
	cd backend && $(REDOCLY) lint api/openapi.yaml

.PHONY: test-integration
test-integration: ## Backend integration tests against Postgres in Docker (testcontainers)
	cd backend && go test -tags=integration -count=1 -coverpkg=./internal/service/... ./test/integration/...

.PHONY: build
build: build-cli build-backend build-frontend ## Build all artifacts

.PHONY: build-cli
build-cli: ## Static seniorkit binary into bin/
	cd cli && CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o ../bin/seniorkit ./cmd/seniorkit

.PHONY: build-backend
build-backend: ## Backend API binary into bin/
	cd backend && CGO_ENABLED=0 go build -trimpath -o ../bin/api ./cmd/api

.PHONY: build-frontend
build-frontend: ## Production frontend bundle, checked against the size budget
	cd frontend && pnpm build && pnpm check:dist

FUZZTIME ?= 10m
FUZZ_TARGETS := cli/internal/merge:FuzzMerge cli/internal/settings:FuzzMerge cli/internal/model:FuzzCompile \
	cli/internal/pack:FuzzLoad cli/internal/hook:FuzzParseInput cli/internal/hook:FuzzParseCommit \
	backend/internal/reportschema:FuzzValidate

.PHONY: fuzz
fuzz: ## Fuzz every parser for FUZZTIME each (default 10m)
	@set -e; for t in $(FUZZ_TARGETS); do pkg=$${t%%:*}; fn=$${t##*:}; mod=$${pkg%%/*}; \
		echo "==> $$fn ($$pkg)"; (cd $$mod && go test ./$${pkg#*/} -run '^$$' -fuzz "^$$fn\$$" -fuzztime $(FUZZTIME)); done

GORELEASER := docker run --rm -v "$(CURDIR)":/src -w /src goreleaser/goreleaser:v2.18.3

.PHONY: release-dry
release-dry: ## Build every release archive into dist/ without signing or publishing
	$(GORELEASER) check
	$(GORELEASER) release --snapshot --clean --skip=sign,sbom,publish

.PHONY: beta
beta: ## Build private tester bundles into dist/beta/ (publishes nothing)
	./scripts/beta.sh

.PHONY: vuln
vuln: ## govulncheck + pnpm audit
	@set -e; for m in $(GO_MODULES); do echo "==> govulncheck $$m"; (cd $$m && govulncheck ./...); done
	cd frontend && pnpm audit --audit-level=high

.PHONY: migrate
migrate: ## Apply migrations to $$DATABASE_URL (local Go toolchain)
	cd backend && go run ./cmd/migrate up

.PHONY: verify-mvp
verify-mvp: build-cli ## Check the success criteria (SC1-SC8, SC11, SC14, SC15, SC17-SC33) against every fixture
	cd cli && go run ./test/verifymvp -bin ../bin/seniorkit -fixtures ../testdata/fixtures -cli .
