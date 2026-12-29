-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The lists of notes.
--
-- The upstream backend builds them in the QueryService
-- (packages/backend/src/core/QueryService.ts): every list shares the same
-- visibility rule, the same filters of the muted and blocked accounts, and the
-- same pagination. The port keeps those rules in the SQL rather than in a
-- builder in Go, so the compiler sees every column a list reads.
--
-- A visitor is a caller without an identifier: the flags of the visitor come
-- from the settings of the instance (UGC visibility for visitors), and the
-- caller of the query reads them with notequery.VisitorFlags.
--
-- The bounds of a timeline are written as a range with COALESCE rather than
-- as a test for NULL, because PostgreSQL cannot use a condition of the form
-- `($1 IS NULL OR note.id > $1)` as a range of the primary key under a
-- generic plan. The upper sentinel is greater than every identifier, which
-- are at most 16 base36 characters.

-- name: NoteReplies :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE note."replyId" = sqlc.arg('note_id')::text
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
  AND (sqlc.narg('since_id')::text IS NULL OR note.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR note.id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN note.id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN note.id END DESC
LIMIT sqlc.arg('limit');

-- name: NoteRenotes :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE note."renoteId" = sqlc.arg('note_id')::text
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
  AND (sqlc.narg('since_id')::text IS NULL OR note.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR note.id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN note.id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN note.id END DESC
LIMIT sqlc.arg('limit');

-- name: NoteChildren :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE (
  note."replyId" = sqlc.arg('note_id')::text
  OR (note."renoteId" = sqlc.arg('note_id')::text AND (
    note.text IS NOT NULL
    OR note."fileIds" != '{}'::character varying[]
    OR note."hasPoll" = TRUE
  ))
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
  AND (sqlc.narg('since_id')::text IS NULL OR note.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR note.id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN note.id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN note.id END DESC
LIMIT sqlc.arg('limit');

-- name: NoteQuotes :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE note."renoteId" = sqlc.arg('note_id')::text
  AND (
    note.text IS NOT NULL
    OR note."fileIds" != '{}'::character varying[]
    OR note."hasPoll" = TRUE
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
  AND (sqlc.narg('since_id')::text IS NULL OR note.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR note.id < sqlc.narg('until_id')::text)
ORDER BY note.id DESC
LIMIT sqlc.arg('limit');

-- name: NoteMentions :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE (sqlc.arg('me_id')::text = ANY(note.mentions) OR sqlc.arg('me_id')::text = ANY(note."visibleUserIds"))
  AND (sqlc.narg('visibility')::note_visibility_enum IS NULL OR note.visibility = sqlc.narg('visibility')::note_visibility_enum)
  AND (
    NOT sqlc.arg('following')::boolean
    OR note."userId" IN (SELECT "followeeId" FROM following WHERE "followerId" = sqlc.arg('me_id')::text)
    OR note."userId" = sqlc.arg('me_id')::text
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
  AND (note."threadId" IS NULL OR note."threadId" NOT IN (SELECT "threadId" FROM note_thread_muting WHERE "userId" = sqlc.narg('me_id')::text))
  AND (sqlc.narg('since_id')::text IS NULL OR note.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR note.id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN note.id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN note.id END DESC
LIMIT sqlc.arg('limit');

-- name: NoteDirect :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE note.visibility = 'specified'
  AND (
    note."userId" = sqlc.arg('me_id')::text
    OR sqlc.arg('me_id')::text = ANY(note."visibleUserIds")
    OR sqlc.arg('me_id')::text = ANY(note.mentions)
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
  AND (note."threadId" IS NULL OR note."threadId" NOT IN (SELECT "threadId" FROM note_thread_muting WHERE "userId" = sqlc.narg('me_id')::text))
  AND (sqlc.narg('since_id')::text IS NULL OR note.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR note.id < sqlc.narg('until_id')::text)
ORDER BY note.id DESC
LIMIT sqlc.arg('limit');

-- name: NoteUserNotes :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
LEFT JOIN channel ON channel.id = note."channelId"
WHERE note."userId" = sqlc.arg('user_id')::text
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
  AND (NOT sqlc.arg('with_files')::boolean OR note."fileIds" != '{}'::character varying[])
  AND (
    sqlc.arg('with_renotes')::boolean
    OR note."userId" != sqlc.arg('user_id')::text
    OR note."renoteId" IS NULL
    OR note.text IS NOT NULL
    OR note."fileIds" != '{}'::character varying[]
    OR note."hasPoll" = TRUE
  )
  AND (sqlc.narg('since_id')::text IS NULL OR note.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR note.id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN note.id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN note.id END DESC
LIMIT sqlc.arg('limit');

-- name: TimelineHome :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE (
    CASE
      WHEN cardinality(sqlc.arg('followed_channels')::text[]) > 0 AND cardinality(sqlc.arg('me_or_followees')::text[]) > 1 THEN
        ((note."userId" = ANY(sqlc.arg('me_or_followees')::text[]) AND note."channelId" IS NULL)
          OR note."channelId" = ANY(sqlc.arg('followed_channels')::text[]))
      WHEN cardinality(sqlc.arg('me_or_followees')::text[]) > 1 THEN
        note."channelId" IS NULL
        AND note."userId" = ANY(sqlc.arg('me_or_followees')::text[])
        AND (note."renoteChannelId" IS NULL OR NOT (note."renoteChannelId" = ANY(sqlc.arg('muted_channels')::text[])))
      WHEN cardinality(sqlc.arg('followed_channels')::text[]) > 0 THEN
        (note."channelId" = ANY(sqlc.arg('followed_channels')::text[]) OR note."userId" = sqlc.arg('me_id')::text)
      ELSE
        note."channelId" IS NULL AND note."userId" = sqlc.arg('me_id')::text
    END
  )
  AND (note."replyId" IS NULL OR note."replyUserId" = note."userId")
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
  AND (sqlc.arg('include_my_renotes')::boolean OR (note."userId" != sqlc.arg('me_id')::text OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (sqlc.arg('include_renoted_my_notes')::boolean OR (note."renoteUserId" != sqlc.arg('me_id')::text OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (sqlc.arg('include_local_renotes')::boolean OR (note."renoteUserHost" IS NOT NULL OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (NOT sqlc.arg('with_files')::boolean OR note."fileIds" != '{}'::character varying[])
  AND (sqlc.arg('with_renotes')::boolean OR (note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND note.id > COALESCE(sqlc.narg('since_id')::text, '')
  AND note.id < COALESCE(sqlc.narg('until_id')::text, 'zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz')
ORDER BY note.id DESC
LIMIT sqlc.arg('limit');

-- TimelineHomeAscending walks the timeline of TimelineHome the other way.
--
-- The WHERE clause is the one of TimelineHome, byte for byte: the direction
-- is the only difference, and the ORDER BY names the column so that
-- the index of the timeline serves the page that is read forward.
-- name: TimelineHomeAscending :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE (
    CASE
      WHEN cardinality(sqlc.arg('followed_channels')::text[]) > 0 AND cardinality(sqlc.arg('me_or_followees')::text[]) > 1 THEN
        ((note."userId" = ANY(sqlc.arg('me_or_followees')::text[]) AND note."channelId" IS NULL)
          OR note."channelId" = ANY(sqlc.arg('followed_channels')::text[]))
      WHEN cardinality(sqlc.arg('me_or_followees')::text[]) > 1 THEN
        note."channelId" IS NULL
        AND note."userId" = ANY(sqlc.arg('me_or_followees')::text[])
        AND (note."renoteChannelId" IS NULL OR NOT (note."renoteChannelId" = ANY(sqlc.arg('muted_channels')::text[])))
      WHEN cardinality(sqlc.arg('followed_channels')::text[]) > 0 THEN
        (note."channelId" = ANY(sqlc.arg('followed_channels')::text[]) OR note."userId" = sqlc.arg('me_id')::text)
      ELSE
        note."channelId" IS NULL AND note."userId" = sqlc.arg('me_id')::text
    END
  )
  AND (note."replyId" IS NULL OR note."replyUserId" = note."userId")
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
  AND (sqlc.arg('include_my_renotes')::boolean OR (note."userId" != sqlc.arg('me_id')::text OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (sqlc.arg('include_renoted_my_notes')::boolean OR (note."renoteUserId" != sqlc.arg('me_id')::text OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (sqlc.arg('include_local_renotes')::boolean OR (note."renoteUserHost" IS NOT NULL OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (NOT sqlc.arg('with_files')::boolean OR note."fileIds" != '{}'::character varying[])
  AND (sqlc.arg('with_renotes')::boolean OR (note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND note.id > COALESCE(sqlc.narg('since_id')::text, '')
  AND note.id < COALESCE(sqlc.narg('until_id')::text, 'zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz')
ORDER BY note.id ASC
LIMIT sqlc.arg('limit');

-- name: TimelineLocal :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE note.visibility = 'public'
  AND note."userHost" IS NULL
  AND note."channelId" IS NULL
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
  AND (note."renoteChannelId" IS NULL OR NOT (note."renoteChannelId" = ANY(sqlc.arg('muted_channels')::text[])))
  AND (NOT sqlc.arg('with_files')::boolean OR note."fileIds" != '{}'::character varying[])
  AND (sqlc.arg('with_replies')::boolean OR (note."replyId" IS NULL OR note."replyUserId" = note."userId"))
  AND note.id > COALESCE(sqlc.narg('since_id')::text, '')
  AND note.id < COALESCE(sqlc.narg('until_id')::text, 'zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz')
ORDER BY note.id DESC
LIMIT sqlc.arg('limit');

-- TimelineLocalAscending walks the timeline of TimelineLocal the other way.
--
-- The WHERE clause is the one of TimelineLocal, byte for byte: the direction
-- is the only difference, and the ORDER BY names the column so that
-- the index of the timeline serves the page that is read forward.
-- name: TimelineLocalAscending :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE note.visibility = 'public'
  AND note."userHost" IS NULL
  AND note."channelId" IS NULL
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
  AND (note."renoteChannelId" IS NULL OR NOT (note."renoteChannelId" = ANY(sqlc.arg('muted_channels')::text[])))
  AND (NOT sqlc.arg('with_files')::boolean OR note."fileIds" != '{}'::character varying[])
  AND (sqlc.arg('with_replies')::boolean OR (note."replyId" IS NULL OR note."replyUserId" = note."userId"))
  AND note.id > COALESCE(sqlc.narg('since_id')::text, '')
  AND note.id < COALESCE(sqlc.narg('until_id')::text, 'zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz')
ORDER BY note.id ASC
LIMIT sqlc.arg('limit');

-- name: TimelineGlobal :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE note.visibility = 'public'
  AND note."channelId" IS NULL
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
  AND (sqlc.arg('visitor_none')::boolean = FALSE OR sqlc.narg('me_id')::text IS NOT NULL)
  AND (
    sqlc.narg('me_id')::text IS NULL
    OR (note."renoteId" IS NOT NULL AND note.text IS NULL AND note."userId" NOT IN (SELECT "muteeId" FROM renote_muting WHERE "muterId" = sqlc.narg('me_id')::text))
    OR note."renoteId" IS NULL
    OR note.text IS NOT NULL
  )
  AND (NOT sqlc.arg('with_files')::boolean OR note."fileIds" != '{}'::character varying[])
  AND (sqlc.arg('with_renotes')::boolean OR (note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND note.id > COALESCE(sqlc.narg('since_id')::text, '')
  AND note.id < COALESCE(sqlc.narg('until_id')::text, 'zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz')
ORDER BY note.id DESC
LIMIT sqlc.arg('limit');

-- TimelineGlobalAscending walks the timeline of TimelineGlobal the other way.
--
-- The WHERE clause is the one of TimelineGlobal, byte for byte: the direction
-- is the only difference, and the ORDER BY names the column so that
-- the index of the timeline serves the page that is read forward.
-- name: TimelineGlobalAscending :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE note.visibility = 'public'
  AND note."channelId" IS NULL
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
  AND (sqlc.arg('visitor_none')::boolean = FALSE OR sqlc.narg('me_id')::text IS NOT NULL)
  AND (
    sqlc.narg('me_id')::text IS NULL
    OR (note."renoteId" IS NOT NULL AND note.text IS NULL AND note."userId" NOT IN (SELECT "muteeId" FROM renote_muting WHERE "muterId" = sqlc.narg('me_id')::text))
    OR note."renoteId" IS NULL
    OR note.text IS NOT NULL
  )
  AND (NOT sqlc.arg('with_files')::boolean OR note."fileIds" != '{}'::character varying[])
  AND (sqlc.arg('with_renotes')::boolean OR (note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND note.id > COALESCE(sqlc.narg('since_id')::text, '')
  AND note.id < COALESCE(sqlc.narg('until_id')::text, 'zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz')
ORDER BY note.id ASC
LIMIT sqlc.arg('limit');

-- name: TimelineBubble :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
LEFT JOIN (SELECT "host" FROM instance WHERE "isBubbled" = TRUE) AS bubble_instance ON bubble_instance."host" = note."userHost"
WHERE note.visibility = 'public'
  AND note."channelId" IS NULL
  AND note."userHost" IS NOT NULL
  AND bubble_instance."host" IS NOT NULL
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
  AND (sqlc.arg('visitor_none')::boolean = FALSE OR sqlc.narg('me_id')::text IS NOT NULL)
  AND (
    sqlc.narg('me_id')::text IS NULL
    OR (note."renoteId" IS NOT NULL AND note.text IS NULL AND note."userId" NOT IN (SELECT "muteeId" FROM renote_muting WHERE "muterId" = sqlc.narg('me_id')::text))
    OR note."renoteId" IS NULL
    OR note.text IS NOT NULL
  )
  AND (NOT sqlc.arg('with_files')::boolean OR note."fileIds" != '{}'::character varying[])
  AND (sqlc.arg('with_renotes')::boolean OR (note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (sqlc.arg('with_bots')::boolean OR NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."userId" AND u."isBot" = TRUE))
  AND note.id > COALESCE(sqlc.narg('since_id')::text, '')
  AND note.id < COALESCE(sqlc.narg('until_id')::text, 'zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz')
ORDER BY note.id DESC
LIMIT sqlc.arg('limit');

-- TimelineBubbleAscending walks the timeline of TimelineBubble the other way.
-- name: TimelineBubbleAscending :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
LEFT JOIN (SELECT "host" FROM instance WHERE "isBubbled" = TRUE) AS bubble_instance ON bubble_instance."host" = note."userHost"
WHERE note.visibility = 'public'
  AND note."channelId" IS NULL
  AND note."userHost" IS NOT NULL
  AND bubble_instance."host" IS NOT NULL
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
  AND (sqlc.arg('visitor_none')::boolean = FALSE OR sqlc.narg('me_id')::text IS NOT NULL)
  AND (
    sqlc.narg('me_id')::text IS NULL
    OR (note."renoteId" IS NOT NULL AND note.text IS NULL AND note."userId" NOT IN (SELECT "muteeId" FROM renote_muting WHERE "muterId" = sqlc.narg('me_id')::text))
    OR note."renoteId" IS NULL
    OR note.text IS NOT NULL
  )
  AND (NOT sqlc.arg('with_files')::boolean OR note."fileIds" != '{}'::character varying[])
  AND (sqlc.arg('with_renotes')::boolean OR (note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (sqlc.arg('with_bots')::boolean OR NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."userId" AND u."isBot" = TRUE))
  AND note.id > COALESCE(sqlc.narg('since_id')::text, '')
  AND note.id < COALESCE(sqlc.narg('until_id')::text, 'zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz')
ORDER BY note.id ASC
LIMIT sqlc.arg('limit');

-- name: TimelineUser :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE note."userId" = sqlc.arg('user_id')::text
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
  AND (NOT sqlc.arg('with_files')::boolean OR note."fileIds" != '{}'::character varying[])
  AND (sqlc.arg('with_replies')::boolean OR (note."replyId" IS NULL OR note."replyUserId" = note."userId"))
  AND (
    NOT sqlc.arg('only_pinned')::boolean
    OR note.id IN (SELECT "noteId" FROM user_note_pining WHERE "userId" = sqlc.arg('user_id')::text)
  )
  AND note.id > COALESCE(sqlc.narg('since_id')::text, '')
  AND note.id < COALESCE(sqlc.narg('until_id')::text, 'zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz')
ORDER BY note.id DESC
LIMIT sqlc.arg('limit');

-- TimelineUserAscending walks the timeline of TimelineUser the other way.
--
-- The WHERE clause is the one of TimelineUser, byte for byte: the direction
-- is the only difference, and the ORDER BY names the column so that
-- the index of the timeline serves the page that is read forward.
-- name: TimelineUserAscending :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE note."userId" = sqlc.arg('user_id')::text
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
  AND (NOT sqlc.arg('with_files')::boolean OR note."fileIds" != '{}'::character varying[])
  AND (sqlc.arg('with_replies')::boolean OR (note."replyId" IS NULL OR note."replyUserId" = note."userId"))
  AND (
    NOT sqlc.arg('only_pinned')::boolean
    OR note.id IN (SELECT "noteId" FROM user_note_pining WHERE "userId" = sqlc.arg('user_id')::text)
  )
  AND note.id > COALESCE(sqlc.narg('since_id')::text, '')
  AND note.id < COALESCE(sqlc.narg('until_id')::text, 'zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz')
ORDER BY note.id ASC
LIMIT sqlc.arg('limit');

-- name: TimelineHybrid :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE (note."userId" = ANY(sqlc.arg('me_or_followees')::text[]) OR (note.visibility = 'public' AND note."userHost" IS NULL))
  AND (
    CASE
      WHEN cardinality(sqlc.arg('followed_channels')::text[]) > 0 THEN
        (note."channelId" = ANY(sqlc.arg('followed_channels')::text[]) OR note."channelId" IS NULL)
      ELSE note."channelId" IS NULL
    END
  )
  AND (note."renoteChannelId" IS NULL OR NOT (note."renoteChannelId" = ANY(sqlc.arg('muted_channels')::text[])))
  AND (sqlc.arg('with_replies')::boolean OR (note."replyId" IS NULL OR note."replyUserId" = note."userId"))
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
  AND (sqlc.arg('include_my_renotes')::boolean OR (note."userId" != sqlc.arg('me_id')::text OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (sqlc.arg('include_renoted_my_notes')::boolean OR (note."renoteUserId" != sqlc.arg('me_id')::text OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (sqlc.arg('include_local_renotes')::boolean OR (note."renoteUserHost" IS NOT NULL OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (NOT sqlc.arg('with_files')::boolean OR note."fileIds" != '{}'::character varying[])
  AND note.id > COALESCE(sqlc.narg('since_id')::text, '')
  AND note.id < COALESCE(sqlc.narg('until_id')::text, 'zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz')
ORDER BY note.id DESC
LIMIT sqlc.arg('limit');

-- TimelineHybridAscending walks the timeline of TimelineHybrid the other way.
--
-- The WHERE clause is the one of TimelineHybrid, byte for byte: the direction
-- is the only difference, and the ORDER BY names the column so that
-- the index of the timeline serves the page that is read forward.
-- name: TimelineHybridAscending :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE (note."userId" = ANY(sqlc.arg('me_or_followees')::text[]) OR (note.visibility = 'public' AND note."userHost" IS NULL))
  AND (
    CASE
      WHEN cardinality(sqlc.arg('followed_channels')::text[]) > 0 THEN
        (note."channelId" = ANY(sqlc.arg('followed_channels')::text[]) OR note."channelId" IS NULL)
      ELSE note."channelId" IS NULL
    END
  )
  AND (note."renoteChannelId" IS NULL OR NOT (note."renoteChannelId" = ANY(sqlc.arg('muted_channels')::text[])))
  AND (sqlc.arg('with_replies')::boolean OR (note."replyId" IS NULL OR note."replyUserId" = note."userId"))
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
  AND (sqlc.arg('include_my_renotes')::boolean OR (note."userId" != sqlc.arg('me_id')::text OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (sqlc.arg('include_renoted_my_notes')::boolean OR (note."renoteUserId" != sqlc.arg('me_id')::text OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (sqlc.arg('include_local_renotes')::boolean OR (note."renoteUserHost" IS NOT NULL OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (NOT sqlc.arg('with_files')::boolean OR note."fileIds" != '{}'::character varying[])
  AND note.id > COALESCE(sqlc.narg('since_id')::text, '')
  AND note.id < COALESCE(sqlc.narg('until_id')::text, 'zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz')
ORDER BY note.id ASC
LIMIT sqlc.arg('limit');

-- name: SearchNotes :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE LOWER(note.text) LIKE sqlc.arg('pattern')::text
  AND (sqlc.narg('user_id')::text IS NULL OR note."userId" = sqlc.narg('user_id')::text)
  AND (
    sqlc.narg('user_id')::text IS NOT NULL
    OR sqlc.narg('channel_id')::text IS NULL
    OR note."channelId" = sqlc.narg('channel_id')::text
  )
  AND (
    sqlc.narg('host')::text IS NULL
    OR (sqlc.arg('host_local')::boolean AND note."userHost" IS NULL)
    OR (NOT sqlc.arg('host_local')::boolean AND note."userHost" = sqlc.narg('host')::text)
  )
  AND (sqlc.narg('range_start_id')::text IS NULL OR note.id > sqlc.narg('range_start_id')::text)
  AND (sqlc.narg('range_end_id')::text IS NULL OR note.id < sqlc.narg('range_end_id')::text)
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
  AND (sqlc.narg('since_id')::text IS NULL OR note.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR note.id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN note.id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN note.id END DESC
LIMIT sqlc.arg('limit');

-- name: SearchNotesByTag :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE (
    coalesce(cardinality(sqlc.arg('group_tags')::text[]), 0) = 0
    OR EXISTS (
      SELECT 1
      FROM generate_series(1, sqlc.arg('group_count')::int) AS g(id)
      WHERE NOT EXISTS (
        SELECT 1
        FROM generate_subscripts(sqlc.arg('group_tags')::text[], 1) AS i(i)
        WHERE (sqlc.arg('group_ids')::int[])[i.i] = g.id
          AND NOT ((sqlc.arg('group_tags')::text[])[i.i] = ANY(note.tags::text[]))
      )
    )
  )
  AND (sqlc.narg('reply')::boolean IS NULL OR (note."replyId" IS NOT NULL) = sqlc.narg('reply')::boolean)
  AND (sqlc.narg('renote')::boolean IS NULL OR (note."renoteId" IS NOT NULL) = sqlc.narg('renote')::boolean)
  AND (NOT sqlc.arg('with_files')::boolean OR note."fileIds" != '{}'::character varying[])
  AND (sqlc.narg('poll')::boolean IS NULL OR note."hasPoll" = sqlc.narg('poll')::boolean)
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
  AND (sqlc.narg('since_id')::text IS NULL OR note.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR note.id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN note.id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN note.id END DESC
LIMIT sqlc.arg('limit');

-- name: SearchNotesOfIDs :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE note.id = ANY(sqlc.arg('ids')::text[])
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
ORDER BY note.id DESC
LIMIT sqlc.arg('limit');

-- name: NotesOfIDsWithMutedChannels :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE note.id = ANY(sqlc.arg('ids')::text[])
  AND (NOT sqlc.arg('public_only')::boolean OR note.visibility = 'public')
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
  AND (note."channelId" IS NULL OR NOT (note."channelId" = ANY(sqlc.arg('muted_channels')::text[])))
  AND (note."renoteChannelId" IS NULL OR NOT (note."renoteChannelId" = ANY(sqlc.arg('muted_channels')::text[])))
ORDER BY note.id DESC
LIMIT sqlc.arg('limit');

-- name: DriveFileNotes :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE note."fileIds" @> ARRAY[sqlc.arg('file_id')::text]::character varying[]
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
  AND (sqlc.narg('since_id')::text IS NULL OR note.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR note.id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN note.id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN note.id END DESC
LIMIT sqlc.arg('limit');

-- name: ChannelNotes :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE note."channelId" = sqlc.arg('channel_id')::text
  AND (sqlc.narg('hashtag')::text IS NULL OR sqlc.narg('hashtag')::text = ANY(note.tags))
  AND (NOT sqlc.arg('with_files')::boolean OR cardinality(note."fileIds") > 0)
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
  AND (note."channelId" IS NULL OR NOT (note."channelId" = ANY(sqlc.arg('muted_channels')::text[])))
  AND (note."renoteChannelId" IS NULL OR NOT (note."renoteChannelId" = ANY(sqlc.arg('muted_channels')::text[])))
  AND (sqlc.narg('since_id')::text IS NULL OR note.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR note.id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN note.id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN note.id END DESC
LIMIT sqlc.arg('limit');

-- The timeline of a list of accounts.
--
-- The rules are the ones of the upstream notes/user-list-timeline endpoint:
-- the timeline holds the notes of the members of the list, no note of a
-- channel, and a reply only when it answers the member itself, the caller, or
-- when the member asked for its replies. The filters after the reply rule are
-- the ones of TimelineHome, so a note the caller muted is left out here the
-- way it is left out of the home timeline.
--
-- The direction is a statement of its own for the reason the package of the
-- timeline writes down: a CASE over the direction cannot use the index of the
-- timeline, and the second page of a list of a thousand accounts is where the
-- difference is felt.
-- name: TimelineUserList :many
SELECT note.*
FROM note
JOIN user_list_membership AS membership ON membership."userId" = note."userId"
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE membership."userListId" = sqlc.arg('list_id')::text
  AND note."channelId" IS NULL
  AND (
    note."replyId" IS NULL
    OR note."replyUserId" = note."userId"
    OR note."replyUserId" = sqlc.arg('me_id')::text
    OR membership."withReplies" = TRUE
  )
  AND (
    note.visibility IN ('public', 'home')
    OR note."userId" = sqlc.arg('me_id')::text
    OR sqlc.arg('me_id')::text = ANY(note."visibleUserIds")
    OR sqlc.arg('me_id')::text = ANY(note."mentions")
    OR (note.visibility = 'followers' AND (
      note."userId" IN (SELECT "followeeId" FROM following WHERE "followerId" = sqlc.arg('me_id')::text)
      OR note."replyUserId" = sqlc.arg('me_id')::text
    ))
  )
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."userId" AND u."isSuspended" = TRUE)
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."replyUserId" AND u."isSuspended" = TRUE)
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = renote."userId" AND u."isSuspended" = TRUE)
  AND (
    (note."userId" IS NULL OR note."userId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.arg('me_id')::text))
    AND (note."replyUserId" IS NULL OR note."replyUserId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.arg('me_id')::text))
    AND (note."renoteUserId" IS NULL OR note."renoteUserId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.arg('me_id')::text))
    AND (renote."userId" IS NULL OR renote."userId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.arg('me_id')::text))
    AND (note."userId" IS NULL OR note."userId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.arg('me_id')::text))
    AND (note."replyUserId" IS NULL OR note."replyUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.arg('me_id')::text))
    AND (note."renoteUserId" IS NULL OR note."renoteUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.arg('me_id')::text))
    AND (renote."userId" IS NULL OR renote."userId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.arg('me_id')::text))
    AND (renote."replyUserId" IS NULL OR renote."replyUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.arg('me_id')::text))
    AND (renote."renoteUserId" IS NULL OR renote."renoteUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.arg('me_id')::text))
  )
  AND (
    (note."renoteId" IS NOT NULL AND note.text IS NULL AND note."userId" NOT IN (SELECT "muteeId" FROM renote_muting WHERE "muterId" = sqlc.arg('me_id')::text))
    OR note."renoteId" IS NULL
    OR note.text IS NOT NULL
  )
  AND (sqlc.arg('include_my_renotes')::boolean OR (note."userId" != sqlc.arg('me_id')::text OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (sqlc.arg('include_renoted_my_notes')::boolean OR (note."renoteUserId" != sqlc.arg('me_id')::text OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (sqlc.arg('include_local_renotes')::boolean OR (note."renoteUserHost" IS NOT NULL OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (NOT sqlc.arg('with_files')::boolean OR note."fileIds" != '{}'::character varying[])
  AND (sqlc.arg('with_renotes')::boolean OR (note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (note."renoteChannelId" IS NULL OR NOT (note."renoteChannelId" = ANY(sqlc.arg('muted_channels')::text[])))
  AND note.id > COALESCE(sqlc.narg('since_id')::text, '')
  AND note.id < COALESCE(sqlc.narg('until_id')::text, 'zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz')
ORDER BY note.id DESC
LIMIT sqlc.arg('limit');

-- name: TimelineUserListAscending :many
SELECT note.*
FROM note
JOIN user_list_membership AS membership ON membership."userId" = note."userId"
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE membership."userListId" = sqlc.arg('list_id')::text
  AND note."channelId" IS NULL
  AND (
    note."replyId" IS NULL
    OR note."replyUserId" = note."userId"
    OR note."replyUserId" = sqlc.arg('me_id')::text
    OR membership."withReplies" = TRUE
  )
  AND (
    note.visibility IN ('public', 'home')
    OR note."userId" = sqlc.arg('me_id')::text
    OR sqlc.arg('me_id')::text = ANY(note."visibleUserIds")
    OR sqlc.arg('me_id')::text = ANY(note."mentions")
    OR (note.visibility = 'followers' AND (
      note."userId" IN (SELECT "followeeId" FROM following WHERE "followerId" = sqlc.arg('me_id')::text)
      OR note."replyUserId" = sqlc.arg('me_id')::text
    ))
  )
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."userId" AND u."isSuspended" = TRUE)
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."replyUserId" AND u."isSuspended" = TRUE)
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = renote."userId" AND u."isSuspended" = TRUE)
  AND (
    (note."userId" IS NULL OR note."userId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.arg('me_id')::text))
    AND (note."replyUserId" IS NULL OR note."replyUserId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.arg('me_id')::text))
    AND (note."renoteUserId" IS NULL OR note."renoteUserId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.arg('me_id')::text))
    AND (renote."userId" IS NULL OR renote."userId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.arg('me_id')::text))
    AND (note."userId" IS NULL OR note."userId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.arg('me_id')::text))
    AND (note."replyUserId" IS NULL OR note."replyUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.arg('me_id')::text))
    AND (note."renoteUserId" IS NULL OR note."renoteUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.arg('me_id')::text))
    AND (renote."userId" IS NULL OR renote."userId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.arg('me_id')::text))
    AND (renote."replyUserId" IS NULL OR renote."replyUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.arg('me_id')::text))
    AND (renote."renoteUserId" IS NULL OR renote."renoteUserId" NOT IN (SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.arg('me_id')::text))
  )
  AND (
    (note."renoteId" IS NOT NULL AND note.text IS NULL AND note."userId" NOT IN (SELECT "muteeId" FROM renote_muting WHERE "muterId" = sqlc.arg('me_id')::text))
    OR note."renoteId" IS NULL
    OR note.text IS NOT NULL
  )
  AND (sqlc.arg('include_my_renotes')::boolean OR (note."userId" != sqlc.arg('me_id')::text OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (sqlc.arg('include_renoted_my_notes')::boolean OR (note."renoteUserId" != sqlc.arg('me_id')::text OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (sqlc.arg('include_local_renotes')::boolean OR (note."renoteUserHost" IS NOT NULL OR note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (NOT sqlc.arg('with_files')::boolean OR note."fileIds" != '{}'::character varying[])
  AND (sqlc.arg('with_renotes')::boolean OR (note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE))
  AND (note."renoteChannelId" IS NULL OR NOT (note."renoteChannelId" = ANY(sqlc.arg('muted_channels')::text[])))
  AND note.id > COALESCE(sqlc.narg('since_id')::text, '')
  AND note.id < COALESCE(sqlc.narg('until_id')::text, 'zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz')
ORDER BY note.id ASC
LIMIT sqlc.arg('limit');
