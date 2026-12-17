-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The marks of the accounts of the services of the outside, and the states
-- of the answers those services send back.
--
-- The upstream implementation lives in
-- packages/backend/src/core/OAuthService.ts. A state is asked for once: the
-- row of it is read and taken away by one answer, and every answer after the
-- first finds nothing.

-- name: OAuthStateCreate :exec
INSERT INTO oauth_state (id, provider, "userId", binding, "codeVerifier", "createdAt")
VALUES (sqlc.arg('id'), sqlc.arg('provider'), sqlc.narg('user_id'), sqlc.arg('binding'),
        sqlc.arg('code_verifier'), now());

-- name: OAuthStateTake :one
DELETE FROM oauth_state
WHERE id = sqlc.arg('id') AND provider = sqlc.arg('provider')
  AND "createdAt" > now() - interval '10 minutes'
RETURNING "userId", binding, "codeVerifier";

-- name: OAuthStateDeleteExpired :execrows
DELETE FROM oauth_state WHERE "createdAt" <= now() - interval '10 minutes';

-- name: OAuthUserCreate :exec
INSERT INTO user_oauth (id, "userId", provider, "providerUserId", "providerUsername", "createdAt")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('provider'),
        sqlc.arg('provider_user_id'), sqlc.narg('provider_username'), now());

-- name: OAuthUserDelete :execrows
DELETE FROM user_oauth WHERE "userId" = sqlc.arg('user_id') AND provider = sqlc.arg('provider');

-- name: OAuthUserOf :one
SELECT "userId" FROM user_oauth
WHERE provider = sqlc.arg('provider') AND "providerUserId" = sqlc.arg('provider_user_id');

-- name: OAuthUserOfForUpdate :one
SELECT "userId" FROM user_oauth
WHERE provider = sqlc.arg('provider') AND "providerUserId" = sqlc.arg('provider_user_id')
FOR UPDATE;

-- name: OAuthUserIDForUpdate :one
SELECT id FROM user_oauth
WHERE "userId" = sqlc.arg('user_id') AND provider = sqlc.arg('provider')
FOR UPDATE;

-- name: OAuthUserBindings :many
SELECT id, provider, "providerUserId", COALESCE("providerUsername", ''), "createdAt"
FROM user_oauth
WHERE "userId" = sqlc.arg('user_id')
ORDER BY "createdAt";
