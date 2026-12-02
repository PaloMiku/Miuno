-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The tickets the accounts of the instance open with the staff.
--
-- The upstream implementation lives in
-- packages/backend/src/server/api/endpoints/... and in the page of the
-- support the frontend serves. A ticket is a talk of an account with the
-- staff: the words of it are the messages, and the files of the drive that
-- hang on it name the files the account picked.

-- name: TicketCreate :exec
INSERT INTO ticket (id, "userId", title, category, priority, state, "createdAt", "updatedAt")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('title'), sqlc.arg('category'), sqlc.arg('priority'), sqlc.arg('state'), sqlc.arg('now'), sqlc.arg('now'));

-- name: TicketMessageCreate :exec
INSERT INTO ticket_message (id, "ticketId", "userId", "isStaff", body, "createdAt")
VALUES (sqlc.arg('id'), sqlc.arg('ticket_id'), sqlc.arg('user_id'), sqlc.arg('is_staff'), sqlc.arg('body'), sqlc.arg('now'));

-- name: TicketSetState :exec
UPDATE ticket SET state = sqlc.arg('state'), "updatedAt" = sqlc.arg('now') WHERE id = sqlc.arg('id');

-- name: TicketSetPriority :exec
UPDATE ticket SET priority = sqlc.arg('priority'), "updatedAt" = sqlc.arg('now') WHERE id = sqlc.arg('id');

-- name: TicketOfFileDelete :exec
DELETE FROM ticket_drive_file WHERE "ticketId" = sqlc.arg('ticket_id') AND "fileId" = sqlc.arg('file_id');

-- name: TicketMessagesDelete :exec
DELETE FROM ticket_message WHERE "ticketId" = sqlc.arg('ticket_id');

-- name: TicketFilesDelete :exec
DELETE FROM ticket_drive_file WHERE "ticketId" = sqlc.arg('ticket_id');

-- name: TicketDelete :exec
DELETE FROM ticket WHERE id = sqlc.arg('id');

-- name: TicketAttachments :many
SELECT id, "ticketId", "fileId", "userId", "createdAt"
FROM ticket_drive_file WHERE "ticketId" = sqlc.arg('ticket_id') ORDER BY id;

-- name: TicketAttachmentCount :one
SELECT count(*) FROM ticket_drive_file WHERE "ticketId" = sqlc.arg('ticket_id');

-- name: DriveFileCountOfOwner :one
SELECT count(*) FROM drive_file WHERE id = ANY(sqlc.arg('ids')::text[]) AND "userId" = sqlc.arg('user_id');

-- name: TicketAttachmentCreate :exec
INSERT INTO ticket_drive_file (id, "ticketId", "fileId", "userId", "createdAt")
VALUES (sqlc.arg('id'), sqlc.arg('ticket_id'), sqlc.arg('file_id'), sqlc.arg('user_id'), sqlc.arg('now'))
ON CONFLICT ("ticketId", "fileId") DO NOTHING;

-- name: TicketOfID :one
SELECT * FROM ticket WHERE id = sqlc.arg('id');

-- name: TicketMessages :many
SELECT id, "ticketId", "userId", "isStaff", body, "createdAt"
FROM ticket_message WHERE "ticketId" = sqlc.arg('ticket_id') ORDER BY id;

-- name: TicketListOfUser :many
SELECT t.id, t."userId", t.title, t.category, t.priority, t.state, t."createdAt", t."updatedAt",
	(SELECT count(*) FROM ticket_message m WHERE m."ticketId" = t.id) AS "messageCount"
FROM ticket t
WHERE t."userId" = sqlc.arg('user_id')
  AND (sqlc.narg('state')::text IS NULL OR t.state = sqlc.narg('state')::text)
ORDER BY t."updatedAt" DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: TicketListOfStaff :many
SELECT t.id, t."userId", t.title, t.category, t.priority, t.state, t."createdAt", t."updatedAt",
	(SELECT count(*) FROM ticket_message m WHERE m."ticketId" = t.id) AS "messageCount"
FROM ticket t
WHERE (sqlc.narg('state')::text IS NULL OR t.state = sqlc.narg('state')::text)
ORDER BY CASE t.priority
    WHEN 'urgent' THEN 0
    WHEN 'high' THEN 1
    WHEN 'medium' THEN 2
    WHEN 'low' THEN 3
    ELSE 4 END, t."updatedAt" DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');
