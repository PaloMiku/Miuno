-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The follow relations of the accounts and the requests to be followed.
--
-- The upstream implementation lives in
-- packages/backend/src/core/UserFollowingService.ts. A request that is
-- accepted turns into a follow, and a relation that is taken away carries the
-- identifier the request of it carried.

-- name: FollowRequestPairDelete :exec
DELETE FROM follow_request WHERE "followeeId" = sqlc.arg('followee_id') AND "followerId" = sqlc.arg('follower_id');

-- name: FollowRequestFollowerIDs :many
SELECT "followerId" FROM follow_request WHERE "followeeId" = sqlc.arg('followee_id') ORDER BY id;

-- name: FollowRequestFollowedOf :many
SELECT "followeeId" FROM following
WHERE "followerId" = sqlc.arg('follower_id') AND "followeeId" = ANY(sqlc.arg('followee_ids')::text[]);

-- name: FollowingUpdate :execrows
UPDATE following SET
  notify = CASE WHEN sqlc.arg('notify_given')::boolean THEN sqlc.narg('notify')::text ELSE notify END,
  "withReplies" = CASE WHEN sqlc.arg('with_replies_given')::boolean THEN sqlc.narg('with_replies')::boolean ELSE "withReplies" END
WHERE "followerId" = sqlc.arg('follower_id') AND "followeeId" = sqlc.arg('followee_id');

-- name: FollowingUpdateAll :exec
UPDATE following SET
  notify = CASE WHEN sqlc.arg('notify_given')::boolean THEN sqlc.narg('notify')::text ELSE notify END,
  "withReplies" = CASE WHEN sqlc.arg('with_replies_given')::boolean THEN sqlc.narg('with_replies')::boolean ELSE "withReplies" END
WHERE "followerId" = sqlc.arg('follower_id');

-- name: FollowingPairExists :one
SELECT EXISTS (SELECT 1 FROM following WHERE "followerId" = sqlc.arg('follower_id') AND "followeeId" = sqlc.arg('followee_id'));

-- name: FollowingPair :one
SELECT * FROM following WHERE "followerId" = sqlc.arg('follower_id') AND "followeeId" = sqlc.arg('followee_id');

-- name: FollowRequestPair :one
SELECT * FROM follow_request WHERE "followeeId" = sqlc.arg('followee_id') AND "followerId" = sqlc.arg('follower_id');

-- name: FollowRequestExists :one
SELECT EXISTS (SELECT 1 FROM follow_request WHERE "followeeId" = sqlc.arg('followee_id') AND "followerId" = sqlc.arg('follower_id'));

-- name: FollowingBlocks :one
SELECT
  EXISTS (SELECT 1 FROM blocking b1 WHERE b1."blockerId" = sqlc.arg('blocker_id') AND b1."blockeeId" = sqlc.arg('blockee_id')) AS blocking,
  EXISTS (SELECT 1 FROM blocking b2 WHERE b2."blockerId" = sqlc.arg('blockee_id') AND b2."blockeeId" = sqlc.arg('blocker_id')) AS blocked;

-- name: FollowingList :many
SELECT * FROM following
WHERE (sqlc.narg('follower_id')::text IS NULL OR "followerId" = sqlc.narg('follower_id')::text)
  AND (sqlc.narg('followee_id')::text IS NULL OR "followeeId" = sqlc.narg('followee_id')::text)
  AND (NOT sqlc.arg('notification')::boolean OR notify IS NOT NULL)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: FollowingListAsc :many
SELECT * FROM following
WHERE (sqlc.narg('follower_id')::text IS NULL OR "followerId" = sqlc.narg('follower_id')::text)
  AND (sqlc.narg('followee_id')::text IS NULL OR "followeeId" = sqlc.narg('followee_id')::text)
  AND (NOT sqlc.arg('notification')::boolean OR notify IS NOT NULL)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id ASC
LIMIT sqlc.arg('limit');

-- name: FollowRequestList :many
SELECT * FROM follow_request
WHERE (sqlc.narg('follower_id')::text IS NULL OR "followerId" = sqlc.narg('follower_id')::text)
  AND (sqlc.narg('followee_id')::text IS NULL OR "followeeId" = sqlc.narg('followee_id')::text)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: FollowRequestListAsc :many
SELECT * FROM follow_request
WHERE (sqlc.narg('follower_id')::text IS NULL OR "followerId" = sqlc.narg('follower_id')::text)
  AND (sqlc.narg('followee_id')::text IS NULL OR "followeeId" = sqlc.narg('followee_id')::text)
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id ASC
LIMIT sqlc.arg('limit');

-- name: FollowingDelete :execrows
DELETE FROM following WHERE id = sqlc.arg('id');

-- name: FollowingCreate :exec
INSERT INTO following (
  id, "followerId", "followeeId", "withReplies",
  "followerHost", "followerInbox", "followerSharedInbox",
  "followeeHost", "followeeInbox", "followeeSharedInbox"
) VALUES (sqlc.arg('id'), sqlc.arg('follower_id'), sqlc.arg('followee_id'), sqlc.arg('with_replies'),
  sqlc.arg('follower_host'), sqlc.arg('follower_inbox'), sqlc.arg('follower_shared_inbox'),
  sqlc.arg('followee_host'), sqlc.arg('followee_inbox'), sqlc.arg('followee_shared_inbox'));

-- name: FollowRequestCreate :exec
INSERT INTO follow_request (id, "followeeId", "followerId", "requestId", "withReplies")
VALUES (sqlc.arg('id'), sqlc.arg('followee_id'), sqlc.arg('follower_id'), sqlc.arg('request_id'), sqlc.arg('with_replies'));

-- name: UserFollowingCountAdjust :exec
UPDATE "user" SET "followingCount" = "followingCount" + sqlc.arg('delta')::int WHERE id = sqlc.arg('id');

-- name: UserFollowersCountAdjust :exec
UPDATE "user" SET "followersCount" = "followersCount" + sqlc.arg('delta')::int WHERE id = sqlc.arg('id');

-- name: FollowingDeleteOfFollowerHost :exec
DELETE FROM following WHERE "followerHost" = sqlc.arg('host');

-- name: FollowingDeletePair :exec
DELETE FROM following
WHERE "followerId" = sqlc.arg('follower_id') AND "followeeId" = sqlc.arg('followee_id');
