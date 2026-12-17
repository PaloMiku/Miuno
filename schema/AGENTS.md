# Miuno database baseline

Read the [repository rules](../AGENTS.md), [SQL guide](../sql/AGENTS.md) and [release rules](../migrations/AGENTS.md).

- Until the first formal release, maintain the desired fresh installation directly in [schema.sql](schema.sql). Edit the relevant definitions in place. Remove obsolete definitions and avoid appending historical ALTER or DROP statements.
- Include required initial data explicitly. A schema-only dump omits rows. The [migrator](../internal/db/migrate.go) owns the bookkeeping table and applies the entire baseline in a transaction. Keep that table, transaction wrappers and psql commands out of the baseline.
- The version includes the SHA-256 of the embedded SQL. Even comment changes invalidate earlier development databases. Use a fresh disposable database. Preserve valuable data and arrange a separate upgrade before switching. Never clear migration records or drop a developer's database to pass verification.
- Once the first release pins the baseline, leave it and its digest unchanged. Add release migrations according to the [release rules](../migrations/AGENTS.md).
- Keep [final.sql](final.sql) generated for sqlc and the other schema consumers. Never edit it by hand. The source fixture in `scripts/rehearse/` belongs to import rehearsals only.

## Regeneration and verification

Run from the repository root with `MIUNO_TEST_DATABASE` pointing to an explicitly disposable PostgreSQL 18 server. The schema check recreates and removes `miuno_schema_final`.

```sh
go run ./tools/schemadump -dsn "$MIUNO_TEST_DATABASE" -database-name miuno_schema_final
make sqlc-config
make sqlc
bash scripts/dev.sh --db
```

Review the generated diff. Check initial rows separately when they change.
