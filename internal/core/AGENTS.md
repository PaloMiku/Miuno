# Core domain and use-case rules

Read the [repository guide](../../AGENTS.md). `internal/core` owns domain behavior and use cases by package. Core may depend on database and sqlc packages, configuration, and leaf I/O packages. Keep `internal/server` out of core dependencies. Return typed domain results and errors so the transport owns HTTP status, serialization, and protocol error mapping.

- Assemble the runtime service graph in [`internal/app`](../app/) and pass the dependencies into their consumers. Reuse existing service instances. Keep handlers free of service construction and avoid nested service graphs in core. Review architecture inventory changes against [`internal/app/architecture_test.go`](../app/architecture_test.go). [`wiring_test.go`](wiring_test.go) checks constructor query wiring.
- Keep business writes and related counters in the same transaction. Perform best-effort effects after commit and preserve success once the write commits. Use the existing persistent queue or outbox for effects that must be retried. Keep external network I/O outside the transaction.
- Keep request I/O on the request context. Give asynchronous work a clear owner, a bounded context, idempotency where jobs may be retried, and observable failure handling. Synchronize shared mutable state and define its lifecycle.
- Put new business queries in [`sql/`](../../sql/) and follow the [SQL guide](../../sql/AGENTS.md) for generated code and schema changes.

Run `go test` on the affected core packages from the repository root when execution is in scope. For changes to delivery, queueing, authentication, or persistence, also cover the affected caller and dependency paths. Exercise persisted behavior with the applicable `dbtest` tests against a disposable PostgreSQL server.
