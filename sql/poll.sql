-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The polls of the notes of the instance.
--
-- The upstream implementation lives in
-- packages/backend/src/core/PollService.ts and in the endpoints
-- packages/backend/src/server/api/endpoints/notes/polls. The count of a
-- choice grows when an account votes for it, and the array of the database
-- starts at one while the choice of the caller starts at nothing.

-- name: PollVoteCreate :exec
INSERT INTO poll_vote (id, "userId", "noteId", choice)
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('note_id'), sqlc.arg('choice'));

-- name: PollVoteCount :exec
UPDATE poll
SET votes[sqlc.arg('choice')::int + 1] = votes[sqlc.arg('choice')::int + 1] + 1
WHERE "noteId" = sqlc.arg('note_id') AND sqlc.arg('choice')::int >= 0;

-- name: PollRecommendation :many
SELECT poll."noteId" FROM poll
WHERE poll."userId" != sqlc.arg('user_id')
  AND poll."noteVisibility" = 'public'
  AND (poll."expiresAt" IS NULL OR poll."expiresAt" > now())
  AND poll."noteId" NOT IN (SELECT "noteId" FROM poll_vote WHERE "userId" = sqlc.arg('user_id'))
  AND poll."userId" NOT IN (SELECT "muteeId" FROM muting WHERE "muterId" = sqlc.arg('user_id'))
  AND (NOT sqlc.arg('exclude_channels')::boolean OR poll."channelId" IS NULL)
ORDER BY poll."noteId" DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: NoteOfIDs :many
SELECT * FROM note WHERE id = ANY(sqlc.arg('ids')::text[]) ORDER BY id DESC;

-- name: PollOfNote :one
SELECT * FROM poll WHERE "noteId" = sqlc.arg('note_id');

-- name: PollVoteChoices :many
SELECT choice FROM poll_vote WHERE "noteId" = sqlc.arg('note_id') AND "userId" = sqlc.arg('user_id');
