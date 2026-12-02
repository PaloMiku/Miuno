# Server and protocol boundaries

Read the [repository guide](../../AGENTS.md). `internal/server` adapts HTTP, streaming, web, and federation requests to domain services. Preserve the routes, payloads, authorization, errors, limits, and defaults of each public contract. Keep service construction in `internal/app` and review any expansion of the transport database access inventory in [`internal/app/architecture_test.go`](../app/architecture_test.go).

## Miuno v1 and Misskey compatibility

- [`api.Spec` and the registry](api/registry.go) define operations and their authorization and rate limits. [`api/params_table.go`](api/params_table.go) declares request parameters. The v1 bindings in [`endpoints/`](endpoints/) reuse the registered operation's schema and handler. Keep response shapes, operation IDs, and declared parameters aligned with the handler.
- Miuno v1 business routes live under `/api/miuno/v1` and use Bearer credentials. Preserve query parameters for reads, JSON or multipart parameters for writes, and path parameter validation. Misskey-compatible routes under `/api` retain their compatibility behavior, including body `i` when the Bearer header supplies no caller. Keep streaming and MiAuth session exchange on their existing routes.
- The registry drives `/api.json` and `/api/miuno/v1/openapi.json`. Update the source declarations and regenerate the [TypeScript SDK](../../sdk/typescript/src/miuno.ts) with `go run ./tools/v1sdk` when its contract changes. Keep generated SDK edits in sync with the source.
- The former Mastodon HTTP, OAuth, and streaming routes are retired. [`retired_api_test.go`](retired_api_test.go) checks their 404 responses and the continuing availability of the separate login routes.

## ActivityPub

- [`federation/`](federation/) owns the HTTP boundary, signature verification, remote resolution, and adaptation to domain operations. Coordinate processing and rendering with [`core/activitypub`](../core/activitypub/) and durable delivery and retries with [`core/queue`](../core/queue/).
- Treat remote documents as untrusted. Preserve signature validation, authorization, visibility, actor and object resolution, replay handling, idempotency, delivery retries, and observable failures. Document deliberate changes to inherited compatibility behavior in the change and its acceptance evidence.

## Verification

Run from the repository root when execution is in scope. Start with the affected tests under `./internal/server/...`. For API changes, run `bash scripts/check-contract.sh`, `bash scripts/check-openapi.sh`, and `bash scripts/check-v1-sdk.sh`. For federation changes, cover the affected signature, document, inbox, or outbox paths and run the relevant tests under `./internal/server/federation/...`, `./internal/core/activitypub/...`, or `./internal/core/queue/...`. Use the applicable `dbtest` coverage for persisted behavior with a disposable PostgreSQL server.
