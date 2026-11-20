---
name: design-decisions
description: Make architecture, data, dependency, and production-readiness decisions proportional to the real problem in any stack - choosing structure and boundaries, adding a library, designing a data model or migration, and handling failures, retries, idempotency, and observability. Use when a change adds a module, service, dependency, table, queue, external call, or public API, or when choosing a stack or architecture.
---

# Design decisions

Choose the simplest design that meets the real requirements and the constraints you can already see. Prefer what the codebase already does. A new pattern needs a problem the current one cannot solve.

## Structure

- **Default:** one deployable, organized by feature or domain (a modular monolith), with business rules kept apart from I/O, transport, and UI. It fits most products and teams.
- **Separate services** only for a real need: independent scaling, a different runtime, a separate team, or isolation of risk. Each split adds network failures, versioning, and operations.
- **Layers, ports, and adapters** pay off where there are several real implementations or heavy business rules. Do not add them to a thin create-read-update-delete app.
- **Events and queues** for slow, retryable, or fan-out work, not to call the next function.
- Keep dependencies pointing inward: business code does not import the web framework, the ORM's session, or the UI.

## Dependencies

Before adding one: can the standard library or an existing dependency do it in a few lines? If not, choose one that is maintained, widely used for this purpose, license-compatible, free of known vulnerabilities, and right-sized. Pin it through the lock file. Say why in the report.

## Data

- Model the business invariants in the database where it can enforce them: keys, `NOT NULL`, unique and foreign-key constraints, checks. Application checks alone race.
- Pick the store for the access pattern: relational by default; a document or key-value store for a clear reason; a cache only with an invalidation plan.
- Migrations run on live data: add before removing (expand, then contract), backfill in batches, never edit a migration that already ran, and say when one destroys data.
- Wrap multi-step writes that must succeed together in one transaction, and keep external calls out of it.
- Index the columns that queries filter, join, and sort on. Watch for N+1 queries behind an ORM: the ORM does not remove the need to know the SQL it runs.

## Failure handling (anything over a network or another process)

- **Timeouts** on every external call. A call without one can hang forever.
- **Retries** only for transient errors, with backoff, jitter, and a cap, and only for idempotent operations.
- **Idempotency:** a request or message processed twice must not charge, send, or create twice. Use an idempotency key or a unique constraint.
- **Partial failure:** decide what state is left when step 2 of 3 fails, and make it recoverable.
- **Concurrency:** two users or workers acting at once; use the database's locking or conditional updates, not read-then-write.

## Production readiness (proportional to the stakes)

Structured logs with a request or correlation id and no secrets or personal data; errors reported with context; a health check; config and secrets from the environment, validated at startup; graceful shutdown that finishes in-flight work; limits on request size, pagination, and rates for public endpoints.

## Public interfaces

APIs, events, CLIs, and file formats other code depends on: version them or keep them backward compatible, validate every input, return errors that callers can act on without leaking internals, and document the change.

## Record the decision

For a choice that is hard to reverse (a datastore, a framework, a service split, a public contract), write two or three lines in the report or an ADR if the project keeps them: the options, the choice, and why.
