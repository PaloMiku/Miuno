# Miuno release migrations

Read the [repository rules](../AGENTS.md) and [baseline guide](../schema/AGENTS.md).

- The installation snapshot is [schema/snapshot.sql](../schema/snapshot.sql) and the target structure is [schema/desired.sql](../schema/desired.sql). Preserve committed migrations above the supported minimum; never rewrite or renumber an applied migration.
- Add each database change after the freeze as a numbered release migration in this directory. Group compatible changes for each release into one new top-level `NNNN_name.sql` where practical. Start above the highest committed version and use a unique number. Never rewrite or renumber an applied migration.
- [minimum_version](minimum_version) is the oldest ledger version the migrator can still upgrade from. Migrations at or below it belong in the refreshed snapshot and are removed from this directory; the migrator refuses older databases so they upgrade through an earlier release first. Raise it only together with a snapshot that records the new floor.
- Each file runs in one transaction. Account for existing rows, backfills, defaults, constraints and indexes. Verify both a fresh install and an upgrade from the previous release on disposable databases. Follow the [regeneration steps](../schema/AGENTS.md#regeneration-and-verification).
