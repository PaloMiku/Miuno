-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The drafts of the notes of the accounts of the instance.
--
-- The upstream implementation lives in the endpoints
-- packages/backend/src/server/api/endpoints/notes/drafts and in
-- packages/backend/src/core/PostScheduledNoteProcessorService.ts. A draft
-- that is scheduled for a moment is published by the queue of the instance,
-- and the draft is taken away when the note is published.

-- name: NoteDraftCreate :exec
INSERT INTO note_draft (id, "replyId", "renoteId", text, cw, "userId", "localOnly",
  "reactionAcceptance", visibility, "fileIds", "visibleUserIds", hashtag, "channelId",
  "hasPoll", "pollChoices", "pollMultiple", "pollExpiresAt", "pollExpiredAfter",
  "scheduledAt", "isActuallyScheduled")
VALUES (sqlc.arg('id'), sqlc.arg('reply_id'), sqlc.arg('renote_id'), sqlc.arg('text'), sqlc.arg('cw'), sqlc.arg('user_id'), sqlc.arg('local_only'),
  sqlc.arg('reaction_acceptance'), sqlc.arg('visibility'), sqlc.arg('file_ids'), sqlc.arg('visible_user_ids'), sqlc.arg('hashtag'), sqlc.arg('channel_id'),
  sqlc.arg('has_poll'), sqlc.arg('poll_choices'), sqlc.arg('poll_multiple'), sqlc.arg('poll_expires_at'), sqlc.arg('poll_expired_after'),
  sqlc.arg('scheduled_at'), sqlc.arg('is_actually_scheduled'));

-- name: NoteDraftUpdate :exec
--
-- The caller of the change names every field of the draft it wants
-- different. A field that is named as nothing is written as nothing, so the
-- change takes a field the caller cleared away; a field the caller does not
-- name at all stays as the row holds it. The flag of every field tells the
-- two apart.
UPDATE note_draft SET
  "replyId" = CASE WHEN sqlc.arg('given_reply_id')::boolean THEN sqlc.narg('reply_id')::text ELSE "replyId" END,
  "renoteId" = CASE WHEN sqlc.arg('given_renote_id')::boolean THEN sqlc.narg('renote_id')::text ELSE "renoteId" END,
  text = CASE WHEN sqlc.arg('given_text')::boolean THEN sqlc.narg('text')::text ELSE text END,
  cw = CASE WHEN sqlc.arg('given_cw')::boolean THEN sqlc.narg('cw')::text ELSE cw END,
  "localOnly" = CASE WHEN sqlc.arg('given_local_only')::boolean THEN sqlc.narg('local_only')::boolean ELSE "localOnly" END,
  "reactionAcceptance" = CASE WHEN sqlc.arg('given_reaction_acceptance')::boolean THEN sqlc.narg('reaction_acceptance')::text ELSE "reactionAcceptance" END,
  visibility = CASE WHEN sqlc.arg('given_visibility')::boolean THEN sqlc.narg('visibility')::note_draft_visibility_enum ELSE visibility END,
  "visibleUserIds" = CASE WHEN sqlc.arg('given_visible_user_ids')::boolean THEN sqlc.narg('visible_user_ids')::text[] ELSE "visibleUserIds" END,
  hashtag = CASE WHEN sqlc.arg('given_hashtag')::boolean THEN sqlc.narg('hashtag')::text ELSE hashtag END,
  "channelId" = CASE WHEN sqlc.arg('given_channel_id')::boolean THEN sqlc.narg('channel_id')::text ELSE "channelId" END,
  "fileIds" = CASE WHEN sqlc.arg('given_file_ids')::boolean THEN sqlc.narg('file_ids')::text[] ELSE "fileIds" END,
  "hasPoll" = CASE WHEN sqlc.arg('given_has_poll')::boolean THEN sqlc.narg('has_poll')::boolean ELSE "hasPoll" END,
  "pollChoices" = CASE WHEN sqlc.arg('given_poll_choices')::boolean THEN sqlc.narg('poll_choices')::text[] ELSE "pollChoices" END,
  "pollMultiple" = CASE WHEN sqlc.arg('given_poll_multiple')::boolean THEN sqlc.narg('poll_multiple')::boolean ELSE "pollMultiple" END,
  "pollExpiresAt" = CASE WHEN sqlc.arg('given_poll_expires_at')::boolean THEN sqlc.narg('poll_expires_at')::timestamptz ELSE "pollExpiresAt" END,
  "pollExpiredAfter" = CASE WHEN sqlc.arg('given_poll_expired_after')::boolean THEN sqlc.narg('poll_expired_after')::bigint ELSE "pollExpiredAfter" END,
  "scheduledAt" = CASE WHEN sqlc.arg('given_scheduled_at')::boolean THEN sqlc.narg('scheduled_at')::timestamptz ELSE "scheduledAt" END,
  "isActuallyScheduled" = CASE WHEN sqlc.arg('given_is_actually_scheduled')::boolean THEN sqlc.narg('is_actually_scheduled')::boolean ELSE "isActuallyScheduled" END
WHERE id = sqlc.arg('id');

-- name: NoteDraftDelete :exec
DELETE FROM note_draft WHERE id = sqlc.arg('id');

-- name: NoteDraftOfID :one
SELECT * FROM note_draft WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id');

-- name: NoteDraftCount :one
SELECT count(*) FROM note_draft WHERE "userId" = sqlc.arg('user_id');

-- name: NoteDraftCountScheduled :one
SELECT count(*) FROM note_draft
WHERE "userId" = sqlc.arg('user_id') AND "isActuallyScheduled" = TRUE;

-- name: NoteDraftList :many
SELECT * FROM note_draft
WHERE "userId" = sqlc.arg('user_id')
  AND (sqlc.narg('scheduled')::boolean IS NULL OR "isActuallyScheduled" = sqlc.narg('scheduled')::boolean)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: NoteDraftListAsc :many
SELECT * FROM note_draft
WHERE "userId" = sqlc.arg('user_id')
  AND (sqlc.narg('scheduled')::boolean IS NULL OR "isActuallyScheduled" = sqlc.narg('scheduled')::boolean)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id ASC
LIMIT sqlc.arg('limit');

-- name: NoteDraftOfIDAny :one
SELECT * FROM note_draft WHERE id = sqlc.arg('id');

-- name: NoteDraftClearSchedule :execrows
UPDATE note_draft
SET "isActuallyScheduled" = FALSE, "scheduledAt" = NULL
WHERE id = sqlc.arg('id')
  AND "isActuallyScheduled" = TRUE
  AND "scheduledAt" = sqlc.arg('scheduled_at');

-- name: NoteDraftDueScheduled :many
SELECT * FROM note_draft
WHERE "isActuallyScheduled" = TRUE
  AND "scheduledAt" IS NOT NULL
  AND "scheduledAt" <= now()
ORDER BY "scheduledAt" ASC
LIMIT sqlc.arg('limit');

-- name: DriveFileOfOwnerOrdered :many
SELECT * FROM drive_file
WHERE "userId" = sqlc.arg('user_id') AND id = ANY(sqlc.arg('ids')::text[])
ORDER BY array_position(sqlc.arg('ids')::text[], id);
