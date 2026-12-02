-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The blocks the accounts of the instance hold of one another.
--
-- The upstream implementation lives in
-- packages/backend/src/core/UserBlockingService.ts. The account that blocks
-- another one follows it no more and the follow request of it is taken away.

-- name: BlockingCreate :exec
INSERT INTO blocking (id, "blockerId", "blockeeId")
VALUES (sqlc.arg('id'), sqlc.arg('blocker_id'), sqlc.arg('blockee_id'));

-- name: BlockingDelete :exec
DELETE FROM blocking WHERE id = sqlc.arg('id');

-- name: BlockingExists :one
SELECT EXISTS (SELECT 1 FROM blocking WHERE "blockerId" = sqlc.arg('blocker_id') AND "blockeeId" = sqlc.arg('blockee_id'));

-- name: BlockingOf :one
SELECT id, "blockeeId", "blockerId" FROM blocking
WHERE "blockerId" = sqlc.arg('blocker_id') AND "blockeeId" = sqlc.arg('blockee_id');

-- name: BlockingList :many
SELECT id, "blockeeId", "blockerId" FROM blocking
WHERE "blockerId" = sqlc.arg('blocker_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: BlockingListAsc :many
SELECT id, "blockeeId", "blockerId" FROM blocking
WHERE "blockerId" = sqlc.arg('blocker_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id ASC
LIMIT sqlc.arg('limit');

-- name: FollowRequestDelete :exec
DELETE FROM follow_request WHERE "followeeId" = sqlc.arg('followee_id') AND "followerId" = sqlc.arg('follower_id');
