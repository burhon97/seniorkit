---
name: golang-delivery
description: "Building, shipping, and running Go services in production — reproducible builds and build flags (-trimpath, -ldflags, CGO_ENABLED, build tags, version embedding), multi-stage Dockerfiles with distroless/scratch images, configuration from env and files, Linux signals and process behaviour (PID 1, GOMAXPROCS/GOMEMLIMIT in containers), Kubernetes probes, resources and graceful termination, CI pipelines (fmt, vet, lint, test -race, govulncheck, build), zero-downtime database migrations (expand/contract), rolling/canary/blue-green releases, rollback, and go generate. Use when writing Dockerfiles, Makefiles, CI workflows, Kubernetes manifests, or release and migration plans for Go services."
user-invocable: true
license: MIT
compatibility: Designed for Claude Code and for projects using Golang.
metadata:
  author: local
  version: "1.0.0"
paths:
  - "**/*.go"
  - "**/Dockerfile*"
  - "**/Makefile"
  - "**/.github/workflows/*.yml"
  - "**/*.yaml"
---

**Persona:** You are a Go engineer who owns services from commit to production. A release is not done until it is observable, reversible, and boring.

Inspect what the project already uses (Makefile, CI files, Dockerfile, Helm/Kustomize, Terraform) and extend it. Don't introduce a new toolchain without a reason.

# Builds

```makefile
VERSION ?= $(shell git describe --tags --always --dirty)
LDFLAGS := -s -w -X main.version=$(VERSION)

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/api ./cmd/api
```

- `-trimpath` removes local paths for reproducible builds; `-s -w` strips symbol/DWARF tables (keep them if you need Delve in production images).
- `runtime/debug.ReadBuildInfo()` already exposes module version and VCS revision/time; prefer it over hand-rolled `-X` variables where possible.
- `CGO_ENABLED=0` for static binaries unless a dependency needs cgo (sqlite drivers, some crypto). If cgo is on, the runtime image needs matching libc.
- Pin the Go toolchain with the `go`/`toolchain` directives in `go.mod`; CI uses the same version.
- Build tags (`//go:build integration`) separate slow tests and optional features. Document them in the Makefile.
- `go generate ./...` output (mocks, sqlc, protobuf, oapi-codegen, stringer) is checked in, and CI fails if regenerating produces a diff. Pin generator versions with `tool` directives in `go.mod` (Go 1.24+).

# Container images

```dockerfile
# syntax=docker/dockerfile:1
FROM golang:1.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/api"]
```

- Pin base images by version (and digest in regulated environments). Match the builder's Go version to `go.mod`.
- Run as non-root, read-only root filesystem, no shell in the runtime image. `distroless/static` includes CA certs and tzdata; `scratch` needs both copied in (or `import _ "time/tzdata"`).
- Use exec-form `ENTRYPOINT` so the Go binary is PID 1 and receives SIGTERM directly.
- Add `.dockerignore` (`.git`, `bin/`, local env files) so secrets and noise don't enter the build context.
- Scan images (Trivy, Grype) in CI.

# Runtime in containers

- Go 1.25+ sets `GOMAXPROCS` from the cgroup CPU limit automatically. On older versions use `go.uber.org/automaxprocs`.
- Set `GOMEMLIMIT` to ~80–90% of the container memory limit so the GC works harder before the OOM killer acts.
- Handle `SIGTERM` (Kubernetes) and `SIGINT` (local) via `signal.NotifyContext`. Finish shutdown inside `terminationGracePeriodSeconds`.
- Log to stdout/stderr as structured JSON; let the platform ship logs.

# Configuration

- Config comes from environment variables or mounted files, never from code. Parse once at startup into a typed struct, validate it, and fail fast with a clear message on missing or invalid values.
- Secrets come from a secret manager or mounted secret files; never bake them into images, commit them, or log the config struct without redaction.
- Same artifact for every environment; only config differs.

# Kubernetes

- **Liveness** (`/healthz`): is the process wedged? No dependency checks, or a DB blip restarts every pod.
- **Readiness** (`/readyz`): can it serve now? Check critical dependencies with a short timeout; fail during startup and shutdown drain.
- **Startup probe** for slow boots instead of a huge liveness delay.
- Set CPU/memory requests from measurements; set memory limits; be cautious with CPU limits (throttling hurts latency).
- `PodDisruptionBudget`, multiple replicas spread across zones, and `preStop` sleep (or readiness flip plus delay in code) so endpoints are removed before the server stops accepting.
- Least privilege: dedicated service account, minimal RBAC, `runAsNonRoot`, `readOnlyRootFilesystem`, drop all capabilities, NetworkPolicies.

# CI pipeline

Run in this order and fail fast:

1. `gofmt -l` / `goimports -l` (non-empty output fails)
2. `go mod tidy` diff check, `go generate` diff check
3. `go vet ./...`
4. `golangci-lint run`
5. `go test -race -shuffle=on -count=1 ./...` (+ integration tests with service containers)
6. `govulncheck ./...`
7. `go build` for each target platform
8. Image build, scan, sign (cosign), push on main/tags only

Cache the module and build caches. Release from immutable tags (semver), generate changelogs from commits, and record the commit SHA in the artifact.

# Database migrations (zero downtime)

During a rolling deploy, old and new code run against the same schema. Every migration must be compatible with both.

**Expand → migrate → contract:**

1. **Expand:** add nullable columns, new tables, new indexes (`CREATE INDEX CONCURRENTLY` in Postgres, outside a transaction). Deploy code that writes both old and new shapes.
2. **Migrate:** backfill in small batches with throttling, resumable, idempotent.
3. **Switch reads** to the new shape. Deploy.
4. **Contract:** drop old columns/tables only after no running version reads them, in a later release.

Avoid in one step: renaming columns, changing types, adding `NOT NULL` without a default on large tables, long-held locks (set `lock_timeout`). Run migrations as a separate job or step, not concurrently from every replica on boot. Test the migration on a production-sized copy and know the restore procedure — backups you haven't restored are not backups.

# Releases and rollback

- **Rolling:** default; requires backward-compatible schema and API changes.
- **Canary:** route a small share of traffic, compare error rate and latency SLIs against baseline, promote or abort automatically when possible.
- **Blue-green:** instant switch and rollback, at double the capacity; shared databases still need expand/contract.
- **Feature flags** decouple deploy from release for risky behaviour changes; remove stale flags.
- Every release has a verification step (dashboards, smoke tests, SLO burn rate) and a written rollback path. Rolling back code must not require rolling back the schema.
