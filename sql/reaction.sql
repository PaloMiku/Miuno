-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The reactions the accounts give to the notes of the instance.
--
-- The upstream implementation lives in
-- packages/backend/src/core/ReactionsBufferingService.ts and in
-- packages/backend/src/core/NoteReactionService.ts. The count of a reaction
-- is written back when the buffering of the reactions is off, and the cache
-- of the pairs of the user and the reaction holds the reactions of the notes
-- that take few of them.

-- name: NoteReactionCreate :exec
INSERT INTO note_reaction (id, "userId", "noteId", reaction)
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('note_id'), sqlc.arg('reaction'));

-- name: NoteReactionDelete :exec
DELETE FROM note_reaction WHERE id = sqlc.arg('id');

-- name: NoteReactionOf :one
SELECT * FROM note_reaction WHERE "noteId" = sqlc.arg('note_id') AND "userId" = sqlc.arg('user_id');

-- name: NoteReactionCount :exec
UPDATE note
SET reactions = jsonb_set(
    reactions,
    ARRAY[$2::text],
    (COALESCE(reactions->>$2, '0')::int + $3::int)::text::jsonb
  ),
  "reactionAndUserPairCache" = CASE
    WHEN $3::int > 0 AND CARDINALITY("reactionAndUserPairCache") < $4::int
      THEN array_append("reactionAndUserPairCache", $5::text)
    WHEN $3::int < 0
      THEN array_remove("reactionAndUserPairCache", $5::text)
    ELSE "reactionAndUserPairCache"
  END
WHERE id = $1;

-- name: NoteReactionListOfNote :many
SELECT * FROM note_reaction
WHERE "noteId" = sqlc.arg('note_id')
  AND (sqlc.narg('reaction')::text IS NULL OR reaction = sqlc.narg('reaction')::text)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: NoteReactionBlocked :one
SELECT EXISTS (SELECT 1 FROM blocking WHERE "blockerId" = sqlc.arg('blocker_id') AND "blockeeId" = sqlc.arg('blockee_id'));
