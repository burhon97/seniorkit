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
dev: ## Start the full local stack (postgres, migrations, backend, frontend)
	docker compose up --build -d
	@echo "backend:  http://localhost:8080/healthz"
	@echo "frontend: http://localhost:5173"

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

.PHONY: build
build: build-cli build-backend build-frontend ## Build all artifacts

.PHONY: build-cli
build-cli: ## Static seniorkit binary into bin/
	cd cli && CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o ../bin/seniorkit ./cmd/seniorkit

.PHONY: build-backend
build-backend: ## Backend API binary into bin/
	cd backend && CGO_ENABLED=0 go build -trimpath -o ../bin/api ./cmd/api

.PHONY: build-frontend
build-frontend: ## Production frontend bundle
	cd frontend && pnpm build

.PHONY: vuln
vuln: ## govulncheck + pnpm audit
	@set -e; for m in $(GO_MODULES); do echo "==> govulncheck $$m"; (cd $$m && govulncheck ./...); done
	cd frontend && pnpm audit --audit-level=high

.PHONY: migrate
migrate: ## Apply migrations to $$DATABASE_URL (local Go toolchain)
	cd backend && go run ./cmd/migrate up
