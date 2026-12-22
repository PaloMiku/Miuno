# Miuno release migrations

Read the [repository rules](../AGENTS.md) and [baseline guide](../schema/AGENTS.md).

- The installation snapshot is [schema/snapshot.sql](../schema/snapshot.sql) and the target structure is [schema/desired.sql](../schema/desired.sql). Preserve committed migrations; never rewrite or renumber an applied migration.
- Add each database change after the freeze as a numbered release migration in this directory. Group compatible changes for each release into one new top-level `NNNN_name.sql` where practical. Start at `0001` and use a unique number above every committed version. Never rewrite or renumber an applied migration.
- Each file runs in one transaction. Account for existing rows, backfills, defaults, constraints and indexes. Verify both a fresh install and an upgrade from the previous release on disposable databases. Follow the [regeneration steps](../schema/AGENTS.md#regeneration-and-verification).
