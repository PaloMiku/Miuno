# PostgreSQL and sqlc rules

Read the [repository guide](../AGENTS.md). Put new business queries in `sql/<domain>.sql`. [`sqlc.yaml`](../sqlc.yaml) compiles them against [`schema/final.sql`](../schema/final.sql) into [`internal/db/sqlc/`](../internal/db/sqlc/).

## Queries and generated files

- Parameterize values, use bounded query variants for dynamic ordering, and alias ambiguous join columns explicitly. Keep SQL structure independent of user-controlled values. Review dynamic SQL against the existing audited cases in [`tools/sqlaudit/baseline.json`](../tools/sqlaudit/baseline.json).
- Regenerate sqlc output with the pinned version in the [Makefile](../Makefile). Use `make sqlc-config` when the generated configuration needs updating, followed by `make sqlc`. Regenerate tool-owned SQL from its source, including `chart-claims.sql` and `federatedinstance-list.sql`. Do not hand-edit generated SQL, configuration, schema dumps, or Go files.
- Maintain the hand-written [`columns.go`](../internal/db/sqlc/columns.go) registry where a column's meaning changes. `bash scripts/check-columns.sh` checks registry and query coverage.

## Migrations and schema

- The [embedded base schema](../schema/schema.sql) is a frozen compatibility snapshot owned by this repository and is applied first. The [migrator](../internal/db/migrate.go) then applies the embedded migration chain in order. The current chain starts with [`0001_initial.sql`](../migrations/0001_initial.sql), which consolidates the pre-release schema changes for fresh installations. Follow it with a unique, higher `NNNN_` migration and preserve existing migration files and numbers.
- Check data already present on the supported upgrade path, including NULLs, defaults, constraints, and indexes. Keep the generated final schema in sync with the base schema and migrations. Regenerate it with [`tools/schemadump`](../tools/schemadump/) against a disposable PostgreSQL server. `bash scripts/check-schema-final.sh` uses `MIUNO_TEST_DATABASE` and forcibly drops its scratch database `miuno_schema_final`.
- Tie an index to a concrete filter, join, sort, or uniqueness requirement. For material query-performance changes, inspect the plan on representative data and consider write and storage costs as well as read benefit. Use existing database and performance checks where they apply. Keep environment-sensitive timing thresholds out of the general gate.

Run from the repository root when execution is in scope. Use `make sqlc-diff`, `bash scripts/check-sql-audit.sh`, `bash scripts/check-columns.sh`, and the affected Go package tests. For schema changes also use `bash scripts/check-migrations.sh`, `bash scripts/check-generated.sh`, final-schema verification, and relevant `dbtest` tests.
