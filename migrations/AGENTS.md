# Miuno release migrations

Read the [repository rules](../AGENTS.md) and [baseline guide](../schema/AGENTS.md).

- Before the first formal release keep this directory free of SQL files, including placeholders. Change [the baseline](../schema/schema.sql) in place and regenerate the final schema. Do not recreate the consolidated development chain.
- Only as part of an explicitly authorized first release, freeze the verified baseline by running `sha256sum schema/schema.sql > schema/schema.sql.sha256` from the repository root. Include the digest in that release. The [migration check](../scripts/check-migrations.sh) uses the digest in HEAD to enforce the transition.
- After the freeze, preserve the baseline, digest and committed migrations. Group compatible changes for each release into one new top-level `NNNN_name.sql` where practical. Start at `0001` and use a unique number above every committed version. Never rewrite or renumber an applied migration.
- Each file runs in one transaction. Account for existing rows, backfills, defaults, constraints and indexes. Verify both a fresh install and an upgrade from the previous release on disposable databases. Follow the [regeneration steps](../schema/AGENTS.md#regeneration-and-verification).
