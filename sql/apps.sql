-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The applications of the accounts of the instance and the sessions of the
-- authorization.
--
-- The upstream implementation lives in the endpoints
-- packages/backend/src/server/api/endpoints/app and in
-- packages/backend/src/server/api/endpoints/auth. The access token of an
-- application is drawn once, and it is reused for every later authorization
-- of the same user.

-- name: AppCreate :exec
INSERT INTO app (id, "userId", secret, name, description, permission, "callbackUrl")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('secret'), sqlc.arg('name'), sqlc.arg('description'), sqlc.arg('permission'), sqlc.arg('callback_url'));

-- name: AppOfIdentifier :one
SELECT * FROM app WHERE id = sqlc.arg('id');

-- name: AppOfSecret :one
SELECT * FROM app WHERE secret = sqlc.arg('secret');

-- name: AppIsAuthorized :one
SELECT count(*) > 0 FROM access_token WHERE "appId" = sqlc.arg('app_id') AND "userId" = sqlc.arg('user_id');

-- name: AppAuthorized :many
SELECT app.*
FROM access_token token
INNER JOIN app ON app.id = token."appId"
WHERE token."userId" = sqlc.arg('user_id')
ORDER BY token.id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: AppAuthorizedAsc :many
SELECT app.*
FROM access_token token
INNER JOIN app ON app.id = token."appId"
WHERE token."userId" = sqlc.arg('user_id')
ORDER BY token.id ASC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: AuthSessionCreate :exec
INSERT INTO auth_session (id, token, "userId", "appId")
VALUES (sqlc.arg('id'), sqlc.arg('token'), sqlc.arg('user_id'), sqlc.arg('app_id'));

-- name: AuthSessionOfToken :one
SELECT id, token, "userId", "appId" FROM auth_session WHERE token = sqlc.arg('token');

-- name: AuthSessionOfTokenAndApp :one
SELECT id, token, "userId", "appId" FROM auth_session WHERE token = sqlc.arg('token') AND "appId" = sqlc.arg('app_id');

-- name: AuthSessionSetUser :exec
UPDATE auth_session SET "userId" = sqlc.arg('user_id') WHERE id = sqlc.arg('id');

-- name: AuthSessionDelete :exec
DELETE FROM auth_session WHERE id = sqlc.arg('id');

-- name: AccessTokenCreate :exec
INSERT INTO access_token (id, "lastUsedAt", token, hash, "userId", "appId")
VALUES (sqlc.arg('id'), sqlc.arg('last_used_at'), sqlc.arg('token'), sqlc.arg('hash'), sqlc.arg('user_id'), sqlc.arg('app_id'));

-- name: AccessTokenOfApp :one
SELECT * FROM access_token WHERE "appId" = sqlc.arg('app_id') AND "userId" = sqlc.arg('user_id') LIMIT 1;

-- name: AccessTokenEntries :many
SELECT token.id, token.name, token.description, token."iconUrl", token.permission,
  token."lastUsedAt",
  app.id AS app_id, app.name AS app_name, app.description AS app_description, app.permission AS app_permission
FROM access_token token
LEFT JOIN app ON app.id = token."appId"
WHERE token."userId" = sqlc.arg('user_id')
ORDER BY token.id ASC;

-- name: AccessTokenEntriesNewest :many
SELECT token.id, token.name, token.description, token."iconUrl", token.permission,
  token."lastUsedAt",
  app.id AS app_id, app.name AS app_name, app.description AS app_description, app.permission AS app_permission
FROM access_token token
LEFT JOIN app ON app.id = token."appId"
WHERE token."userId" = sqlc.arg('user_id')
ORDER BY token.id DESC;

-- name: AccessTokenEntriesByUseDesc :many
SELECT token.id, token.name, token.description, token."iconUrl", token.permission,
  token."lastUsedAt",
  app.id AS app_id, app.name AS app_name, app.description AS app_description, app.permission AS app_permission
FROM access_token token
LEFT JOIN app ON app.id = token."appId"
WHERE token."userId" = sqlc.arg('user_id')
ORDER BY token."lastUsedAt" DESC;

-- name: AccessTokenEntriesByUseAsc :many
SELECT token.id, token.name, token.description, token."iconUrl", token.permission,
  token."lastUsedAt",
  app.id AS app_id, app.name AS app_name, app.description AS app_description, app.permission AS app_permission
FROM access_token token
LEFT JOIN app ON app.id = token."appId"
WHERE token."userId" = sqlc.arg('user_id')
ORDER BY token."lastUsedAt" ASC;
