-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The reports of the abuse and the recipients of their notifications.
--
-- The upstream implementation lives in
-- packages/backend/src/core/AbuseReportService.ts and in
-- packages/backend/src/core/AbuseReportNotificationService.ts. A report that
-- is forwarded carries the mark after the delivery, and a recipient whose
-- account lost the moderator privilege is taken away from the database.

-- name: AbuseReportOfID :one
SELECT * FROM abuse_user_report WHERE id = sqlc.arg('id');

-- name: AbuseReportResolve :exec
UPDATE abuse_user_report
SET resolved = TRUE, "assigneeId" = sqlc.arg('assignee_id'), "resolvedAs" = sqlc.arg('resolved_as')
WHERE id = sqlc.arg('id');

-- name: AbuseReportForward :exec
UPDATE abuse_user_report SET forwarded = TRUE WHERE id = sqlc.arg('id');

-- name: AbuseReportSetModerationNote :exec
UPDATE abuse_user_report SET "moderationNote" = sqlc.arg('note')::text WHERE id = sqlc.arg('id');

-- name: AbuseRecipientOfID :one
SELECT id, "isActive", "updatedAt", name, method, "userId", "systemWebhookId"
FROM abuse_report_notification_recipient WHERE id = sqlc.arg('id');

-- name: AbuseRecipientCreate :exec
INSERT INTO abuse_report_notification_recipient
  (id, "isActive", "updatedAt", name, method, "userId", "systemWebhookId")
VALUES (sqlc.arg('id'), sqlc.arg('is_active'), now(), sqlc.arg('name'), sqlc.arg('method'), sqlc.arg('user_id'), sqlc.arg('system_webhook_id'));

-- name: AbuseRecipientUpdate :exec
UPDATE abuse_report_notification_recipient
SET "isActive" = sqlc.arg('is_active'), "updatedAt" = now(), name = sqlc.arg('name'), method = sqlc.arg('method'),
  "userId" = sqlc.arg('user_id'), "systemWebhookId" = sqlc.arg('system_webhook_id')
WHERE id = sqlc.arg('id');

-- name: AbuseRecipientDelete :exec
DELETE FROM abuse_report_notification_recipient WHERE id = sqlc.arg('id');

-- name: AbuseRecipientDeleteMany :exec
DELETE FROM abuse_report_notification_recipient WHERE id = ANY(sqlc.arg('ids')::text[]);

-- name: AbuseRecipientProfileEmail :one
SELECT email, "emailVerified" FROM user_profile WHERE "userId" = sqlc.arg('user_id');

-- name: AbuseModeratorIDs :many
SELECT DISTINCT assign."userId"
FROM role_assignment assign
JOIN role ON role.id = assign."roleId"
WHERE (role."isModerator" = TRUE OR role."isAdministrator" = TRUE)
  AND role.target = 'manual'
  AND (assign."expiresAt" IS NULL OR assign."expiresAt" > now());

-- name: AbuseRecipientList :many
SELECT id, "isActive", "updatedAt", name, method, "userId", "systemWebhookId"
FROM abuse_report_notification_recipient
WHERE (sqlc.narg('ids')::text[] IS NULL OR id = ANY(sqlc.narg('ids')::text[]))
  AND (
    sqlc.narg('methods')::text[] IS NULL
    OR (sqlc.narg('methods')::text[] IS NOT NULL AND (
      ('email' = ANY(sqlc.narg('methods')::text[]) AND "userId" IS NOT NULL)
      OR ('webhook' = ANY(sqlc.narg('methods')::text[]) AND "userId" IS NULL)
    ))
  )
ORDER BY id;

-- name: AbuseReportList :many
SELECT * FROM abuse_user_report
WHERE (sqlc.narg('resolved')::boolean IS NULL OR resolved = sqlc.narg('resolved')::boolean)
  AND (NOT sqlc.arg('reporter_local')::boolean OR "reporterHost" IS NULL)
  AND (NOT sqlc.arg('reporter_remote')::boolean OR "reporterHost" IS NOT NULL)
  AND (NOT sqlc.arg('target_user_local')::boolean OR "targetUserHost" IS NULL)
  AND (NOT sqlc.arg('target_user_remote')::boolean OR "targetUserHost" IS NOT NULL)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: AbuseReportListAsc :many
SELECT * FROM abuse_user_report
WHERE (sqlc.narg('resolved')::boolean IS NULL OR resolved = sqlc.narg('resolved')::boolean)
  AND (NOT sqlc.arg('reporter_local')::boolean OR "reporterHost" IS NULL)
  AND (NOT sqlc.arg('reporter_remote')::boolean OR "reporterHost" IS NOT NULL)
  AND (NOT sqlc.arg('target_user_local')::boolean OR "targetUserHost" IS NULL)
  AND (NOT sqlc.arg('target_user_remote')::boolean OR "targetUserHost" IS NOT NULL)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id ASC
LIMIT sqlc.arg('limit');
