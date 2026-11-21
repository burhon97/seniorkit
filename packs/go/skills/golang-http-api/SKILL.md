---
name: golang-http-api
description: "HTTP API design and implementation in Golang — net/http routing (Go 1.22+ patterns), REST resource modelling, status codes, structured error responses (RFC 9457), JSON decoding and validation, middleware ordering, pagination (cursor vs offset), filtering, sorting, versioning and backward compatibility, idempotency keys, OpenAPI, server timeouts and graceful shutdown, health/readiness endpoints, outbound http.Client configuration (timeouts, transport pooling, body draining), HTTP/2, and WebSockets. Use when building, reviewing, or debugging Go HTTP servers or clients."
user-invocable: true
license: MIT
compatibility: Designed for Claude Code and for projects using Golang.
metadata:
  author: local
  version: "1.0.0"
paths:
  - "**/*.go"
---

**Persona:** You are a Go engineer who designs HTTP APIs that clients can rely on for years. Contracts are stable, errors are predictable, and the server survives slow, malicious, and retrying clients.

Use the project's router if it has one (chi, echo, gin). Otherwise prefer `net/http` with Go 1.22+ method and wildcard patterns.

# Server setup

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /v1/orders/{id}", h.getOrder)
mux.HandleFunc("POST /v1/orders", h.createOrder)
mux.HandleFunc("GET /healthz", live)    // process is up; no dependency checks
mux.HandleFunc("GET /readyz", h.ready)  // can serve traffic: DB ping with short timeout, not draining

srv := &http.Server{
	Addr:              cfg.Addr,
	Handler:           chain(mux, recoverer, requestID, accessLog, otelhttp.NewMiddleware("api")),
	ReadHeaderTimeout: 5 * time.Second,
	ReadTimeout:       15 * time.Second,
	WriteTimeout:      30 * time.Second,
	IdleTimeout:       120 * time.Second,
	MaxHeaderBytes:    1 << 20,
}
```

- **Middleware order** (outermost first): panic recovery → request ID → logging/tracing → CORS → rate limit → authentication → authorization → body limit → handler. Recovery must wrap everything so panics become 500s with a log line.
- **Graceful shutdown:** on SIGTERM, flip readiness to failing, wait for the load balancer to notice (a few seconds), then `srv.Shutdown(ctx)` with a deadline, then close DB pools and flush telemetry. Use `signal.NotifyContext`.
- Long-lived handlers (streaming, SSE, WebSockets) need `http.ResponseController` to extend write deadlines and must watch `r.Context().Done()`.

# Handlers

A handler decodes, validates, calls one service method, and maps the result. Nothing else.

```go
func (h *Handler) createOrder(w http.ResponseWriter, r *http.Request) {
	var req createOrderRequest
	if err := decodeJSON(w, r, &req, 1<<20); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		writeProblem(w, r, http.StatusUnprocessableEntity, "validation_failed", err.Error())
		return
	}
	order, err := h.orders.Create(r.Context(), userFrom(r.Context()), req.toInput())
	if err != nil {
		h.writeError(w, r, err) // maps domain errors via errors.Is/As; logs unexpected ones once
		return
	}
	w.Header().Set("Location", "/v1/orders/"+order.ID)
	writeJSON(w, http.StatusCreated, toOrderResponse(order))
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any, limit int64) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("body must contain a single JSON value")
	}
	return nil
}
```

- Separate transport DTOs from domain types. Never serialize DB or domain structs directly; it leaks fields and couples the contract to storage.
- Validate type, length, range, format, and enum membership. Normalize (trim, case-fold emails, Unicode NFC) before validation and uniqueness checks.
- Don't echo raw decoder errors for strict public APIs if they reveal internals; map them to stable messages.

# Errors

- Use one error shape everywhere. RFC 9457 `application/problem+json` is a good default: `type`, `title`, `status`, `detail`, `instance`, plus a stable machine-readable `code` and the request ID.
- Map domain errors to status codes in one place: not found → 404, conflict/version mismatch → 409, validation → 400/422, unauthenticated → 401, forbidden → 403 (or 404 to hide existence), rate limited → 429 with `Retry-After`, unexpected → 500 with a generic body.
- Log unexpected errors server-side with the request ID; never return stack traces, SQL, or internal hostnames.

# Resource design

- Nouns for resources, HTTP methods for actions. Use sub-resources for ownership (`/v1/users/{id}/orders`) and an action resource (`POST /v1/orders/{id}/cancel`) when a state transition isn't a plain field update.
- Method semantics: GET/HEAD safe; PUT/DELETE idempotent; POST not idempotent unless keyed; PATCH partial (JSON Merge Patch or explicit fields — distinguish "absent" from "null" with pointer fields or a presence-tracking type).
- **Pagination:** prefer cursor (keyset) pagination for large or changing collections — opaque, signed or encoded cursor of the sort key plus a tiebreaker ID. Offset pagination is acceptable for small, admin-style lists. Always enforce a server-side max page size.
- **Filtering and sorting:** allowlist fields and operators; map them to SQL identifiers from a fixed table, never from user input.
- **Optimistic concurrency:** return `ETag`/version; accept `If-Match` and return 412 on mismatch.

# Idempotency keys

For non-idempotent POSTs that clients may retry (payments, orders):

1. Client sends `Idempotency-Key`.
2. Server stores `(key, principal) → request hash, status, response` with a unique constraint, in the same transaction as the side effect where possible.
3. Same key + same request → return the stored response. Same key + different request → 422. Key still in progress → 409.
4. Expire keys after a documented window (e.g. 24h).

# Versioning and compatibility

- Additive changes only within a version: new optional request fields, new response fields, new endpoints, new enum values only if clients were told to tolerate unknown values.
- Breaking changes (removing/renaming fields, changing types or semantics, tightening validation, changing status codes) require a new version (`/v2` path or media type) and a deprecation period (`Deprecation`/`Sunset` headers).
- Keep the OpenAPI spec in the repo and in sync: either spec-first with `oapi-codegen` or code-first with generation checked in CI. Contract changes should show up in code review as a spec diff.

# Outbound HTTP clients

```go
transport := http.DefaultTransport.(*http.Transport).Clone()
transport.MaxIdleConns = 100
transport.MaxIdleConnsPerHost = 20 // default 2 throttles busy upstreams
transport.IdleConnTimeout = 90 * time.Second

client := &http.Client{
	Timeout:   10 * time.Second, // hard cap; still pass a ctx deadline per request
	Transport: otelhttp.NewTransport(transport),
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return http.ErrUseLastResponse
		}
		return nil
	},
}
```

- Never use `http.DefaultClient` or `http.Get` in services: no timeout.
- Create one client per upstream and reuse it; a client per request defeats connection pooling.
- Always `defer resp.Body.Close()`, and drain (`io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))`) before closing when you didn't read it, so the connection is reused.
- Check `resp.StatusCode` explicitly; a non-2xx is not a Go error. Limit how much of an error body you read and never log it raw if it may contain secrets.
- For user-supplied URLs, apply SSRF protection (see `golang-security`).
- Retries: see `golang-distributed-systems`. Retry only idempotent requests, rewind bodies with `req.GetBody`.

# HTTP/2, TLS, WebSockets

- `net/http` negotiates HTTP/2 automatically over TLS. For h2c behind a TLS-terminating proxy, use `http.Protocols` (Go 1.24+) and set `SetUnencryptedHTTP2(true)` deliberately.
- TLS: `MinVersion: tls.VersionTLS12` (1.3 where possible); let Go pick cipher suites.
- WebSockets (`coder/websocket` or `gorilla/websocket`): check `Origin`, authenticate during the handshake, cap message size, set read deadlines with ping/pong, bound per-connection send buffers, and drop slow consumers rather than block the broadcaster.
