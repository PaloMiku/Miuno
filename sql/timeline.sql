-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The timelines of the accounts of the instance.
--
-- The upstream implementation lives in
-- packages/backend/src/server/api/endpoints/notes/timeline.ts. The timelines
-- read the identifiers of the accounts and of the channels the caller
-- follows, and the channels the caller muted, for the notes of a muted
-- channel are not in the timeline of the caller.

-- name: TimelineFollowees :many
SELECT "followeeId" FROM following WHERE "followerId" = sqlc.arg('user_id');

-- name: TimelineFollowedChannels :many
SELECT "followeeId" FROM channel_following WHERE "followerId" = sqlc.arg('user_id');

-- name: TimelineMutedChannels :many
SELECT "channelId" FROM channel_muting
WHERE "userId" = sqlc.arg('user_id') AND ("expiresAt" IS NULL OR "expiresAt" > now());
