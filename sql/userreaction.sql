-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The reactions the accounts give to the notes.
--
-- The upstream implementation lives in
-- packages/backend/src/server/api/endpoints/users/reactions.ts and in the
-- QueryService of the upstream backend.
--
-- The notes the caller may not see are left out of the list, and the notes
-- that belong to an account that blocked the caller or that the caller
-- muted are left out as well. The condition of the visibility is written
-- once and holds both cases: the condition of a visitor is the condition
-- of a caller who is nobody, and the identifier of the caller is nothing
-- for a visitor, so the conditions of the two cases are the same.

-- name: NoteReactionList :many
SELECT reaction.id, reaction."userId", reaction."noteId", reaction.reaction
FROM note_reaction AS reaction
INNER JOIN note ON note.id = reaction."noteId"
WHERE reaction."userId" = sqlc.arg('user_id')
  AND (
    sqlc.narg('me_id')::text IS NOT NULL
    OR sqlc.narg('visitor_ugc')::text IS DISTINCT FROM 'none'
  )
  AND (
    sqlc.narg('me_id')::text IS NOT NULL
    OR note.visibility IN ('public', 'home')
  )
  AND (
    note.visibility IN ('public', 'home')
    OR note."userId" = sqlc.narg('me_id')::text
    OR sqlc.narg('me_id')::text = ANY(note."visibleUserIds")
    OR sqlc.narg('me_id')::text = ANY(note.mentions)
    OR (note.visibility = 'followers' AND (
      note."userId" IN (SELECT "followeeId" FROM following WHERE "followerId" = sqlc.narg('me_id')::text)
      OR note."replyUserId" = sqlc.narg('me_id')::text
    ))
  )
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."userId" AND u."isSuspended" = TRUE)
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."replyUserId" AND u."isSuspended" = TRUE)
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."renoteUserId" AND u."isSuspended" = TRUE)
  AND (sqlc.narg('since_id')::text IS NULL OR reaction.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR reaction.id < sqlc.narg('until_id')::text)
ORDER BY reaction.id DESC
LIMIT sqlc.arg('limit');

-- name: NoteReactionListAsc :many
SELECT reaction.id, reaction."userId", reaction."noteId", reaction.reaction
FROM note_reaction AS reaction
INNER JOIN note ON note.id = reaction."noteId"
WHERE reaction."userId" = sqlc.arg('user_id')
  AND (
    sqlc.narg('me_id')::text IS NOT NULL
    OR sqlc.narg('visitor_ugc')::text IS DISTINCT FROM 'none'
  )
  AND (
    sqlc.narg('me_id')::text IS NOT NULL
    OR note.visibility IN ('public', 'home')
  )
  AND (
    note.visibility IN ('public', 'home')
    OR note."userId" = sqlc.narg('me_id')::text
    OR sqlc.narg('me_id')::text = ANY(note."visibleUserIds")
    OR sqlc.narg('me_id')::text = ANY(note.mentions)
    OR (note.visibility = 'followers' AND (
      note."userId" IN (SELECT "followeeId" FROM following WHERE "followerId" = sqlc.narg('me_id')::text)
      OR note."replyUserId" = sqlc.narg('me_id')::text
    ))
  )
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."userId" AND u."isSuspended" = TRUE)
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."replyUserId" AND u."isSuspended" = TRUE)
  AND NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = note."renoteUserId" AND u."isSuspended" = TRUE)
  AND (sqlc.narg('since_id')::text IS NULL OR reaction.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR reaction.id < sqlc.narg('until_id')::text)
ORDER BY reaction.id ASC
LIMIT sqlc.arg('limit');

-- name: BlockingBlockerIDs :many
SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.arg('user_id');

-- name: MutingMuteeIDs :many
SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.arg('user_id');
