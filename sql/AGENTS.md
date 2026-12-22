# PostgreSQL and sqlc rules

Read the [repository guide](../AGENTS.md). Put new business queries in `sql/<domain>.sql`. [`sqlc.yaml`](../sqlc.yaml) compiles them against [`schema/final.sql`](../schema/final.sql) into [`internal/db/sqlc/`](../internal/db/sqlc/).

## Queries and generated files

- Parameterize values, use bounded query variants for dynamic ordering, and alias ambiguous join columns explicitly. Keep SQL structure independent of user-controlled values. Review dynamic SQL against the existing audited cases in [`tools/sqlaudit/baseline.json`](../tools/sqlaudit/baseline.json).
- Regenerate sqlc output with the pinned version in the [Makefile](../Makefile). Use `make sqlc-config` when the generated configuration needs updating, followed by `make sqlc`. Regenerate tool-owned SQL from its source, including `chart-claims.sql` and `federatedinstance-list.sql`. Do not hand-edit generated SQL, configuration, schema dumps, or Go files.
- Maintain the hand-written [`columns.go`](../internal/db/sqlc/columns.go) registry where a column's meaning changes. `bash scripts/check-columns.sh` checks registry and query coverage.

## Migrations and schema

- Follow [the schema guide](../schema/AGENTS.md) and [the release migration guide](../migrations/AGENTS.md). Edit `schema/desired.sql` for application DDL, add numbered release migrations under `migrations/`, and regenerate `schema/final.sql` before running sqlc.
- Check defaults, NULLs, constraints, indexes and initial data on fresh databases. Once the baseline is frozen, also verify existing rows on supported upgrades.
- Tie an index to a concrete filter, join, sort, or uniqueness requirement. For material query-performance changes, inspect the plan on representative data and consider write and storage costs as well as read benefit. Use existing database and performance checks where they apply. Keep environment-sensitive timing thresholds out of the general gate.

Run from the repository root when execution is in scope. Use `make sqlc-diff`, `bash scripts/check-sql-audit.sh`, and `bash scripts/check-columns.sh`. For schema changes also use `bash scripts/check-migrations.sh`, `bash scripts/check-generated.sh`, and final-schema verification.
