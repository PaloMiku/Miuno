-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The accounts of the system: the accounts the instance itself acts as.
--
-- The upstream implementation lives in
-- packages/backend/src/core/SystemAccountService.ts. The account of a kind is
-- made when it is not there yet, and the name of it holds a point, so that
-- the backend knows it is an account of the system.
--
-- The writes of the account of the system are in one transaction: an
-- account without its key pair or without its row in the table of the
-- accounts of the system is an account that signs nothing and that the
-- backend does not know.

-- name: SystemAccountOfKind :one
SELECT "userId" FROM system_account WHERE type = sqlc.arg('type') LIMIT 1;

-- name: SystemAccountUpdateDescription :exec
UPDATE user_profile SET description = sqlc.narg('description')::text
WHERE "userId" = sqlc.arg('user_id');

-- name: SystemAccountUsernameTaken :one
SELECT EXISTS (
  SELECT 1 FROM "user" WHERE "usernameLower" = sqlc.arg('username_lower')
);

-- name: SystemAccountCreate :exec
INSERT INTO "user" (id, username, "usernameLower", name, token,
  "isLocked", "isBot", "isExplorable", "updatedAt")
VALUES (
  sqlc.arg('id'), sqlc.arg('username'), sqlc.arg('username_lower'),
  sqlc.arg('name'), sqlc.arg('token'), true, true, false, now()
);

-- name: SystemAccountCreateKeypair :exec
INSERT INTO user_keypair ("userId", "publicKey", "privateKey")
VALUES (sqlc.arg('user_id'), sqlc.arg('public_key'), sqlc.arg('private_key'));

-- name: SystemAccountCreateProfile :exec
INSERT INTO user_profile ("userId", "autoAcceptFollowed", password)
VALUES (sqlc.arg('user_id'), false, sqlc.arg('password'));

-- name: SystemAccountCreateUsedUsername :exec
INSERT INTO used_username (username, "createdAt")
VALUES (sqlc.arg('username'), now());

-- name: SystemAccountCreateRow :exec
INSERT INTO system_account (id, "userId", type)
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('type'));
