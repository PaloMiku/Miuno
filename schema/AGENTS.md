# Miuno database baseline

Read the [repository rules](../AGENTS.md), [SQL guide](../sql/AGENTS.md) and [release rules](../migrations/AGENTS.md).

- The v0.1.1 installation baseline in [schema.sql](schema.sql) is frozen with [schema.sql.sha256](schema.sql.sha256). Leave the baseline and its digest unchanged. Add release migrations according to the [release rules](../migrations/AGENTS.md).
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
