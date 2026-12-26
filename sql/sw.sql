-- SPDX-FileCopyrightText: Miuno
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
WHERE "userId" = sqlc.arg('user_id') AND endpoint = sqlc.arg('endpoint')
  AND (sqlc.narg('access_token_id')::text IS NULL OR "accessTokenId" = sqlc.narg('access_token_id')::text);

-- name: SwSubscriptionAll :many
SELECT * FROM sw_subscription
WHERE endpoint = sqlc.arg('endpoint') AND auth = sqlc.arg('auth') AND publickey = sqlc.arg('public_key')
  AND (sqlc.narg('user_id')::text IS NULL OR "userId" = sqlc.narg('user_id')::text);

-- name: SwSubscriptionOfUser :many
SELECT * FROM sw_subscription WHERE "userId" = sqlc.arg('user_id');

-- name: SwSubscriptionCreate :exec
INSERT INTO sw_subscription (id, "userId", endpoint, auth, publickey, "sendReadMessage", "accessTokenId")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('endpoint'),
        sqlc.arg('auth'), sqlc.arg('public_key'), sqlc.arg('send_read_message'),
        sqlc.narg('access_token_id')::text);

-- name: SwSubscriptionAccessTokenSet :exec
UPDATE sw_subscription SET "accessTokenId" = sqlc.narg('access_token_id')::text
WHERE id = sqlc.arg('id');

-- name: SwSubscriptionUpdate :exec
UPDATE sw_subscription SET "sendReadMessage" = sqlc.arg('send_read_message') WHERE id = sqlc.arg('id');

-- name: SwSubscriptionDelete :exec
DELETE FROM sw_subscription WHERE id = ANY(sqlc.arg('ids')::text[]);

-- name: UserStatusPresence :one
SELECT presence FROM user_status WHERE "userId" = sqlc.arg('user_id');

-- The permissions of the access tokens that own push subscriptions.
--
-- The rules are the ones of the upstream PushNotificationService: a token of
-- an application carries the permissions of the application, and a native
-- token carries its own.
-- name: AccessTokenPushPermissions :many
SELECT t.id, t.permission,
  a.id AS app_id, a.permission AS app_permission
FROM access_token AS t
LEFT JOIN app AS a ON a.id = t."appId"
WHERE t.id = ANY(sqlc.arg('ids')::text[]);
