-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The webhooks of the system of the instance.
--
-- The upstream implementation lives in
-- packages/backend/src/core/SystemWebhookService.ts. Every property of a
-- system webhook is written, and the list of them keeps the webhooks that
-- listen to every event of the caller.

-- name: SystemWebhookCreate :exec
INSERT INTO system_webhook (id, "isActive", "updatedAt", "latestSentAt", "latestStatus",
                             name, "on", url, secret)
VALUES (sqlc.arg('id'), sqlc.arg('is_active'), sqlc.arg('updated_at'), NULL, NULL,
        sqlc.arg('name'), sqlc.arg('on')::text[], sqlc.arg('url'), sqlc.arg('secret'));

-- name: SystemWebhookUpdate :exec
UPDATE system_webhook
SET "updatedAt" = sqlc.arg('updated_at'), "isActive" = sqlc.arg('is_active'),
    name = sqlc.arg('name'), "on" = sqlc.arg('on')::text[],
    url = sqlc.arg('url'), secret = sqlc.arg('secret')
WHERE id = sqlc.arg('id');

-- name: SystemWebhookDelete :exec
DELETE FROM system_webhook WHERE id = sqlc.arg('id');

-- name: SystemWebhookOf :one
SELECT * FROM system_webhook WHERE id = sqlc.arg('id');

-- name: SystemWebhookList :many
SELECT * FROM system_webhook
WHERE (sqlc.narg('ids')::text[] IS NULL OR id = ANY(sqlc.narg('ids')::text[]))
  AND (sqlc.narg('is_active')::boolean IS NULL OR "isActive" = sqlc.narg('is_active')::boolean)
  AND (sqlc.narg('on')::text[] IS NULL OR sqlc.narg('on')::text[] <@ "on")
ORDER BY id;

-- name: SystemWebhookOfEvent :many
SELECT * FROM system_webhook
WHERE "isActive" = TRUE
  AND sqlc.arg('event')::text = ANY("on")
  AND NOT (id = ANY(sqlc.arg('excludes')::text[]))
ORDER BY id;

-- name: SystemWebhookRecordDelivery :exec
UPDATE system_webhook SET "latestSentAt" = sqlc.arg('latest_sent_at'), "latestStatus" = sqlc.arg('latest_status')
WHERE id = sqlc.arg('id');
