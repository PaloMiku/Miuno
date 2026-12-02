-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The notes of the instance.
--
-- The upstream implementation lives in
-- packages/backend/src/core/NoteCreateService.ts, NoteDeleteService.ts,
-- NoteEditService.ts and NoteEntityService.ts.

-- name: NoteOfIDAndUser :one
SELECT * FROM note WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id');

-- name: NoteOfID :one
SELECT * FROM note WHERE id = sqlc.arg('id');

-- name: NoteCreate :exec
INSERT INTO note (
  id, "replyId", "renoteId", text, cw, "userId", "localOnly",
  visibility, "fileIds", "attachedFileTypes", "visibleUserIds",
  mentions, emojis, tags, "hasPoll", "replyUserId", "renoteUserId",
  "channelId", "threadId", "reactionAcceptance", "renoteChannelId",
  uri, url, "userHost", "replyUserHost", "renoteUserHost",
  "mentionedRemoteUsers"
) VALUES (
  sqlc.arg('id'), sqlc.narg('reply_id')::text, sqlc.narg('renote_id')::text,
  sqlc.narg('text')::text, sqlc.narg('cw')::text, sqlc.arg('user_id'), sqlc.arg('local_only'),
  sqlc.arg('visibility')::note_visibility_enum, sqlc.arg('file_ids')::varchar[],
  sqlc.arg('attached_file_types')::varchar[], sqlc.arg('visible_user_ids')::varchar[],
  sqlc.arg('mentions')::varchar[], sqlc.arg('emojis')::varchar[], sqlc.arg('tags')::varchar[],
  sqlc.arg('has_poll')::boolean, sqlc.narg('reply_user_id')::text, sqlc.narg('renote_user_id')::text,
  sqlc.narg('channel_id')::text,
  sqlc.narg('thread_id')::text, sqlc.narg('reaction_acceptance')::text,
  sqlc.narg('renote_channel_id')::text, sqlc.narg('uri')::text, sqlc.narg('url')::text,
  sqlc.narg('user_host')::text, sqlc.narg('reply_user_host')::text, sqlc.narg('renote_user_host')::text,
  sqlc.arg('mentioned_remote_users')::jsonb
);

-- name: NotePollCreate :exec
INSERT INTO poll (
  "noteId", "expiresAt", multiple, choices, votes,
  "noteVisibility", "userId", "channelId", "userHost"
) VALUES (
  sqlc.arg('note_id'), sqlc.narg('expires_at')::timestamptz, sqlc.arg('multiple')::boolean,
  sqlc.arg('choices')::varchar[], sqlc.arg('votes')::integer[],
  sqlc.arg('note_visibility')::poll_notevisibility_enum, sqlc.arg('user_id'),
  sqlc.narg('channel_id')::text, sqlc.narg('user_host')::text
);

-- name: NotePollsOfNotes :many
SELECT * FROM poll WHERE "noteId" = ANY(sqlc.arg('note_ids')::text[]);

-- name: NotePollDelete :exec
DELETE FROM poll WHERE "noteId" = sqlc.arg('note_id');

-- name: NotePollVotesOfUser :many
SELECT "noteId", choice FROM poll_vote
WHERE "userId" = sqlc.arg('user_id')::text AND "noteId" = ANY(sqlc.arg('note_ids')::text[]);

-- name: NoteReactionsOfUser :many
SELECT "noteId", reaction FROM note_reaction
WHERE "userId" = sqlc.arg('user_id')::text AND "noteId" = ANY(sqlc.arg('note_ids')::text[]);

-- name: NoteEditCreate :exec
INSERT INTO note_edit (id, "noteId", text, cw, "fileIds", "updatedAt")
VALUES (
  sqlc.arg('id'), sqlc.arg('note_id'), sqlc.narg('text')::text, sqlc.narg('cw')::text,
  sqlc.arg('file_ids')::varchar[], sqlc.arg('updated_at')::timestamptz
);

-- name: NoteEditsOfNote :many
SELECT * FROM note_edit
WHERE "noteId" = sqlc.arg('note_id')
ORDER BY "updatedAt" DESC, id DESC;

-- name: NoteEditApply :exec
UPDATE note SET
  text = sqlc.narg('text')::text,
  cw = sqlc.narg('cw')::text,
  "fileIds" = sqlc.arg('file_ids')::varchar[],
  "attachedFileTypes" = sqlc.arg('attached_file_types')::varchar[],
  mentions = sqlc.arg('mentions')::varchar[],
  emojis = sqlc.arg('emojis')::varchar[],
  tags = sqlc.arg('tags')::varchar[],
  "hasPoll" = sqlc.arg('has_poll')::boolean,
  "mentionedRemoteUsers" = sqlc.arg('mentioned_remote_users')::jsonb,
  "updatedAt" = sqlc.arg('updated_at')::timestamptz
WHERE id = sqlc.arg('id');

-- name: NoteRemoteEditApply :exec
UPDATE note SET
  text = sqlc.narg('text')::text,
  cw = sqlc.narg('cw')::text,
  "updatedAt" = sqlc.arg('updated_at')::timestamptz
WHERE id = sqlc.arg('id');

-- name: NoteRemoteArticleEditApply :execrows
UPDATE note SET
  text = sqlc.narg('text')::text,
  cw = sqlc.narg('cw')::text,
  visibility = sqlc.arg('visibility')::note_visibility_enum,
  "visibleUserIds" = sqlc.arg('visible_user_ids')::varchar[],
  "updatedAt" = sqlc.arg('updated_at')::timestamptz
WHERE id = sqlc.arg('id') AND "userHost" IS NOT NULL
  AND ("updatedAt" IS NULL OR "updatedAt" < sqlc.arg('updated_at')::timestamptz);

-- name: NoteRepliesCountIncrease :exec
UPDATE note SET "repliesCount" = "repliesCount" + 1 WHERE id = sqlc.arg('id');

-- name: NoteRepliesCountDecrease :exec
UPDATE note SET "repliesCount" = "repliesCount" - 1 WHERE id = sqlc.arg('id');

-- name: NoteRenoteCountIncrease :exec
UPDATE note SET "renoteCount" = "renoteCount" + 1 WHERE id = sqlc.arg('id');

-- name: NoteRenoteCountDecrease :exec
UPDATE note SET "renoteCount" = "renoteCount" - 1
WHERE id = sqlc.arg('id')::text AND "renoteCount" > 0;

-- name: NoteDelete :execrows
DELETE FROM note WHERE id = sqlc.arg('id')::text AND "userId" = sqlc.arg('user_id')::text;

-- name: NoteRenotesOfUser :many
SELECT * FROM note WHERE "userId" = sqlc.arg('user_id')::text AND "renoteId" = sqlc.arg('renote_id')::text;

-- name: NoteMentionedRemoteUsers :many
SELECT u.id, u.username, u.host, u.uri, profile.url
FROM "user" u
LEFT JOIN user_profile profile ON profile."userId" = u.id
WHERE u.id = ANY(sqlc.arg('ids')::text[]) AND u.host IS NOT NULL;

-- name: NoteAuthorCountIncrease :exec
UPDATE "user" SET "notesCount" = "notesCount" + 1, "updatedAt" = now() WHERE id = sqlc.arg('id');


-- name: NoteUpdateArticleAnnouncement :one
UPDATE note SET
  text = sqlc.arg('text')::text,
  "updatedAt" = sqlc.arg('updated_at')::timestamptz,
  visibility = sqlc.arg('visibility')::note_visibility_enum
WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id')
RETURNING *;

-- name: NoteLockArticleAnnouncement :one
SELECT * FROM note
WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id')
FOR UPDATE;
