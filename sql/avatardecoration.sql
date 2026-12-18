-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The decorations of the avatars of the instance.
--
-- The upstream implementation lives in
-- packages/backend/src/core/AvatarDecorationService.ts. The decorations are
-- not filtered, and the properties that the caller names change and the
-- ones the caller does not name stay as they are.
--
-- The change of a decoration is one query and not a query per set of
-- properties: a property that the caller does not name keeps its value
-- through the value the caller names, and a property that the caller
-- names as nothing is a property that is nothing.

-- name: AvatarDecorationAll :many
SELECT id, "updatedAt", url, name, description,
       "roleIdsThatCanBeUsedThisDecoration", category
FROM avatar_decoration
ORDER BY id;

-- name: AvatarDecorationOf :one
SELECT id, "updatedAt", url, name, description,
       "roleIdsThatCanBeUsedThisDecoration", category
FROM avatar_decoration
WHERE id = sqlc.arg('id');

-- name: AvatarDecorationCreate :exec
INSERT INTO avatar_decoration
  (id, "updatedAt", url, name, description, "roleIdsThatCanBeUsedThisDecoration", category)
VALUES (
  sqlc.arg('id'), NULL, sqlc.arg('url'), sqlc.arg('name'),
  sqlc.arg('description'), sqlc.arg('role_ids')::text[], sqlc.narg('category')::text
);

-- name: AvatarDecorationUpdate :exec
UPDATE avatar_decoration SET
  url = COALESCE(sqlc.narg('url')::text, url),
  name = COALESCE(sqlc.narg('name')::text, name),
  description = COALESCE(sqlc.narg('description')::text, description),
  "roleIdsThatCanBeUsedThisDecoration" =
    COALESCE(sqlc.narg('role_ids')::text[], "roleIdsThatCanBeUsedThisDecoration"),
  category = CASE WHEN sqlc.arg('clear_category')::boolean THEN NULL
                   ELSE COALESCE(sqlc.narg('category')::text, category) END,
  "updatedAt" = now()
WHERE id = sqlc.arg('id');

-- name: AvatarDecorationDelete :exec
DELETE FROM avatar_decoration WHERE id = sqlc.arg('id');

-- name: AvatarDecorationOfIDs :many
SELECT id, url FROM avatar_decoration WHERE id = ANY(sqlc.arg('ids')::text[]);

-- name: AvatarDecorationRoles :many
SELECT id, "roleIdsThatCanBeUsedThisDecoration" FROM avatar_decoration;

-- name: AvatarDecorationOfName :one
SELECT id, "updatedAt", url, name, description,
       "roleIdsThatCanBeUsedThisDecoration", category
FROM avatar_decoration
WHERE name = sqlc.arg('name')
ORDER BY id
LIMIT 1;

-- name: AvatarDecorationRoleIDs :many
SELECT id FROM role WHERE id = ANY(sqlc.arg('ids')::text[]);
