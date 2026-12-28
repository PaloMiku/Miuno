# Miuno database schema

Read the [repository rules](../AGENTS.md), [SQL guide](../sql/AGENTS.md) and [release rules](../migrations/AGENTS.md).

- [snapshot.sql](snapshot.sql) installs a clean database and records exactly the migrations it covers. [desired.sql](desired.sql) is the target application DDL. Add database changes as numbered release migrations according to the [release rules](../migrations/AGENTS.md).
- Keep [final.sql](final.sql) generated for sqlc and the other schema consumers. Never edit it by hand. The source fixture in `scripts/rehearse/` belongs to import rehearsals only.

## Regeneration and verification

Run from the repository root with `MIUNO_TEST_DATABASE` pointing to an explicitly disposable PostgreSQL 18 server. The tool installs the snapshot and applies the later migrations in a scratch database, and the schema check recreates and removes `miuno_schema_final`.

```sh
MIUNO_TEST_DATABASE=postgres://…/postgres bash scripts/refresh-schema.sh
```

The script writes `schema/final.sql`, regenerates the sqlc configuration and code, and runs `bash scripts/dev.sh --db`. Review the generated diff. Check initial rows separately when they change.

## Preparing a release

Edit [desired.sql](desired.sql) for application DDL. The migrator owns the ledger separately. From the repository root use Node.js 20+, npm, Go and PostgreSQL 18 server and client binaries on PATH as an unprivileged user.

```sh
npm ci --prefix tools/pgdelta --ignore-scripts
bash scripts/schema-diff.sh
```

The script starts a private socket-only cluster, installs the snapshot and applies the migrations after it, and compares that structure with the desired SQL. Run it before adding the new migration. Inspect `plan.json` and any `draft.sql` in the printed `scratch/pgdelta.*` directory. The pinned pg-delta alpha runs only during development. Review type changes, rewrites and locks even when it reports no destructive actions. Automatic rename matching is off. Filtered, destructive or non-transactional changes stop draft generation. Write explicit SQL for renames, data transforms and cleanup. Keep each release file transactional.

Place the reviewed SQL in a new [numbered migration](../migrations/AGENTS.md), rerun the comparison expecting zero actions, then regenerate and verify as above. A zero diff does not verify data. Rehearse upgrades with existing rows.

## Refreshing the installation snapshot

Refresh [snapshot.sql](snapshot.sql) on disposable PostgreSQL 18 from a clean install that applies the current snapshot and every later migration. The generated file includes data, sequence state and the exact ledger entries. Keep migrations above the supported minimum for upgrades; remove those at or below [minimum_version](../migrations/minimum_version) after the refreshed snapshot records them. `bash scripts/check-snapshot.sh` in the gate checks that the snapshot covers the newest migration.

```sh
go run ./tools/schemadump -dsn "$MIUNO_TEST_DATABASE" -database-name miuno_schema_final -snapshot
```

Review the dump and manifest before shipping. Compare an empty install, full replay and an upgrade from the minimum supported version for schema, initial values, sequence state and ledger versions and names. New migrations after the snapshot still run on first boot. A non-empty database without migration records or below the minimum supported version must be investigated or upgraded with an earlier release first. Never fabricate records to skip an upgrade.
