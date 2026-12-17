-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The revision of the timeline cache and the query that revalidates cached
-- candidate identifiers against the current visibility and relationship
-- state. A revision sequence is read through its last value, which does not
-- consume a value.

-- name: PerfCacheRevision :one
SELECT
    COALESCE(pg_sequence_last_value('perfcache_note_revision_seq'::regclass), 0)::bigint AS note_revision,
    COALESCE(pg_sequence_last_value('perfcache_relation_revision_seq'::regclass), 0)::bigint AS relation_revision;

-- name: TimelineNotesOfIDs :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
LEFT JOIN channel ON channel.id = note."channelId"
WHERE note.id = ANY(sqlc.arg('ids')::text[])
  AND (
    CASE sqlc.arg('kind')::text
      WHEN 'home' THEN (
        (CASE
          WHEN cardinality(sqlc.arg('followed_channels')::text[]) > 0 AND cardinality(sqlc.arg('me_or_followees')::text[]) > 1 THEN
            ((note."userId" = ANY(sqlc.arg('me_or_followees')::text[]) AND note."channelId" IS NULL)
              OR note."channelId" = ANY(sqlc.arg('followed_channels')::text[]))
          WHEN cardinality(sqlc.arg('me_or_followees')::text[]) > 1 THEN
            note."channelId" IS NULL
            AND note."userId" = ANY(sqlc.arg('me_or_followees')::text[])
            AND (note."renoteChannelId" IS NULL OR NOT (note."renoteChannelId" = ANY(sqlc.arg('muted_channels')::text[])))
          WHEN cardinality(sqlc.arg('followed_channels')::text[]) > 0 THEN
            (note."channelId" = ANY(sqlc.arg('followed_channels')::text[]) OR note."userId" = sqlc.narg('me_id')::text)
          ELSE
            note."channelId" IS NULL AND note."userId" = sqlc.narg('me_id')::text
        END)
        AND (note."replyId" IS NULL OR note."replyUserId" = note."userId")
      )
      WHEN 'local' THEN (
        note.visibility = 'public'
        AND note."userHost" IS NULL
        AND note."channelId" IS NULL
        AND (note."renoteChannelId" IS NULL OR NOT (note."renoteChannelId" = ANY(sqlc.arg('muted_channels')::text[])))
        AND (sqlc.arg('with_replies')::boolean OR (note."replyId" IS NULL OR note."replyUserId" = note."userId"))
      )
      WHEN 'global' THEN (
        note.visibility = 'public'
        AND note."channelId" IS NULL
        AND (sqlc.arg('visitor_none')::boolean = FALSE OR sqlc.narg('me_id')::text IS NOT NULL)
      )
      WHEN 'user' THEN (
        note."userId" = sqlc.arg('target_user_id')::text
        AND (sqlc.arg('with_replies')::boolean OR (note."replyId" IS NULL OR note."replyUserId" = note."userId"))
        AND (NOT sqlc.arg('only_pinned')::boolean
          OR note.id IN (SELECT "noteId" FROM user_note_pining WHERE "userId" = sqlc.arg('target_user_id')::text))
      )
      WHEN 'list' THEN (
        note."channelId" IS NULL
        AND EXISTS (
          SELECT 1 FROM user_list_membership AS membership
          WHERE membership."userListId" = sqlc.arg('target_list_id')::text
            AND membership."userId" = note."userId"
            AND (note."replyId" IS NULL
              OR note."replyUserId" = note."userId"
              OR note."replyUserId" = sqlc.narg('me_id')::text
              OR membership."withReplies" = TRUE)
        )
        AND (note."renoteChannelId" IS NULL OR NOT (note."renoteChannelId" = ANY(sqlc.arg('muted_channels')::text[])))
      )
      WHEN 'hybrid' THEN (
        (note."userId" = ANY(sqlc.arg('me_or_followees')::text[])
          OR (note.visibility = 'public' AND note."userHost" IS NULL))
        AND (CASE
          WHEN cardinality(sqlc.arg('followed_channels')::text[]) > 0 THEN
            (note."channelId" = ANY(sqlc.arg('followed_channels')::text[]) OR note."channelId" IS NULL)
          ELSE note."channelId" IS NULL
        END)
        AND (note."renoteChannelId" IS NULL OR NOT (note."renoteChannelId" = ANY(sqlc.arg('muted_channels')::text[])))
        AND (sqlc.arg('with_replies')::boolean OR (note."replyId" IS NULL OR note."replyUserId" = note."userId"))
      )
      WHEN 'channel' THEN (
        note."channelId" = sqlc.arg('target_channel_id')::text
        AND (note."channelId" IS NULL OR NOT (note."channelId" = ANY(sqlc.arg('muted_channels')::text[])))
        AND (sqlc.narg('hashtag')::text IS NULL OR sqlc.narg('hashtag')::text = ANY(note.tags))
      )
      WHEN 'user_notes' THEN (
        note."userId" = sqlc.arg('target_user_id')::text
        AND (
          CASE
            WHEN sqlc.arg('with_channel_notes')::boolean THEN (
              (note."channelId" IS NULL OR NOT (note."channelId" = ANY(sqlc.arg('muted_channels')::text[])))
              AND (sqlc.arg('is_self')::boolean OR note."channelId" IS NULL OR channel."isSensitive" = FALSE)
            )
            ELSE note."channelId" IS NULL
          END
        )
        AND (note."renoteChannelId" IS NULL OR NOT (note."renoteChannelId" = ANY(sqlc.arg('muted_channels')::text[])))
        AND (
          sqlc.arg('with_renotes')::boolean
          OR note."userId" != sqlc.arg('target_user_id')::text
          OR note."renoteId" IS NULL
          OR note.text IS NOT NULL
          OR note."fileIds" != '{}'::character varying[]
          OR note."hasPoll" = TRUE
        )
      )
      ELSE FALSE
    END
  )
  AND (
    CASE
      WHEN sqlc.narg('me_id')::text IS NOT NULL THEN (
        note.visibility IN ('public', 'home')
        OR note."userId" = sqlc.narg('me_id')::text
        OR sqlc.narg('me_id')::text = ANY(note."visibleUserIds")
        OR sqlc.narg('me_id')::text = ANY(note.mentions)
        OR (note.visibility = 'followers' AND (
          note."userId" IN (SELECT "followeeId" FROM following WHERE "followerId" = sqlc.narg('me_id')::text)
          OR note."replyUserId" = sqlc.narg('me_id')::text
        ))
      )
      ELSE (
        NOT sqlc.arg('visitor_none')::boolean
        AND note.visibility IN ('public', 'home')
        AND (NOT sqlc.arg('visitor_local')::boolean OR note."userHost" IS NULL)
      )
    END
  )
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."userId" AND u."isSuspended" = TRUE)
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."replyUserId" AND u."isSuspended" = TRUE)
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = renote."userId" AND u."isSuspended" = TRUE)
  AND (
    sqlc.narg('me_id')::text IS NULL
    OR (
      (note."userId" IS NULL OR note."userId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.narg('me_id')::text))
      AND (note."replyUserId" IS NULL OR note."replyUserId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.narg('me_id')::text))
      AND (note."renoteUserId" IS NULL OR note."renoteUserId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.narg('me_id')::text))
      AND (renote."userId" IS NULL OR renote."userId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.narg('me_id')::text))
      AND (note."userId" IS NULL OR note."userId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.narg('me_id')::text))
      AND (note."replyUserId" IS NULL OR note."replyUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.narg('me_id')::text))
      AND (note."renoteUserId" IS NULL OR note."renoteUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.narg('me_id')::text))
      AND (renote."userId" IS NULL OR renote."userId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.narg('me_id')::text))
      AND (renote."replyUserId" IS NULL OR renote."replyUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.narg('me_id')::text))
      AND (renote."renoteUserId" IS NULL OR renote."renoteUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.narg('me_id')::text))
    )
  )
  AND (
    sqlc.narg('me_id')::text IS NULL
    OR (note."renoteId" IS NOT NULL AND note.text IS NULL AND note."userId" NOT IN (SELECT "muteeId" FROM renote_muting WHERE "muterId" = sqlc.narg('me_id')::text))
    OR note."renoteId" IS NULL
    OR note.text IS NOT NULL
  )
  AND (sqlc.arg('include_my_renotes')::boolean
    OR (note."userId" != sqlc.narg('me_id')::text OR note.text IS NOT NULL
      OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (sqlc.arg('include_renoted_my_notes')::boolean
    OR (note."renoteUserId" != sqlc.narg('me_id')::text OR note.text IS NOT NULL
      OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (sqlc.arg('include_local_renotes')::boolean
    OR (note."renoteUserHost" IS NOT NULL OR note.text IS NOT NULL
      OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (NOT sqlc.arg('with_files')::boolean OR note."fileIds" != '{}'::character varying[])
  AND (NOT sqlc.arg('check_with_renotes')::boolean
    OR sqlc.arg('with_renotes')::boolean
    OR note.text IS NOT NULL
    OR note."fileIds" != '{}'::character varying[]
    OR note."hasPoll" = TRUE);
