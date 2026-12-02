-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The webhooks of the accounts.
--
-- The upstream implementation lives in
-- packages/backend/src/core/WebhookService.ts and in the endpoints
-- packages/backend/src/server/api/endpoints/i/webhooks.
--
-- The events a webhook asks for are a list, and a list that the caller
-- gives is a list that is empty when the caller gives none: the flag of
-- the events tells the two apart.

-- name: WebhookCreate :exec
INSERT INTO webhook (id, "userId", name, "on", url, secret, active)
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('name'), sqlc.arg('on')::text[],
        sqlc.arg('url'), sqlc.arg('secret'), sqlc.arg('active'));

-- name: WebhookUpdate :exec
UPDATE webhook SET
  name = COALESCE(sqlc.narg('name')::text, name),
  url = COALESCE(sqlc.narg('url')::text, url),
  secret = COALESCE(sqlc.narg('secret')::text, secret),
  "on" = CASE WHEN sqlc.arg('on_given')::boolean THEN sqlc.arg('on')::text[] ELSE "on" END,
  active = COALESCE(sqlc.narg('active')::boolean, active)
WHERE id = sqlc.arg('id');

-- name: WebhookDelete :exec
DELETE FROM webhook WHERE id = sqlc.arg('id');

-- name: WebhookCountByUser :one
SELECT count(*) FROM webhook WHERE "userId" = sqlc.arg('user_id');

-- name: WebhookOf :one
SELECT * FROM webhook WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id');

-- name: WebhookList :many
SELECT * FROM webhook WHERE "userId" = sqlc.arg('user_id') ORDER BY id;

-- name: WebhookRecordDelivery :exec
UPDATE webhook SET "latestSentAt" = sqlc.arg('latest_sent_at'), "latestStatus" = sqlc.arg('latest_status')
WHERE id = sqlc.arg('id');
