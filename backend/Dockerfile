# syntax=docker/dockerfile:1
# Build context: repository root (compose passes `context: .`).

FROM golang:1.27.4-alpine AS build
WORKDIR /src/backend
ENV CGO_ENABLED=0 GOFLAGS=-trimpath GOWORK=off
# The pack registry embeds ../packs (replace directive in go.mod).
COPY packs/ /src/packs/
COPY backend/go.mod backend/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY backend/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-s -w" -o /out/api ./cmd/api && \
    go build -ldflags="-s -w" -o /out/migrate ./cmd/migrate

# One-shot migration job (migrations are embedded in the binary).
FROM gcr.io/distroless/static-debian12:nonroot AS migrate
COPY --from=build /out/migrate /usr/local/bin/migrate
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/migrate"]
CMD ["up"]

FROM gcr.io/distroless/static-debian12:nonroot AS api
COPY --from=build /out/api /usr/local/bin/api
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/api"]
