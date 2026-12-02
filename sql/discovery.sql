-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The feed of the discovery of the instance.
--
-- The upstream backend has no such feed: it answers the notes of the instance
-- with the timelines, and the notes the instance highlights with the
-- `notes/featured` endpoint. The port adds a feed that is read on its own, so
-- that the client of the instance can offer one page of discovery that holds
-- the notes of every view of it.
--
-- The rules of the visibility, of the muted accounts and of the blocked
-- accounts are the ones of the lists of notes of the upstream backend, and
-- they live in sql/notequery.sql. This file adds the three lists the discovery
-- needs: the candidates of the newest notes of a slice of the instance, the
-- notes the instance scores the hottest, and the notes of given identifiers.
--
-- The candidates of the newest notes are read without the place of the page:
-- the rules of the feed are held to the whole of the candidates, and the place
-- of the page is taken after them, so that the pages of the feed follow one
-- another without a gap and without a note that the rules left out.
--
-- The feed holds the notes that stand on their own: a reply is a part of a
-- conversation and a renote that carries no text of its own is a repetition,
-- and neither of them is a note that a reader of the discovery reads first.
--
-- The feed may be narrowed to a topic: the notes that carry the topic in
-- their hashtags. The topic is written as the name of the hashtag without the
-- number sign, the way the client of the instance writes it.

-- name: DiscoveryLatestCandidates :many
--
-- The candidates of the view of the newest notes are the notes the caller may
-- see, and they are read without the place of the page: the rules of the feed
-- are held to the whole of the candidates, and the place of the page is taken
-- after them, so that the pages of the feed follow one another without a gap.
SELECT note.id,
       note."userId",
       note."userHost",
       md5(COALESCE(note.text, '')) AS "textKey"
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE note.visibility = 'public'
  AND note."replyId" IS NULL
  AND note."channelId" IS NULL
  AND (note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE)
  AND (
    sqlc.narg('origin')::text IS NULL
    OR (sqlc.narg('origin')::text = 'local' AND note."userHost" IS NULL)
    OR (sqlc.narg('origin')::text = 'remote' AND note."userHost" IS NOT NULL)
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
  AND (sqlc.narg('tag')::text IS NULL OR sqlc.narg('tag')::text = ANY(note.tags))
ORDER BY note.id DESC
LIMIT sqlc.arg('candidates');

-- name: DiscoveryHotNotes :many
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE note.visibility = 'public'
  AND note."replyId" IS NULL
  AND note."channelId" IS NULL
  AND (note.text IS NOT NULL OR note."fileIds" != '{}'::character varying[] OR note."hasPoll" = TRUE)
  AND note.id >= sqlc.arg('since_id')::text
  AND (sqlc.narg('tag')::text IS NULL OR sqlc.narg('tag')::text = ANY(note.tags))
  AND (
    sqlc.narg('origin')::text IS NULL
    OR (sqlc.narg('origin')::text = 'local' AND note."userHost" IS NULL)
    OR (sqlc.narg('origin')::text = 'remote' AND note."userHost" IS NOT NULL)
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
ORDER BY
  (
    CASE
      WHEN note.id >= sqlc.arg('bucket_0')::text THEN sqlc.arg('weight_0')::double precision
      WHEN note.id >= sqlc.arg('bucket_1')::text THEN sqlc.arg('weight_1')::double precision
      WHEN note.id >= sqlc.arg('bucket_2')::text THEN sqlc.arg('weight_2')::double precision
      WHEN note.id >= sqlc.arg('bucket_3')::text THEN sqlc.arg('weight_3')::double precision
      ELSE 0::double precision
    END
  )
  * (
    COALESCE((SELECT SUM((entry.value)::int) FROM jsonb_each(CASE WHEN jsonb_typeof(note.reactions) = 'object' THEN note.reactions ELSE '{}'::jsonb END) AS entry(key, value)), 0) * 3
    + note."renoteCount" * 2
    + note."repliesCount"
    + (CASE WHEN note.text IS NOT NULL AND length(note.text) >= 20 THEN 1 ELSE 0 END)
    + (CASE WHEN note."fileIds" != '{}'::character varying[] THEN 1 ELSE 0 END)
    + (CASE WHEN note."hasPoll" = TRUE THEN 1 ELSE 0 END)
  ) DESC,
  note.id DESC
LIMIT sqlc.arg('limit');

-- name: DiscoveryPageOfIDs :many
--
-- The page of the view of the newest notes is a part of the notes that the
-- rules of the feed held, and the place of the page is taken here, after the
-- rules, so that the pages of the feed follow one another without a gap.
SELECT note.*
FROM note
WHERE note.id = ANY(sqlc.arg('ids')::text[])
  AND (sqlc.narg('since_id')::text IS NULL OR note.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR note.id < sqlc.narg('until_id')::text)
ORDER BY note.id DESC
LIMIT sqlc.arg('limit');

-- name: DiscoveryNotesOfIDs :many
--
-- The notes of the given identifiers are read for the two views that are ranked
-- by the instance and not by their identifiers: the view of the notes the
-- instance highlights and the view of the newest notes.
--
-- The rules of the muted accounts and of the blocked accounts are held here as
-- well, because the ranking of the instance holds the notes of every account
-- and not only the notes the caller may read.
SELECT note.*
FROM note
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE note.id = ANY(sqlc.arg('ids')::text[])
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
  );
