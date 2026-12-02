-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The move of an account to another one.
--
-- The upstream implementation lives in
-- packages/backend/src/core/AccountMoveService.ts. The followers of the
-- account that moved follow the destination account, and the mutings and
-- roles of the account move with it.

-- name: AccountMoveWrite :exec
UPDATE "user" SET "alsoKnownAs" = sqlc.arg('also_known_as'), "movedToUri" = sqlc.arg('moved_to_uri'), "movedAt" = sqlc.arg('moved_at'), "updatedAt" = now()
WHERE id = sqlc.arg('id');

-- name: AccountMoveMutingsOfMutee :many
SELECT "muterId", "expiresAt" FROM muting
WHERE "muteeId" = sqlc.arg('mutee_id') AND ("expiresAt" IS NULL OR "expiresAt" > now());

-- name: AccountMoveRolesOfUser :many
SELECT "roleId", "expiresAt" FROM role_assignment WHERE "userId" = sqlc.arg('user_id');

-- name: AccountMoveFollowerIDs :many
SELECT "followerId" FROM following WHERE "followeeId" = sqlc.arg('followee_id');

-- name: AccountMoveFolloweeIDs :many
SELECT "followeeId" FROM following WHERE "followerId" = sqlc.arg('follower_id');

-- name: AccountMoveFollowExists :one
SELECT EXISTS (SELECT 1 FROM following
WHERE "followerId" = sqlc.arg('follower_id') AND "followeeId" = sqlc.arg('followee_id'));

-- name: AccountMoveFollowDelete :exec
DELETE FROM following WHERE "followerId" = sqlc.arg('follower_id') AND "followeeId" = sqlc.arg('followee_id');

-- name: AccountMoveFollowDeleteAll :exec
DELETE FROM following WHERE "followerId" = sqlc.arg('follower_id');

-- name: AccountMoveFollowingMove :exec
UPDATE following SET "followeeId" = sqlc.arg('new_followee_id')
WHERE "followerId" = sqlc.arg('follower_id') AND "followeeId" = sqlc.arg('old_followee_id');

-- name: AccountMoveFolloweeCount :exec
UPDATE "user" SET "followingCount" = "followingCount" - 1 WHERE id = sqlc.arg('id');

-- name: AccountMoveFolloweeCountZero :exec
UPDATE "user" SET "followingCount" = 0 WHERE id = sqlc.arg('id');

-- name: AccountMoveFollowerCount :exec
UPDATE "user" SET "followersCount" = "followersCount" + 1 WHERE id = sqlc.arg('id');

-- name: AccountMoveFollowerCountDown :exec
UPDATE "user" SET "followersCount" = "followersCount" - 1 WHERE id = sqlc.arg('id');

-- name: AccountMoveFollowerCountZero :exec
UPDATE "user" SET "followersCount" = 0 WHERE id = sqlc.arg('id');

-- name: AccountMoveMutedForGood :one
SELECT EXISTS (SELECT 1 FROM muting
WHERE "muterId" = sqlc.arg('muter_id') AND "muteeId" = sqlc.arg('mutee_id') AND "expiresAt" IS NULL);

-- name: AccountMoveRoleAssigned :one
SELECT EXISTS (SELECT 1 FROM role_assignment WHERE "userId" = sqlc.arg('user_id') AND "roleId" = sqlc.arg('role_id'));

-- name: AccountMoveBlockerIDs :many
SELECT "blockerId" FROM blocking WHERE "blockeeId" = sqlc.arg('blockee_id');
