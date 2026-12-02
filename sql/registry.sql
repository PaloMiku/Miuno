-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The registry of the instance: the settings a client keeps between the
-- visits, for example the theme of the client.
--
-- The upstream implementation lives in
-- packages/backend/src/core/RegistryApiService.ts. It separates the items
-- of the instance from the items of an application by their domain, and
-- a domain that is not there is the domain of the instance itself.
--
-- The condition on the domain is written once and holds both cases:
-- `IS NOT DISTINCT FROM` is true for two domains that are both nothing,
-- and `=` would not be.

-- name: RegistryFindID :one
SELECT id FROM registry_item
WHERE "userId" = sqlc.arg('user_id')
  AND key = sqlc.arg('key')
  AND scope = sqlc.arg('scope')
  AND domain IS NOT DISTINCT FROM sqlc.narg('domain');

-- name: RegistryUpdate :exec
UPDATE registry_item
SET "updatedAt" = now(), value = sqlc.arg('value')
WHERE id = sqlc.arg('id');

-- name: RegistryInsert :exec
INSERT INTO registry_item (id, "updatedAt", "userId", key, scope, domain, value)
VALUES (sqlc.arg('id'), sqlc.arg('updated_at'), sqlc.arg('user_id'),
        sqlc.arg('key'), sqlc.arg('scope'), sqlc.narg('domain'), sqlc.arg('value'));

-- name: RegistryItem :one
SELECT * FROM registry_item
WHERE "userId" = sqlc.arg('user_id')
  AND key = sqlc.arg('key')
  AND scope = sqlc.arg('scope')
  AND domain IS NOT DISTINCT FROM sqlc.narg('domain');

-- name: RegistryItems :many
SELECT * FROM registry_item
WHERE "userId" = sqlc.arg('user_id')
  AND scope = sqlc.arg('scope')
  AND domain IS NOT DISTINCT FROM sqlc.narg('domain')
ORDER BY id;

-- name: RegistryScopes :many
SELECT scope, domain FROM registry_item
WHERE "userId" = sqlc.arg('user_id')
ORDER BY id;

-- name: RegistryRemove :exec
DELETE FROM registry_item
WHERE "userId" = sqlc.arg('user_id')
  AND key = sqlc.arg('key')
  AND scope = sqlc.arg('scope')
  AND domain IS NOT DISTINCT FROM sqlc.narg('domain');
