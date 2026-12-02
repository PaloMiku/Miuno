-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The lists of accounts an account keeps, the accounts of them and the lists
-- an account marked as favorites.
--
-- The upstream implementation lives in
-- packages/backend/src/core/UserListService.ts and
-- packages/backend/src/core/entities/UserListEntityService.ts. The three
-- tables survived the retirement of the feature, so the queries here need no
-- migration: the list, its members and its favorites are read and written
-- where the upstream backend keeps them.

-- name: UserListCountOfOwner :one
SELECT count(*) FROM user_list WHERE "userId" = sqlc.arg('user_id');

-- name: UserListCreate :exec
INSERT INTO user_list (id, "userId", name, "isPublic")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('name'), sqlc.arg('is_public'));

-- name: UserListDelete :exec
DELETE FROM user_list WHERE id = sqlc.arg('id');

-- name: UserListUpdate :exec
UPDATE user_list
SET name = sqlc.arg('name'), "isPublic" = sqlc.arg('is_public')
WHERE id = sqlc.arg('id');

-- name: UserListByID :one
SELECT id, "userId", name, "isPublic" FROM user_list WHERE id = sqlc.arg('id');

-- name: UserListOfOwner :one
SELECT id, "userId", name, "isPublic" FROM user_list
WHERE id = sqlc.arg('id') AND "userId" = sqlc.arg('user_id');

-- name: UserListPublicByID :one
SELECT id, "userId", name, "isPublic" FROM user_list
WHERE id = sqlc.arg('id') AND "isPublic" = TRUE;

-- name: UserListExistsPublic :one
SELECT EXISTS (
  SELECT 1 FROM user_list WHERE id = sqlc.arg('id') AND "isPublic" = TRUE
);

-- name: UserListOfOwnerAll :many
SELECT id, "userId", name, "isPublic" FROM user_list
WHERE "userId" = sqlc.arg('user_id')
ORDER BY id DESC;

-- name: UserListOfOwnerByName :one
SELECT id, "userId", name, "isPublic" FROM user_list
WHERE "userId" = sqlc.arg('user_id') AND name = sqlc.arg('name')
ORDER BY id DESC
LIMIT 1;

-- name: UserListPublicOfOwner :many
SELECT id, "userId", name, "isPublic" FROM user_list
WHERE "userId" = sqlc.arg('user_id') AND "isPublic" = TRUE
ORDER BY id DESC;

-- name: UserListMembershipCreate :exec
INSERT INTO user_list_membership (id, "userId", "userListId", "withReplies", "userListUserId")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('user_list_id'), sqlc.arg('with_replies'), sqlc.arg('user_list_user_id'));

-- name: UserListMembershipDelete :exec
DELETE FROM user_list_membership
WHERE "userListId" = sqlc.arg('user_list_id') AND "userId" = sqlc.arg('user_id');

-- name: UserListMembershipDeleteByID :exec
DELETE FROM user_list_membership WHERE id = sqlc.arg('id');

-- name: UserListMembershipByID :one
SELECT id, "userId", "userListId", "withReplies", "userListUserId"
FROM user_list_membership WHERE id = sqlc.arg('id');

-- name: UserListMembershipOf :one
SELECT id, "userId", "userListId", "withReplies", "userListUserId"
FROM user_list_membership
WHERE "userListId" = sqlc.arg('user_list_id') AND "userId" = sqlc.arg('user_id');

-- name: UserListMembershipExists :one
SELECT EXISTS (
  SELECT 1 FROM user_list_membership
  WHERE "userListId" = sqlc.arg('user_list_id') AND "userId" = sqlc.arg('user_id')
);

-- name: UserListMembershipCount :one
SELECT count(*) FROM user_list_membership WHERE "userListId" = sqlc.arg('user_list_id');

-- name: UserListMembershipUpdate :exec
UPDATE user_list_membership
SET "withReplies" = sqlc.arg('with_replies')
WHERE id = sqlc.arg('id');

-- name: UserListMembershipUserIDs :many
SELECT "userId" FROM user_list_membership
WHERE "userListId" = sqlc.arg('user_list_id')
ORDER BY id ASC;

-- name: UserListMembershipAll :many
SELECT id, "userId", "userListId", "withReplies", "userListUserId"
FROM user_list_membership
WHERE "userListId" = sqlc.arg('user_list_id')
ORDER BY id ASC;

-- name: UserListMembershipList :many
SELECT id, "userId", "userListId", "withReplies", "userListUserId"
FROM user_list_membership
WHERE "userListId" = sqlc.arg('user_list_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: UserListMembershipListAscending :many
SELECT id, "userId", "userListId", "withReplies", "userListUserId"
FROM user_list_membership
WHERE "userListId" = sqlc.arg('user_list_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id ASC
LIMIT sqlc.arg('limit');

-- name: UserListFavoriteCreate :exec
INSERT INTO user_list_favorite (id, "userId", "userListId")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('user_list_id'));

-- name: UserListFavoriteDelete :exec
DELETE FROM user_list_favorite
WHERE "userId" = sqlc.arg('user_id') AND "userListId" = sqlc.arg('user_list_id');

-- name: UserListFavoriteExists :one
SELECT EXISTS (
  SELECT 1 FROM user_list_favorite
  WHERE "userId" = sqlc.arg('user_id') AND "userListId" = sqlc.arg('user_list_id')
);

-- name: UserListFavoriteCount :one
SELECT count(*) FROM user_list_favorite WHERE "userListId" = sqlc.arg('user_list_id');

-- name: UserListExportRows :many
SELECT
  l.id AS list_id,
  l.name AS list_name,
  u.id AS user_id,
  u.username AS username,
  u.host AS host,
  m."withReplies" AS with_replies
FROM user_list l
JOIN user_list_membership m ON m."userListId" = l.id
JOIN "user" u ON u.id = m."userId"
WHERE l."userId" = sqlc.arg('user_id')
ORDER BY l.id DESC, m.id ASC;
