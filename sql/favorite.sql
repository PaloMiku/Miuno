-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The favorites of the accounts: the notes an account marked as a favorite.
--
-- The upstream implementation lives in
-- packages/backend/src/models/NoteFavorite.ts and in the endpoints of the
-- notes. The list of the favorites is paginated, and the direction of the
-- pagination depends on which end of the list the caller asked for, so the
-- two directions are two queries rather than one query whose order is built
-- at runtime.

-- name: NoteFavoriteCreate :exec
INSERT INTO note_favorite (id, "userId", "noteId")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('note_id'));

-- name: NoteFavoriteDelete :exec
DELETE FROM note_favorite
WHERE "userId" = sqlc.arg('user_id') AND "noteId" = sqlc.arg('note_id');

-- name: NoteFavoriteExists :one
SELECT EXISTS (
  SELECT 1 FROM note_favorite
  WHERE "userId" = sqlc.arg('user_id') AND "noteId" = sqlc.arg('note_id')
);

-- name: NoteFavoriteNoteIDs :many
SELECT "noteId" FROM note_favorite
WHERE "userId" = sqlc.arg('user_id')
  AND "noteId" = ANY(sqlc.arg('note_ids')::text[]);

-- name: NoteFavoriteList :many
SELECT id, "userId", "noteId"
FROM note_favorite
WHERE "userId" = sqlc.arg('user_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: NoteFavoriteListAsc :many
SELECT id, "userId", "noteId"
FROM note_favorite
WHERE "userId" = sqlc.arg('user_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id ASC
LIMIT sqlc.arg('limit');

-- name: NoteFavoriteCreateIfAbsent :exec
INSERT INTO note_favorite (id, "userId", "noteId")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('note_id'))
ON CONFLICT DO NOTHING;
