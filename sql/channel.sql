-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The channels of the instance and the notes that belong to them.
--
-- The upstream implementation lives in packages/backend/src/core/ChannelService.ts.

-- name: ChannelOfID :one
SELECT * FROM channel WHERE id = sqlc.arg('id') AND "isArchived" = FALSE;

-- name: ChannelOfIDAny :one
SELECT * FROM channel WHERE id = sqlc.arg('id');

-- name: ChannelNoteCountIncrement :exec
UPDATE channel
SET "notesCount" = "notesCount" + 1, "lastNotedAt" = sqlc.arg('last_noted_at')::timestamptz
WHERE id = sqlc.arg('id');

-- name: ChannelMutedIDs :many
SELECT "channelId" FROM channel_muting
WHERE "userId" = sqlc.arg('user_id')::text
  AND ("expiresAt" IS NULL OR "expiresAt" > sqlc.arg('now')::timestamptz);

-- name: ChannelCreate :exec
INSERT INTO channel (
  id, "lastNotedAt", "userId", name, description, "bannerId",
  "notesCount", "usersCount", "pinnedNoteIds", color, "isArchived",
  "isSensitive", "allowRenoteToExternal", "postingPermission", rules
) VALUES (
  sqlc.arg('id'), sqlc.narg('last_noted_at'), sqlc.arg('user_id'), sqlc.arg('name'),
  sqlc.narg('description'), sqlc.narg('banner_id'), sqlc.arg('notes_count'),
  sqlc.arg('users_count'), sqlc.arg('pinned_note_ids')::text[], sqlc.arg('color'),
  sqlc.arg('is_archived'), sqlc.arg('is_sensitive'), sqlc.arg('allow_renote_to_external'),
  sqlc.arg('posting_permission'), sqlc.arg('rules')::text[]
);

-- name: ChannelUpdate :exec
UPDATE channel SET
  name = COALESCE(sqlc.narg('name')::text, name),
  description = CASE
    WHEN sqlc.narg('description')::text IS NOT NULL THEN sqlc.narg('description')::text
    WHEN sqlc.arg('clear_description')::boolean THEN NULL
    ELSE description
  END,
  "bannerId" = CASE
    WHEN sqlc.narg('banner_id')::text IS NOT NULL THEN sqlc.narg('banner_id')::text
    WHEN sqlc.arg('clear_banner')::boolean THEN NULL
    ELSE "bannerId"
  END,
  "pinnedNoteIds" = CASE
    WHEN sqlc.arg('set_pinned_notes')::boolean THEN sqlc.arg('pinned_note_ids')::text[]
    ELSE "pinnedNoteIds"
  END,
  color = COALESCE(sqlc.narg('color')::text, color),
  "isArchived" = COALESCE(sqlc.narg('is_archived')::boolean, "isArchived"),
  "isSensitive" = COALESCE(sqlc.narg('is_sensitive')::boolean, "isSensitive"),
  "allowRenoteToExternal" = COALESCE(sqlc.narg('allow_renote_to_external')::boolean, "allowRenoteToExternal"),
  "postingPermission" = COALESCE(sqlc.narg('posting_permission')::text, "postingPermission"),
  rules = COALESCE(sqlc.arg('rules')::text[], rules)
WHERE id = sqlc.arg('id');

-- name: ChannelList :many
SELECT channel.*
FROM channel
WHERE (sqlc.narg('owner_id')::text IS NULL OR channel."userId" = sqlc.narg('owner_id')::text)
  AND (NOT sqlc.arg('only_active')::boolean OR channel."isArchived" = FALSE)
  AND (NOT sqlc.arg('only_noted')::boolean OR channel."lastNotedAt" IS NOT NULL)
  AND (
    sqlc.narg('pattern')::text IS NULL
    OR channel.name ILIKE sqlc.narg('pattern')::text
    OR (NOT sqlc.arg('name_only')::boolean AND channel.description ILIKE sqlc.narg('pattern')::text)
  )
  AND (sqlc.narg('since_id')::text IS NULL OR channel.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR channel.id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('by_last_noted')::boolean AND sqlc.arg('ascending')::boolean THEN channel."lastNotedAt" END ASC,
  CASE WHEN sqlc.arg('by_last_noted')::boolean AND NOT sqlc.arg('ascending')::boolean THEN channel."lastNotedAt" END DESC,
  CASE WHEN sqlc.arg('by_last_noted')::boolean THEN channel."notesCount" END DESC,
  CASE WHEN sqlc.arg('by_last_noted')::boolean THEN channel.id END DESC,
  CASE WHEN NOT sqlc.arg('by_last_noted')::boolean AND sqlc.arg('ascending')::boolean THEN channel.id END ASC,
  CASE WHEN NOT sqlc.arg('by_last_noted')::boolean AND NOT sqlc.arg('ascending')::boolean THEN channel.id END DESC
LIMIT sqlc.arg('limit');

-- name: ChannelFollowedList :many
SELECT channel.*
FROM channel
JOIN channel_following ON channel_following."followeeId" = channel.id
WHERE channel_following."followerId" = sqlc.arg('user_id')::text
  AND (NOT sqlc.arg('only_active')::boolean OR channel."isArchived" = FALSE)
  AND (NOT sqlc.arg('only_noted')::boolean OR channel."lastNotedAt" IS NOT NULL)
  AND (
    sqlc.narg('pattern')::text IS NULL
    OR channel.name ILIKE sqlc.narg('pattern')::text
    OR (NOT sqlc.arg('name_only')::boolean AND channel.description ILIKE sqlc.narg('pattern')::text)
  )
  AND (sqlc.narg('since_id')::text IS NULL OR channel.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR channel.id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('by_last_noted')::boolean THEN channel."lastNotedAt" END DESC NULLS LAST,
  CASE WHEN sqlc.arg('by_last_noted')::boolean THEN channel.id END DESC,
  CASE WHEN NOT sqlc.arg('by_last_noted')::boolean THEN channel.id END DESC
LIMIT sqlc.arg('limit');

-- name: ChannelFavoritedList :many
SELECT channel.*
FROM channel
JOIN channel_favorite ON channel_favorite."channelId" = channel.id
WHERE channel_favorite."userId" = sqlc.arg('user_id')::text
  AND (NOT sqlc.arg('only_active')::boolean OR channel."isArchived" = FALSE)
  AND (NOT sqlc.arg('only_noted')::boolean OR channel."lastNotedAt" IS NOT NULL)
  AND (
    sqlc.narg('pattern')::text IS NULL
    OR channel.name ILIKE sqlc.narg('pattern')::text
    OR (NOT sqlc.arg('name_only')::boolean AND channel.description ILIKE sqlc.narg('pattern')::text)
  )
  AND (sqlc.narg('since_id')::text IS NULL OR channel.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR channel.id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('by_last_noted')::boolean THEN channel."lastNotedAt" END DESC NULLS LAST,
  CASE WHEN sqlc.arg('by_last_noted')::boolean THEN channel.id END DESC,
  CASE WHEN NOT sqlc.arg('by_last_noted')::boolean THEN channel.id END DESC
LIMIT sqlc.arg('limit');

-- name: ChannelMutedList :many
SELECT channel.*
FROM channel
JOIN channel_muting ON channel_muting."channelId" = channel.id
WHERE channel_muting."userId" = sqlc.arg('user_id')::text
  AND (channel_muting."expiresAt" IS NULL OR channel_muting."expiresAt" > sqlc.arg('now')::timestamptz)
  AND (NOT sqlc.arg('only_active')::boolean OR channel."isArchived" = FALSE)
  AND (NOT sqlc.arg('only_noted')::boolean OR channel."lastNotedAt" IS NOT NULL)
  AND (
    sqlc.narg('pattern')::text IS NULL
    OR channel.name ILIKE sqlc.narg('pattern')::text
    OR (NOT sqlc.arg('name_only')::boolean AND channel.description ILIKE sqlc.narg('pattern')::text)
  )
  AND (sqlc.narg('since_id')::text IS NULL OR channel.id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR channel.id < sqlc.narg('until_id')::text)
ORDER BY
  CASE WHEN sqlc.arg('by_last_noted')::boolean THEN channel."lastNotedAt" END DESC NULLS LAST,
  CASE WHEN sqlc.arg('by_last_noted')::boolean THEN channel.id END DESC,
  CASE WHEN NOT sqlc.arg('by_last_noted')::boolean THEN channel.id END DESC
LIMIT sqlc.arg('limit');

-- name: ChannelFollowingCreate :exec
INSERT INTO channel_following (id, "followeeId", "followerId")
VALUES (sqlc.arg('id'), sqlc.arg('channel_id'), sqlc.arg('user_id'));

-- name: ChannelFollowingIncrement :exec
UPDATE channel SET "usersCount" = "usersCount" + 1 WHERE id = sqlc.arg('id');

-- name: ChannelFollowingDecrement :exec
UPDATE channel SET "usersCount" = GREATEST("usersCount" - 1, 0) WHERE id = sqlc.arg('id');

-- name: ChannelFollowingDelete :execrows
DELETE FROM channel_following
WHERE "followerId" = sqlc.arg('user_id') AND "followeeId" = sqlc.arg('channel_id');

-- name: ChannelFollowingExists :one
SELECT EXISTS (
  SELECT 1 FROM channel_following
  WHERE "followerId" = sqlc.arg('user_id') AND "followeeId" = sqlc.arg('channel_id')
);

-- name: ChannelMemberRole :one
SELECT role FROM channel_following
WHERE "followerId" = sqlc.arg('user_id') AND "followeeId" = sqlc.arg('channel_id');

-- name: ChannelMemberList :many
SELECT id AS member_id, "followerId" AS user_id, role
FROM channel_following
WHERE "followeeId" = sqlc.arg('channel_id')
  AND (sqlc.narg('since_id')::text IS NULL OR id > sqlc.narg('since_id')::text)
  AND (sqlc.narg('until_id')::text IS NULL OR id < sqlc.narg('until_id')::text)
ORDER BY id DESC
LIMIT sqlc.arg('limit');

-- name: ChannelMemberRoleUpdate :execrows
UPDATE channel_following SET role = sqlc.arg('role')
WHERE "followerId" = sqlc.arg('user_id') AND "followeeId" = sqlc.arg('channel_id');

-- name: ChannelModeratorExists :one
SELECT EXISTS (
  SELECT 1 FROM channel_following
  WHERE "followerId" = sqlc.arg('user_id') AND "followeeId" = sqlc.arg('channel_id')
    AND role = 'moderator'
);

-- name: ChannelThreadClose :execrows
UPDATE note SET "isClosed" = sqlc.arg('closed')
WHERE id = sqlc.arg('note_id') AND "channelId" IS NOT NULL AND "threadId" IS NULL;

-- name: ChannelThreadAcceptAnswer :execrows
UPDATE note SET "acceptedAnswerId" = sqlc.narg('answer_id')::text
WHERE id = sqlc.arg('note_id') AND "channelId" IS NOT NULL AND "threadId" IS NULL;

-- name: NoteClearAcceptedAnswer :exec
UPDATE note SET "acceptedAnswerId" = NULL
WHERE "acceptedAnswerId" = sqlc.arg('answer_id')::text;

-- name: ChannelFavoriteCreate :exec
INSERT INTO channel_favorite (id, "channelId", "userId")
VALUES (sqlc.arg('id'), sqlc.arg('channel_id'), sqlc.arg('user_id'));

-- name: ChannelFavoriteDelete :exec
DELETE FROM channel_favorite
WHERE "userId" = sqlc.arg('user_id') AND "channelId" = sqlc.arg('channel_id');

-- name: ChannelFavoriteExists :one
SELECT EXISTS (
  SELECT 1 FROM channel_favorite
  WHERE "userId" = sqlc.arg('user_id') AND "channelId" = sqlc.arg('channel_id')
);

-- name: ChannelMutingCreate :exec
INSERT INTO channel_muting (id, "userId", "channelId", "expiresAt")
VALUES (sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('channel_id'), sqlc.narg('expires_at'));

-- name: ChannelMutingDelete :exec
DELETE FROM channel_muting
WHERE "userId" = sqlc.arg('user_id') AND "channelId" = sqlc.arg('channel_id');

-- name: ChannelMutingExists :one
SELECT EXISTS (
  SELECT 1 FROM channel_muting
  WHERE "userId" = sqlc.arg('user_id') AND "channelId" = sqlc.arg('channel_id')
    AND ("expiresAt" IS NULL OR "expiresAt" > sqlc.arg('now')::timestamptz)
);

-- name: ChannelFollowingIDsOfUser :many
SELECT "followeeId" FROM channel_following WHERE "followerId" = sqlc.arg('user_id');

-- name: ChannelModeratorIDsOfUser :many
SELECT "followeeId" FROM channel_following
WHERE "followerId" = sqlc.arg('user_id') AND role = 'moderator';

-- name: ChannelMutingIDsOfUser :many
SELECT "channelId" FROM channel_muting
WHERE "userId" = sqlc.arg('user_id')
  AND ("expiresAt" IS NULL OR "expiresAt" > sqlc.arg('now')::timestamptz);

-- name: ChannelFavoriteIDsOfUser :many
SELECT "channelId" FROM channel_favorite WHERE "userId" = sqlc.arg('user_id');

-- name: ChannelLastReadsOfUser :many
SELECT "channelId" AS channel_id, "lastReadAt" AS last_read_at
FROM channel_read
WHERE "userId" = sqlc.arg('user_id') AND "channelId" = ANY(sqlc.arg('channel_ids')::varchar[]);

-- name: ChannelNoteCountDecrement :exec
UPDATE channel
SET "notesCount" = GREATEST("notesCount" - 1, 0)
WHERE id = sqlc.arg('id');

-- name: ChannelReadUpsert :exec
INSERT INTO channel_read (id, "userId", "channelId", "lastReadAt")
VALUES (
  sqlc.arg('id'), sqlc.arg('user_id'), sqlc.arg('channel_id'),
  sqlc.arg('last_read_at')::timestamptz
)
ON CONFLICT ("userId", "channelId") DO UPDATE
SET "lastReadAt" = GREATEST(channel_read."lastReadAt", EXCLUDED."lastReadAt");

-- name: ChannelUnreadFollowingExists :one
SELECT EXISTS (
  SELECT 1
  FROM channel_following AS f
  LEFT JOIN channel_read AS r
    ON r."channelId" = f."followeeId" AND r."userId" = f."followerId"
  JOIN channel AS c ON c.id = f."followeeId"
  WHERE f."followerId" = sqlc.arg('user_id')::text
    AND c."lastNotedAt" IS NOT NULL
    AND (r."lastReadAt" IS NULL OR r."lastReadAt" < c."lastNotedAt")
);
