-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The Plays of the accounts of the instance, and the marks of the accounts
-- that liked them.
--
-- The upstream implementation lives in packages/backend/src/core/FlashService.ts
-- and packages/backend/src/core/entities/FlashEntityService.ts. The two tables
-- come back with migrations/0057, which restores the shape they had before
-- they were dropped.
--
-- The moment a Play was made at is the moment of its identifier, and the
-- column `updatedAt` is the moment it was last written to: the lists are
-- paginated by the identifier, which is the one thing the table holds that
-- orders the Plays the way they were made.

-- name: FlashCreate :exec
INSERT INTO flash (id, "userId", "updatedAt", title, summary, script, permissions, visibility)
VALUES (
    sqlc.arg('id')::text,
    sqlc.arg('user_id')::text,
    sqlc.arg('moment'),
    sqlc.arg('title')::text,
    sqlc.arg('summary')::text,
    sqlc.arg('script')::text,
    sqlc.arg('permissions')::text[],
    sqlc.arg('visibility')::text
);

-- The properties a caller leaves out keep the value the Play has, which the
-- upstream endpoint reaches by spreading the parameters it was given over the
-- row.
-- name: FlashUpdate :exec
UPDATE flash SET
    "updatedAt" = sqlc.arg('moment'),
    title = COALESCE(sqlc.narg('title')::text, title),
    summary = COALESCE(sqlc.narg('summary')::text, summary),
    script = COALESCE(sqlc.narg('script')::text, script),
    permissions = COALESCE(sqlc.narg('permissions')::text[], permissions),
    visibility = COALESCE(sqlc.narg('visibility')::text, visibility)
WHERE id = sqlc.arg('id')::text;

-- name: FlashDelete :exec
DELETE FROM flash WHERE id = sqlc.arg('id')::text;

-- name: FlashOfID :one
SELECT * FROM flash WHERE id = sqlc.arg('id')::text;

-- The Plays of an account: the list of its own Plays holds the private ones
-- too, and the list anybody reads holds the public ones alone.
-- name: FlashesOfOwner :many
SELECT * FROM flash
WHERE "userId" = sqlc.arg('user_id')::text
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- name: FlashesPublicOfOwner :many
SELECT * FROM flash
WHERE "userId" = sqlc.arg('user_id')::text AND visibility = 'public'
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- The Plays the instance features are the ones somebody liked, most liked
-- first and most recently written first among the ones liked alike.
-- name: FlashesFeatured :many
SELECT * FROM flash
WHERE "likedCount" > 0 AND visibility = 'public'
ORDER BY "likedCount" DESC, "updatedAt" DESC, id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- The search keeps the Plays that hold every word of it in their title or
-- their summary. The words are patterns of the database, escaped by the
-- caller, and the Play has to hold all of them.
-- name: FlashesSearch :many
SELECT * FROM flash
WHERE visibility = 'public'
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
  AND (
    cardinality(sqlc.arg('search_words')::text[]) = 0
    OR NOT EXISTS (
      SELECT 1
      FROM unnest(sqlc.arg('search_words')::text[]) AS words(word)
      WHERE NOT (flash.title ILIKE word OR flash.summary ILIKE word)
    )
  )
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN id END DESC
LIMIT sqlc.arg('limit');

-- The marks of an account, paginated by the mark rather than by the Play, and
-- carrying the Play of each mark.
-- name: FlashLikesOfUser :many
SELECT sqlc.embed(flash), flash_like.id AS like_id
FROM flash_like
JOIN flash ON flash.id = flash_like."flashId"
WHERE flash_like."userId" = sqlc.arg('user_id')::text
  AND (sqlc.narg('since_id')::text IS NULL OR flash_like.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR flash_like.id < sqlc.narg('until_id')::text)
  AND (
    cardinality(sqlc.arg('search_words')::text[]) = 0
    OR NOT EXISTS (
      SELECT 1
      FROM unnest(sqlc.arg('search_words')::text[]) AS words(word)
      WHERE NOT (flash.title ILIKE word OR flash.summary ILIKE word)
    )
  )
ORDER BY
  CASE WHEN sqlc.arg('ascending')::boolean THEN flash_like.id END ASC,
  CASE WHEN NOT sqlc.arg('ascending')::boolean THEN flash_like.id END DESC
LIMIT sqlc.arg('limit');

-- name: FlashLikeOf :one
SELECT * FROM flash_like
WHERE "flashId" = sqlc.arg('flash_id')::text AND "userId" = sqlc.arg('user_id')::text;

-- name: FlashLikeCreate :exec
INSERT INTO flash_like (id, "userId", "flashId")
VALUES (sqlc.arg('id')::text, sqlc.arg('user_id')::text, sqlc.arg('flash_id')::text);

-- name: FlashLikeDelete :exec
DELETE FROM flash_like WHERE id = sqlc.arg('id')::text;

-- name: FlashLikeIDsOfUser :many
SELECT "flashId" FROM flash_like
WHERE "userId" = sqlc.arg('user_id')::text AND "flashId" = ANY(sqlc.arg('flash_ids')::text[]);

-- The count of the likes of a Play is kept beside the marks, the way the
-- upstream service keeps it: an account likes a Play once, so a mark that is
-- taken away may not count twice.
-- name: FlashLikedCountIncrement :exec
UPDATE flash SET "likedCount" = "likedCount" + 1 WHERE id = sqlc.arg('id')::text;

-- The count may not go below zero: a Play that an installation liked before
-- the feature was retired comes back with the count the column was made with,
-- and a removal that the column does not know about may not underflow it.
-- name: FlashLikedCountDecrement :exec
UPDATE flash SET "likedCount" = GREATEST("likedCount" - 1, 0) WHERE id = sqlc.arg('id')::text;
