-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The clips of an account, the notes they hold and the clips an account marked
-- as favorites.
--
-- The upstream implementation lives in packages/backend/src/core/ClipService.ts
-- and packages/backend/src/core/entities/ClipEntityService.ts. The three tables
-- come back with migrations/0055, which restores the shape they had before
-- they were dropped.

-- name: ClipCountOfOwner :one
SELECT count(*) FROM clip WHERE "userId" = sqlc.arg('user_id');

-- name: ClipCreate :exec
INSERT INTO clip (id, "userId", name, "isPublic", description)
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('name'), sqlc.arg('is_public'), sqlc.narg('description'));

-- name: ClipUpdate :exec
UPDATE clip
SET name = COALESCE(sqlc.narg('name')::text, name),
    "isPublic" = COALESCE(sqlc.narg('is_public')::boolean, "isPublic"),
    description = sqlc.narg('description')::text
WHERE id = sqlc.arg('id');

-- name: ClipDelete :exec
DELETE FROM clip WHERE id = sqlc.arg('id');

-- name: ClipOfID :one
SELECT * FROM clip WHERE id = sqlc.arg('id');

-- name: ClipOfIDAndOwner :one
SELECT * FROM clip WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id');

-- name: ClipLastClippedAtSet :exec
UPDATE clip SET "lastClippedAt" = sqlc.arg('moment') WHERE id = sqlc.arg('id');

-- name: ClipsOfOwner :many
SELECT * FROM clip
WHERE "userId" = sqlc.arg('user_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: ClipsPublicOfOwner :many
SELECT * FROM clip
WHERE "userId" = sqlc.arg('user_id') AND "isPublic" = TRUE
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: ClipsPublicOfIDs :many
SELECT * FROM clip WHERE id = ANY(sqlc.arg('ids')::text[]) AND "isPublic" = TRUE;

-- name: ClipsOfOwnerForExport :many
SELECT * FROM clip
WHERE "userId" = sqlc.arg('user_id')
  AND (sqlc.narg('cursor')::text IS NULL OR id > sqlc.narg('cursor')::text)
ORDER BY id ASC
LIMIT sqlc.arg('limit');

-- name: ClipNoteCountOfClip :one
SELECT count(*) FROM clip_note WHERE "clipId" = sqlc.arg('clip_id');

-- name: ClipNoteCountsOfClips :many
SELECT "clipId", count(*)::bigint AS count FROM clip_note
WHERE "clipId" = ANY(sqlc.arg('clip_ids')::text[])
GROUP BY "clipId";

-- name: ClipNoteCreate :exec
INSERT INTO clip_note (id, "noteId", "clipId")
VALUES (sqlc.arg('id'), sqlc.arg('note_id'), sqlc.arg('clip_id'));

-- name: ClipNoteDelete :execrows
DELETE FROM clip_note WHERE "clipId" = sqlc.arg('clip_id') AND "noteId" = sqlc.arg('note_id');

-- name: ClipIDsOfNote :many
SELECT "clipId" FROM clip_note WHERE "noteId" = sqlc.arg('note_id');

-- name: ClipNoteOfClipAndNote :one
SELECT * FROM clip_note WHERE "clipId" = sqlc.arg('clip_id') AND "noteId" = sqlc.arg('note_id');

-- name: ClipFavoriteOf :one
SELECT * FROM clip_favorite WHERE "clipId" = sqlc.arg('clip_id') AND "userId" = sqlc.arg('user_id');

-- name: ClipFavoriteCreate :exec
INSERT INTO clip_favorite (id, "userId", "clipId")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('clip_id'));

-- name: ClipFavoriteDelete :exec
DELETE FROM clip_favorite WHERE id = sqlc.arg('id');

-- name: ClipFavoriteCountOfClip :one
SELECT count(*) FROM clip_favorite WHERE "clipId" = sqlc.arg('clip_id');

-- name: ClipFavoriteCountsOfClips :many
SELECT "clipId", count(*)::bigint AS count FROM clip_favorite
WHERE "clipId" = ANY(sqlc.arg('clip_ids')::text[])
GROUP BY "clipId";

-- name: ClipFavoriteIDsOfUser :many
SELECT "clipId" FROM clip_favorite
WHERE "userId" = sqlc.arg('user_id') AND "clipId" = ANY(sqlc.arg('clip_ids')::text[]);

-- name: ClipsFavoritedByUser :many
SELECT clip.*
FROM clip
JOIN clip_favorite ON clip_favorite."clipId" = clip.id
WHERE clip_favorite."userId" = sqlc.arg('user_id')
ORDER BY clip.id DESC;

-- name: ClipNotes :many
SELECT note.*
FROM note
JOIN clip_note ON clip_note."noteId" = note.id
LEFT JOIN note AS renote ON renote.id = note."renoteId"
WHERE clip_note."clipId" = sqlc.arg('clip_id')::text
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
  AND (
    cardinality(sqlc.arg('search_words')::text[]) = 0
    OR NOT EXISTS (
      SELECT 1
      FROM unnest(sqlc.arg('search_words')::text[]) AS words(word)
      WHERE NOT (note.text ILIKE word OR note.cw ILIKE word)
    )
  )
  AND (sqlc.narg('since_id')::text IS NULL OR note.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR note.id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN note.id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN note.id END DESC
LIMIT sqlc.arg('limit');

-- name: ClipNotesForExport :many
SELECT clip_note.id AS clip_note_id, clip_note."clipId" AS clip_id,
       sqlc.embed(note), sqlc.embed(author)
FROM clip_note
JOIN note ON note.id = clip_note."noteId"
JOIN "user" AS author ON author.id = note."userId"
WHERE clip_note."clipId" = sqlc.arg('clip_id')::text
  AND (sqlc.narg('cursor')::text IS NULL OR clip_note.id > sqlc.narg('cursor')::text)
  AND (
    note.visibility IN ('public', 'home')
    OR note."userId" = sqlc.arg('owner_id')::text
    OR sqlc.arg('owner_id')::text = ANY(note."visibleUserIds")
    OR sqlc.arg('owner_id')::text = ANY(note.mentions)
    OR (note.visibility = 'followers' AND (
      note."userId" IN (SELECT "followeeId" FROM following WHERE "followerId" = sqlc.arg('owner_id')::text)
      OR note."replyUserId" = sqlc.arg('owner_id')::text
    ))
  )
ORDER BY clip_note.id ASC
LIMIT sqlc.arg('limit');

-- name: NoteClippedCountIncrement :exec
UPDATE note SET "clippedCount" = "clippedCount" + 1 WHERE id = sqlc.arg('note_id');

-- The count may not go below zero: a note that an installation clipped before
-- the feature was retired comes back with the count the column was made with,
-- and a removal that the column does not know about may not underflow a
-- smallint.
-- name: NoteClippedCountDecrement :exec
UPDATE note SET "clippedCount" = GREATEST("clippedCount" - 1, 0) WHERE id = sqlc.arg('note_id');
