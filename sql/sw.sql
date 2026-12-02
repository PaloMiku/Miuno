-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The subscriptions of the browsers of the accounts.
--
-- The upstream implementation lives in
-- packages/backend/src/core/PushNotificationService.ts. The account is only
-- used when it is not empty, so that a browser may take the subscriptions of
-- every account it holds away.

-- name: SwSubscriptionOf :one
SELECT * FROM sw_subscription
WHERE "userId" = sqlc.arg('user_id') AND endpoint = sqlc.arg('endpoint')
  AND auth = sqlc.arg('auth') AND publickey = sqlc.arg('public_key');

-- name: SwSubscriptionOfEndpoint :one
SELECT * FROM sw_subscription
WHERE "userId" = sqlc.arg('user_id') AND endpoint = sqlc.arg('endpoint');

-- name: SwSubscriptionAll :many
SELECT * FROM sw_subscription
WHERE endpoint = sqlc.arg('endpoint') AND auth = sqlc.arg('auth') AND publickey = sqlc.arg('public_key')
  AND (sqlc.narg('user_id')::text IS NULL OR "userId" = sqlc.narg('user_id')::text);

-- name: SwSubscriptionOfUser :many
SELECT * FROM sw_subscription WHERE "userId" = sqlc.arg('user_id');

-- name: SwSubscriptionCreate :exec
INSERT INTO sw_subscription (id, "userId", endpoint, auth, publickey, "sendReadMessage")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('endpoint'),
        sqlc.arg('auth'), sqlc.arg('public_key'), sqlc.arg('send_read_message'));

-- name: SwSubscriptionUpdate :exec
UPDATE sw_subscription SET "sendReadMessage" = sqlc.arg('send_read_message') WHERE id = sqlc.arg('id');

-- name: SwSubscriptionDelete :exec
DELETE FROM sw_subscription WHERE id = ANY(sqlc.arg('ids')::text[]);

-- name: UserStatusPresence :one
SELECT presence FROM user_status WHERE "userId" = sqlc.arg('user_id');
