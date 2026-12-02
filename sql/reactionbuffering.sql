-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The writing down of the buffered changes of the reactions of the notes.
--
-- The upstream implementation lives in
-- packages/backend/src/core/ReactionsBufferingService.ts. The upstream
-- backend writes each reaction of a note in a query of its own; the port
-- writes them all in one query, for the buffer of a note holds the change
-- of every reaction of it.
--
-- The change of a reaction is the number the note holds plus the change
-- the buffer holds, and the reaction that the note does not hold yet
-- counts from nothing.

-- name: NoteApplyReactionDeltas :execrows
UPDATE note SET
  reactions = reactions || (
    SELECT jsonb_object_agg(e.key, to_jsonb(COALESCE((reactions->>e.key)::int, 0) + (e.value)::int))
    FROM jsonb_each_text(sqlc.arg('deltas')::jsonb) AS e(key, value)
  ),
  "reactionAndUserPairCache" = sqlc.arg('pairs')::text[]
WHERE id = sqlc.arg('id');
