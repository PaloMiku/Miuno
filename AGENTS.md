# AGENTS.md — Miuno

Miuno is a Go rewrite of the Misskey backend with a Vue 3 client. Use the pinned Misskey revision as the reference for Misskey-compatible API behavior, the upstream base schema, ActivityPub semantics, and inherited client code. The current tree defines the Miuno v1 API, the schema after Miuno migrations, and the client that ships with Miuno. Keep changes local, minimal, and verifiable. Work as one agent without task boards, handoffs, or concurrent worktrees.

## Repository identity

- Go module: `github.com/PaloMiku/miuno`, at the repository root; PostgreSQL and sqlc; client in Vue 3 under `web/`.
- Upstream reference: `misskey-dev/misskey` at `8802b29c1336a29c39dfcdd98a1045b9bdef36e` (`UPSTREAM_COMMIT` in the [Makefile](Makefile)). Keep the literal revision here in sync with the Makefile. [`scripts/check-upstream.sh`](scripts/check-upstream.sh) verifies the revision through the local `legacy/frontend` reference and compares the covered client packages and locales against [`scripts/divergence-budget.txt`](scripts/divergence-budget.txt). See the [README](README.md#contributing) for setting up this reference in a fresh clone. Reduce the budget when the differences shrink.
- Runtime identity: `Miuno`. Keep the AGPL attribution `misskey-go contributors`.
- The Go module is at the root with `cmd/`, `internal/`, `migrations/`, `schema/`, `sql/`, `tools/`, and the build files. The client workspace lives in `web/`, and the generated Miuno v1 TypeScript SDK lives in `sdk/typescript/`. Repository scripts and CI live in `scripts/` and `.github/workflows/`.
- Use [`scripts/_layout.sh`](scripts/_layout.sh) for shared workspace paths. `deploy-artifacts/` is a separate repository. `upstream/`, `.local/`, `scratch/`, and the `frontend/` build output are local workspace paths. Preserve private legacy branches where present and never rewrite published history.

## Working agreement

1. Read the applicable local `AGENTS.md` files and inspect only the target modules and their direct contracts.
2. Check `git status --porcelain`. Preserve all pre-existing changes and their intent. Before changing behavior, establish a baseline with `bash scripts/dev.sh` when execution is in scope.
3. State the goal, compatibility constraints, affected callers/tests, and verification level before changing behavior. Implement the smallest complete change; do not turn a feature task into a repository-wide cleanup.
4. For behavior changes, test at the narrowest relevant level first, then run the domain checks and `bash scripts/dev.sh` for final verification. For documentation-only changes, check paths, commands, and claims against repository sources. Respect any narrower execution scope set for the task.
5. Before finishing, run `git diff --check` and `git status --porcelain`. Report only checks actually run. Do not commit, deploy, push, rewrite history, modify released migrations, or change public compatibility contracts without explicit authorization.

## Design principles

These principles apply to existing and new code. Use the pinned upstream behavior for inherited contracts. Document any intentional deviation in the change and its acceptance evidence, including which callers or persisted data it affects. Keep deliberate Miuno behavior within its existing contract.

1. Delete what is obsolete. Remove dead code, config and data paths outright; do not add compatibility shims, fallback branches, feature flags, or one-off migration scripts to keep removed behavior alive.
2. Build the simplest implementation that meets the current requirement. No speculative abstractions, generic frameworks, or "just in case" configuration layers.
3. Grow in working layers. Get the smallest end-to-end path running, then add on top of it. Do not tear down a working component to accommodate hypothetical future complexity; refactor when a real requirement demands it.
4. Keep components modular with clear ownership and separation of concerns. Put new behavior in the layer that already owns it (see [Dependency shape](#dependency-shape)); do not bypass that boundary for convenience.
5. Prefer mature, maintained third-party libraries over hand-written replacements. Introduce a new dependency only when the existing stack cannot do the job, with the concrete reason stated.
6. Before adding a dependency or helper, inspect `go.mod`, `web/package.json` and the affected module to see what is already available. Do not assume a capability is missing without checking.
7. Make architecture decisions for the long term. No "temporary for now" shortcuts that leave a known wrong boundary or debt to be cleaned up later.
8. Follow proven patterns: check how established systems solve the same problem before designing a new approach. Prefer the project's existing conventions over local invention.

## Backend engineering rules

The port is one Go module at the repository root (`github.com/PaloMiku/miuno`). Use the focused guides below for domain, transport, database, and client changes.

### Dependency shape

```text
cmd/miuno -> internal/app (composition root)
                  |-> internal/server (transport/adapters)
                  |-> internal/core (domain and use cases)
internal/server -> internal/core
internal/core -> db/sqlc, db, config and leaf I/O packages
```

`internal/app` builds the runtime graph. The enforced boundaries live in [`.golangci.yml`](.golangci.yml) and [`internal/app/architecture_test.go`](internal/app/architecture_test.go). The [architecture snapshots](internal/app/testdata/) inventory existing direct transport database reads and nested core service constructors. Reduce those inventories incrementally and review any expansion explicitly.

### Go rules

- Use `gofmt`, explicit dependencies and ordinary Go error handling. Wrap errors with context and preserve identity for `errors.Is`/`errors.As`; do not branch on error strings or use panic for expected business failures.
- Pass `context.Context` through I/O. Request work uses the request context; detached work must have a deliberate owner and bounded lifetime, never a completed request context.
- Shared mutable state must have clear ownership and synchronization. Prefer instance-owned services; process-wide registrations are installed in `internal/app` as enforced by architecture tests.
- Keep config validation at startup and pass configuration/dependencies explicitly. Use existing `slog`/observation facilities; logs must carry useful context without credentials or tokens.
- The transaction owns business writes and counters that must agree. After commit, report success even if a best-effort side effect fails; durable side effects use the existing persistent queue/outbox mechanism. Do not perform unreliable network calls inside a database transaction.

### Validation levels

- L1: Run `go test` on the affected packages from the repository root and `gofmt` on changed Go files.
- L2: the domain command in the nearest guide; for Go-wide changes, `go test ./cmd/... ./internal/... ./tools/... && go vet ./cmd/... ./internal/... ./tools/...` and `make lint` when the pinned linter is installed.
- L3: `bash scripts/dev.sh` is the full local gate. `--fast` skips client lint. `MIUNO_TEST_DATABASE=... bash scripts/dev.sh --db` adds tagged database tests and final-schema verification. Use an explicitly disposable PostgreSQL server because the schema check forcibly drops its named database.
- The CI jobs are defined in [`.github/workflows/verify.yml`](.github/workflows/verify.yml). They cover structural and contract checks, vulnerability checks, pinned backend lint, race and database tests, final-schema verification, and client lint, typecheck and bundling.

Focused guides:
- Miuno v1, Misskey compatibility, streaming, retired routes and ActivityPub: [`internal/server/AGENTS.md`](internal/server/AGENTS.md).
- Domain/core responsibilities: [`internal/core/AGENTS.md`](internal/core/AGENTS.md).
- SQL, migrations and schema: [`sql/AGENTS.md`](sql/AGENTS.md).
- Client source, translations and shipping checks: [`web/AGENTS.md`](web/AGENTS.md).

## Delivery

For pull requests covered by the [backend acceptance workflow](.github/workflows/backend-acceptance.yml), include one `## 后端验收` section with concrete evidence on four separate bullets using these labels: `- **行为与兼容性**`, `- **风险与拒绝路径**`, `- **验证记录**`, and `- **剩余风险与回滚**`. The [checker](scripts/check-backend-acceptance.mjs) rejects missing, repeated, or placeholder entries. Apply the same criteria to human and AI-authored changes.

Keep one logical task per change. Follow existing commit prefixes (`feat:`, `fix:`, `docs:`, `build:`, `refactor:`) when a commit is requested. Release and deployment entry points live in [`scripts/`](scripts/), and execution requires explicit authorization.
