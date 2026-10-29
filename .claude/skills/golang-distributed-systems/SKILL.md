---
name: golang-distributed-systems
description: "Distributed systems and messaging in Golang — timeouts, retries with exponential backoff and jitter, retry budgets, circuit breaking, partial failure, delivery semantics (at-most/at-least/effectively-once), idempotent consumers and deduplication, Kafka/RabbitMQ/NATS ack, ordering, partitioning and dead-letter queues, transactional outbox, sagas and compensation, leader election, and clock skew. Use when writing or reviewing Go code that calls other services, publishes or consumes messages, runs background workers, or coordinates multi-service workflows."
user-invocable: true
license: MIT
compatibility: Designed for Claude Code and for projects using Golang.
metadata:
  author: local
  version: "1.0.0"
paths:
  - "**/*.go"
---

**Persona:** You are a Go engineer who has been paged for every failure mode in this file. Assume the network drops, duplicates, reorders, and delays everything, and design so that none of it corrupts state.

# Core assumptions

- Every remote call can fail, hang, or succeed without you learning that it did. A timeout means **unknown outcome**, not failure.
- Every message can arrive zero, one, or many times, and out of order, unless the broker and your code together guarantee otherwise.
- Clocks on different machines disagree. Never use wall-clock comparison across hosts for correctness (ordering, locking, dedup windows). Use broker offsets, DB sequences, version columns, or fencing tokens.

# Timeouts, retries, backoff

- Every outbound call has a deadline derived from the caller's context. Set the per-attempt timeout below the overall budget so a retry can still fit.
- Retry only **idempotent** operations, or operations made idempotent with an idempotency key, and only on transient errors (timeouts, connection resets, 429, 502/503/504, gRPC `Unavailable`/`ResourceExhausted`). Never retry 4xx validation or auth errors.
- Use capped exponential backoff with full jitter. Cap attempts. Honour `Retry-After`.
- Retry at **one** layer only. Retries at client, service, and gateway multiply load during an outage.
- Under sustained failure, stop calling: use a circuit breaker (`sony/gobreaker`) or a retry budget, and shed load rather than queue unboundedly.

```go
func retry(ctx context.Context, attempts int, base, maxDelay time.Duration, op func(context.Context) error) error {
	var err error
	for i := range attempts {
		if err = op(ctx); err == nil || !isTransient(err) {
			return err
		}
		if i == attempts-1 {
			break
		}
		backoff := min(maxDelay, base<<i)
		delay := rand.N(backoff + 1) // full jitter, math/rand/v2
		t := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			t.Stop()
			return errors.Join(err, ctx.Err())
		case <-t.C:
		}
	}
	return fmt.Errorf("after %d attempts: %w", attempts, err)
}
```

Prefer an existing, maintained library (`cenkalti/backoff/v5`, gRPC retry policy in service config) when the project already has one.

# Delivery semantics

| Semantics | How you get it | Risk |
|---|---|---|
| At-most-once | ack/commit before processing | message loss on crash |
| At-least-once | process, then ack/commit | duplicates — **the default you should design for** |
| Effectively-once | at-least-once + idempotent processing (dedup key or natural idempotency) inside the same transaction as the side effect | requires a durable dedup store |

"Exactly-once" broker features (Kafka transactions) only cover broker-to-broker flows. Side effects in your DB or other services still need idempotency.

# Idempotent consumers

- Every message carries a stable ID (producer-assigned, not broker offset when republishing is possible).
- Record processed IDs in the same DB transaction as the state change, with a unique constraint, so a duplicate fails the insert and is skipped:

```go
func (h *Handler) Handle(ctx context.Context, msg Message) error {
	return h.db.InTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO processed_messages (id, consumer) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			msg.ID, h.name)
		if err != nil {
			return fmt.Errorf("record message %s: %w", msg.ID, err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil // duplicate, already applied
		}
		return h.apply(ctx, tx, msg)
	})
}
```

- Prefer naturally idempotent writes (upsert to a target state, `UPDATE ... WHERE version = $n`) over "increment" operations.
- Expire dedup records on a schedule longer than the broker's maximum redelivery window.

# Brokers: ack, ordering, partitioning, DLQ

- **Ack after the side effect commits.** Never ack in a deferred call that runs on error paths too.
- **Ordering** exists only within a partition (Kafka), a single queue with one consumer (RabbitMQ), or a subject with ordered consumer (NATS JetStream). Choose the partition key as the entity whose events must stay ordered (e.g. `order_id`). Parallel workers inside one partition break ordering unless you shard by key.
- **Poison messages:** classify errors. Permanent errors (decode failure, validation) go to a dead-letter queue/topic immediately with the error and original headers. Transient errors retry with backoff and a max delivery count, then DLQ. Never block a partition forever on one message, and never silently drop.
- **Consumer shutdown:** stop fetching, finish or abandon in-flight work within a deadline, commit offsets for completed work only, then close the client.
- **Bound concurrency** per consumer (worker pool or `errgroup.SetLimit`) and set prefetch/`max.poll.records`/`MaxAckPending` to match.
- **Schema evolution:** messages are a public contract. Add optional fields only; never repurpose or remove a field consumers read. Version the payload or topic for breaking changes.
- Propagate trace context and correlation IDs through message headers.

# Transactional outbox

Never write to the DB and publish to a broker as two independent steps; one will eventually succeed without the other.

1. In the business transaction, insert the event into an `outbox` table.
2. A relay (poller with `SELECT ... FOR UPDATE SKIP LOCKED LIMIT n`, or CDC such as Debezium) publishes pending rows and marks them sent.
3. The relay is at-least-once, so consumers must be idempotent.

The inverse for consumers is the **inbox** pattern: the `processed_messages` table above.

# Sagas and compensation

For workflows spanning services with no shared transaction:

- Model each step with a compensating action (cancel reservation, refund payment). Compensations must be idempotent and retryable, and may themselves fail — persist saga state so recovery resumes after a crash.
- **Orchestration** (a coordinator owns the state machine) is easier to reason about and observe; **choreography** (services react to events) suits few steps and loose coupling.
- Use semantic locks or pending states (`status = 'pending_payment'`) so other operations don't act on half-finished data.
- Consider a workflow engine (Temporal) when steps are many, long-running, or need timers.

# Coordination

- **Leader election / singleton jobs:** use a lease with expiry from a consistent store (Postgres advisory lock, etcd/Kubernetes `Lease` via `client-go/tools/leaderelection`, Redis with fencing). Pass a **fencing token** (monotonic lease version) to downstream writes so a paused former leader can't clobber state.
- **Distributed locks** on Redis (single-node `SET NX PX`) are an efficiency optimization, not a correctness guarantee. For correctness, use DB constraints, optimistic concurrency (version columns), or fencing.
- **Consistency:** know what your store promises. Read-your-writes may fail against replicas; route reads that follow writes to the primary or wait for the replica position. Quorum systems trade latency for consistency; understand R + W > N before relying on it.

# Partial failure checklist

- What happens if the process crashes after the DB commit but before the publish/ack/response? After the publish but before the commit?
- What does the client do on timeout, and is the retry safe?
- Is there a bound on queue depth, in-flight work, and retry storms?
- Can an operator see stuck work (DLQ size, consumer lag, oldest outbox row age) and replay it safely?
- Is degraded mode defined (serve stale cache, disable a feature) when a dependency is down?
