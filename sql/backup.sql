-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The data an account exports.
--
-- The upstream implementation lives in the export processor services of
-- packages/backend/src/core and in the endpoint of the export
-- (packages/backend/src/server/api/endpoints/i/export). Every list is read in
-- the order the rows were made, which is the order the identifiers hold.

-- name: BackupMutedIDs :many
SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.arg('user_id')::text;

-- name: BackupFollowing :many
SELECT f."followeeId", u.username, u.host, u."updatedAt", f."withReplies"
FROM following f
JOIN "user" u ON u.id = f."followeeId"
WHERE f."followerId" = sqlc.arg('user_id')::text
ORDER BY f.id ASC;

-- name: BackupBlocking :many
SELECT u.username, u.host
FROM blocking b
JOIN "user" u ON u.id = b."blockeeId"
WHERE b."blockerId" = sqlc.arg('user_id')::text
ORDER BY b.id ASC;

-- name: BackupMuting :many
SELECT u.username, u.host
FROM muting m
JOIN "user" u ON u.id = m."muteeId"
WHERE m."muterId" = sqlc.arg('user_id')::text AND m."expiresAt" IS NULL
ORDER BY m.id ASC;

-- name: BackupNotes :many
SELECT * FROM note WHERE "userId" = sqlc.arg('user_id')::text ORDER BY id ASC;

-- name: BackupFavorites :many
SELECT note_favorite.id, note_favorite."noteId"
FROM note_favorite
JOIN note ON note.id = note_favorite."noteId"
WHERE note_favorite."userId" = sqlc.arg('user_id')::text
  AND (
    note.visibility IN ('public', 'home')
    OR note."userId" = sqlc.arg('user_id')::text
    OR sqlc.arg('user_id')::text = ANY(note."visibleUserIds")
    OR sqlc.arg('user_id')::text = ANY(note.mentions)
    OR (note.visibility = 'followers' AND (
      note."userId" IN (SELECT "followeeId" FROM following WHERE "followerId" = sqlc.arg('user_id')::text)
      OR note."replyUserId" = sqlc.arg('user_id')::text
    ))
  )
ORDER BY note_favorite.id ASC;
