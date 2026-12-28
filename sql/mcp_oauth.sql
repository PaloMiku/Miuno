-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The OAuth 2.1 authorization of the MCP endpoint.

-- name: McpOAuthClientCreate :exec
INSERT INTO mcp_oauth_client (id, name, redirect_uris)
VALUES (sqlc.arg('id'), sqlc.arg('name'), sqlc.arg('redirect_uris')::text[]);

-- name: McpOAuthClientGet :one
SELECT id, name, redirect_uris
FROM mcp_oauth_client
WHERE id = sqlc.arg('id');

-- name: McpOAuthPurgeExpired :exec
WITH removed_authorizations AS (
    DELETE FROM mcp_oauth_authorization WHERE expires_at <= now()
)
DELETE FROM mcp_oauth_code WHERE expires_at <= now();

-- name: McpOAuthAuthorizationCreate :exec
INSERT INTO mcp_oauth_authorization
    (id, client_id, redirect_uri, scope, state, code_challenge, resource, expires_at)
VALUES (
    sqlc.arg('id'), sqlc.arg('client_id'), sqlc.arg('redirect_uri'),
    sqlc.arg('scope')::text[], sqlc.arg('state'), sqlc.arg('code_challenge'),
    sqlc.arg('resource'), sqlc.arg('expires_at')
);

-- name: McpOAuthAuthorizationGet :one
SELECT a.id, a.client_id, a.redirect_uri, a.scope, a.state, a.code_challenge,
       a.resource, a.expires_at, c.name AS client_name
FROM mcp_oauth_authorization AS a
JOIN mcp_oauth_client AS c ON c.id = a.client_id
WHERE a.id = sqlc.arg('id') AND a.expires_at > now();

-- name: McpOAuthAuthorizationLock :one
SELECT a.id, a.client_id, a.redirect_uri, a.scope, a.state, a.code_challenge,
       a.resource, a.expires_at, c.name AS client_name
FROM mcp_oauth_authorization AS a
JOIN mcp_oauth_client AS c ON c.id = a.client_id
WHERE a.id = sqlc.arg('id') AND a.expires_at > now()
FOR UPDATE OF a;

-- name: McpOAuthAuthorizationDelete :exec
DELETE FROM mcp_oauth_authorization WHERE id = sqlc.arg('id');

-- name: McpOAuthTokenAllows :one
SELECT EXISTS (
    SELECT 1 FROM mcp_oauth_token
    WHERE access_token_id = sqlc.arg('access_token_id')
      AND sqlc.arg('required_scope')::text = ANY(scope)
) AS allowed;

-- name: McpOAuthCodeCreate :exec
INSERT INTO mcp_oauth_code
    (code_hash, client_id, user_id, redirect_uri, scope, code_challenge,
     resource, access_token_id, expires_at)
VALUES (
    sqlc.arg('code_hash'), sqlc.arg('client_id'), sqlc.arg('user_id'),
    sqlc.arg('redirect_uri'), sqlc.arg('scope')::text[], sqlc.arg('code_challenge'),
    sqlc.arg('resource'), sqlc.arg('access_token_id'), sqlc.arg('expires_at')
);

-- name: McpOAuthCodeLock :one
SELECT code_hash, client_id, user_id, redirect_uri, scope, code_challenge,
       resource, access_token_id, expires_at
FROM mcp_oauth_code
WHERE code_hash = sqlc.arg('code_hash') AND expires_at > now()
FOR UPDATE;

-- name: McpOAuthCodeDelete :exec
DELETE FROM mcp_oauth_code WHERE code_hash = sqlc.arg('code_hash');

-- name: McpOAuthTokenCreate :exec
INSERT INTO mcp_oauth_token (access_token_id, client_id, scope, resource)
VALUES (
    sqlc.arg('access_token_id'), sqlc.arg('client_id'),
    sqlc.arg('scope')::text[], sqlc.arg('resource')
);

-- name: McpOAuthTokenGet :one
SELECT t.access_token_id, t.client_id, t.scope, t.resource, a.token
FROM mcp_oauth_token t
JOIN access_token a ON a.id = t.access_token_id
WHERE t.access_token_id = sqlc.arg('access_token_id');

-- name: McpOAuthTokenRevoke :exec
WITH target AS (
    SELECT a.id
    FROM access_token a
    JOIN mcp_oauth_token t ON t.access_token_id = a.id
    WHERE a.token = sqlc.arg('token')
      AND (sqlc.arg('client_id')::text = '' OR t.client_id = sqlc.arg('client_id')::text)
)
DELETE FROM access_token WHERE id IN (SELECT id FROM target);
