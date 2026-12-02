-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The counts and the collections of the instance itself.
--
-- The upstream implementation lives in the endpoints
-- packages/backend/src/server/api/endpoints that the meta of the instance
-- serves: the stats, the pinned accounts, the decorations of the avatars and
-- the aggregations of the retention.

-- name: InstanceOnlineUsersCount :one
SELECT count(*) FROM "user" WHERE "lastActiveDate" > now() - interval '10 minutes';

-- name: InstanceUsernameTaken :one
SELECT count(*) FROM "user" WHERE "usernameLower" = sqlc.arg('username');

-- name: InstanceUsedUsernameTaken :one
SELECT count(*) FROM used_username WHERE username = sqlc.arg('username');

-- name: InstanceEmailTaken :one
SELECT count(*) FROM user_profile WHERE "emailVerified" = TRUE AND email = sqlc.arg('email');

-- name: InstanceAppsOfUser :many
SELECT app.*
FROM app
WHERE "userId" = sqlc.arg('user_id')
ORDER BY id
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: InstanceStats :one
SELECT
  (SELECT count(*) FROM note) AS notes,
  (SELECT count(*) FROM note WHERE "userHost" IS NULL) AS original_notes,
  (SELECT count(*) FROM "user") AS users,
  (SELECT count(*) FROM "user" WHERE host IS NULL) AS original_users,
  (SELECT count(*) FROM note_reaction) AS reactions,
  (SELECT count(*) FROM instance) AS instances,
  (SELECT COALESCE(sum(size), 0) FROM drive_file WHERE "userHost" IS NULL) AS drive_local,
  (SELECT COALESCE(sum(size), 0) FROM drive_file WHERE "userHost" IS NOT NULL) AS drive_remote;

-- name: InstanceNoteExists :one
SELECT count(*) FROM note WHERE id = sqlc.arg('id');

-- name: InstancePromoReadExists :one
SELECT count(*) FROM promo_read WHERE "noteId" = sqlc.arg('note_id') AND "userId" = sqlc.arg('user_id');

-- name: InstancePromoReadCreate :exec
INSERT INTO promo_read (id, "noteId", "userId") VALUES (sqlc.arg('id'), sqlc.arg('note_id'), sqlc.arg('user_id'));

-- name: InstanceAvatarDecorations :many
SELECT id, name, description, url, "roleIdsThatCanBeUsedThisDecoration", category
FROM avatar_decoration
ORDER BY id;

-- name: InstanceRetention :many
SELECT "createdAt", "usersCount", data
FROM retention_aggregation
ORDER BY id DESC
LIMIT 30;

-- name: InstanceGoneSuspended :many
SELECT host, "suspensionState" FROM instance
WHERE "suspensionState" = 'goneSuspended'
ORDER BY host;

-- name: InstanceChartTotalsNotes :one
SELECT count(*) FILTER (WHERE "userHost" IS NULL) AS local,
       count(*) FILTER (WHERE "userHost" IS NOT NULL) AS remote
FROM note;

-- name: InstanceChartTotalsUsers :one
SELECT count(*) FILTER (WHERE host IS NULL) AS local,
       count(*) FILTER (WHERE host IS NOT NULL) AS remote
FROM "user";
