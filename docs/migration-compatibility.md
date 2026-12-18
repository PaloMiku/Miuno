# Migration compatibility

Miuno's `miuno migrate-from` command copies the data of another instance into
a database that this binary already migrated and that is empty. The programs
the command reads and the differences it knows about are recorded here.

## Profiles

| Profile | Program | Notes |
| --- | --- | --- |
| `misskey` | Misskey / Miuno upstream schema | Copies the columns and tables both schemas hold. |
| `sharkey` | Sharkey | Misskey schema with fork tables and columns; the copy keeps the intersection. |
| `iceshrimp-js` | Iceshrimp-JS (alias `iceshrimp`) | Drops `note.reactionAndUserPairCache`; the copy fills the pair cache from `note_reaction` after the copy and keeps the source's reaction counts. |
| `firefish` | Firefish | Keeps reactions in `note_reaction` only and the publish time in `note.scheduledAt`; the copy rebuilds the reaction cache from `note_reaction`. With `-move-scheduled`, notes waiting for a time are written into `note_draft`. |

## Common behaviour

- The source bookkeeping tables `migrations` and `misskey_go_migrations` are
  never copied.
- Only rows and columns present on both sides are copied. Columns and tables of
  a fork that Miuno does not hold are reported in the plan and left behind.
- `note_edit` columns absent from a source (`cw`, `fileIds`, `text`) are
  synthesized by the profile. The `iceshrimp-js` profile also fills
  `antenna.lastUsedAt` from `createdAt`, `instance.firstRetrievedAt` from
  `caughtAt` and `meta.rootUserId` from the lowest-id administrator.
- A source integer column narrower than the target (`smallint` to
  `integer`/`bigint`, `integer` to `bigint`) is copied as a warned type
  change; `json` and `jsonb` columns are read as text.
- A `drive_file` row whose `md5` repeats an earlier file of the same account
  keeps its row with an empty `md5`, so that the row still answers the notes
  that point at it while the target holds one file per digest and account.
- The verification asks that an instance holding accounts also holds a root
  account in `meta`.
- Notes written into `note_draft` by `-move-scheduled` still need the
  `postScheduledNote` queue entries filled by the operator; the command prints
  the identifiers.
- Forks that add tables Miuno does not hold (for example Sharkey's
  `listenbrainz`, Iceshrimp-JS's `bite`, `interaction_stamp`,
  `html_note_cache_entry`, `oauth_app`, `oauth_token`, Firefish's
  `attestation_challenge`) keep those tables only in the source.

## Upstream instance of 2022

An instance of the upstream backend that stopped early in its migration chain
(for example the `schema-misskey-2022.sql` rehearsal fixture) can be copied with
the `misskey` profile. Its schema drift leaves five tables alone unless the
operator acknowledges them with `-allow-skipped-tables`:

- `__chart__active_users` and `__chart_day__active_users`: drifted from
  `smallint` to `integer`.
- `antenna`: lacks `lastUsedAt`.
- `instance`: lacks `firstRetrievedAt`.
- `retention_aggregation`: lacks `dateKey`.

The antenna table holds account rules, so its loss has to be named in the
migration announcement.

## Rehearsal

`scripts/rehearse-migration.sh` builds a source database for each profile from
the frozen fixtures in `scripts/rehearse/`, seeds it with `tools/seedgen`,
copies it into a freshly migrated target with `miuno migrate-from`, and checks
the copy and the second (idempotent) run. It exits non-zero when a copy or an
independent verification check fails.
