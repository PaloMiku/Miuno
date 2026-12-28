-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The sign in of the accounts of the instance.
--
-- The upstream implementation lives in
-- packages/backend/src/server/api/ApiCall.ts. The token of an account is
-- read by its hash or by the token itself, and the token of an application
-- carries the permissions of that application.

-- name: AccessTokenTouch :exec
UPDATE access_token SET "lastUsedAt" = now() WHERE id = sqlc.arg('id');

-- name: UserRecordActive :exec
UPDATE "user" SET "lastActiveDate" = now(), "updatedAt" = now()
WHERE id = sqlc.arg('id')
  AND ("lastActiveDate" IS NULL OR "lastActiveDate" < now() - interval '5 minutes');

-- name: UserOfNativeToken :one
SELECT * FROM "user" WHERE token = sqlc.arg('token');

-- name: UserOfID :one
SELECT * FROM "user" WHERE id = sqlc.arg('id');

-- The token, its account and its application are read together, so that
-- authenticating a request reads them in one round trip.
-- name: AccessTokenWithUserOfToken :one
SELECT sqlc.embed(t), sqlc.embed(u),
  a.id AS app_id, a.permission AS app_permission,
  EXISTS (
    SELECT 1 FROM mcp_oauth_token AS m WHERE m.access_token_id = t.id
  ) AS is_mcp_oauth
FROM access_token AS t
JOIN "user" AS u ON u.id = t."userId"
LEFT JOIN app AS a ON a.id = t."appId"
WHERE t.hash = lower(sqlc.arg('token')) OR t.token = sqlc.arg('token')
LIMIT 1;

-- name: AccessTokenCreateFull :exec
INSERT INTO access_token
  (id, "lastUsedAt", session, "userId", token, hash, name, description, "iconUrl", permission)
VALUES (
  sqlc.arg('id'), sqlc.arg('last_used_at'), sqlc.narg('session')::text,
  sqlc.arg('user_id'), sqlc.arg('token'), sqlc.arg('hash'),
  sqlc.narg('name')::text, sqlc.narg('description')::text,
  sqlc.narg('icon_url')::text, sqlc.arg('permission')::text[]
);

-- name: AccessTokenOfIDAndUser :one
SELECT id, "userId" FROM access_token
WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id');

-- name: AccessTokenOfTokenAndUser :one
SELECT id, "userId" FROM access_token
WHERE token = sqlc.arg('token') AND "userId" = sqlc.arg('user_id');

-- name: AccessTokenDeleteOfID :exec
DELETE FROM access_token WHERE id = sqlc.arg('id');

-- name: UserTokenSet :exec
UPDATE "user" SET token = sqlc.arg('token'), "updatedAt" = now()
WHERE id = sqlc.arg('id');

-- name: AccessTokenTakeFetched :one
--
-- The token of a MiAuth session is taken by the first application that asks
-- for it: the row is marked as fetched in the statement that reads it, so
-- that two applications that ask at the same time do not both get it.
UPDATE access_token SET fetched = true
WHERE session = sqlc.arg('session')::text AND fetched = false
RETURNING token, "userId";
