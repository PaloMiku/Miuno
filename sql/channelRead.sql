-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The moments an account last read a channel.

-- name: ChannelReadOfUserAndChannel :one
SELECT * FROM channel_read
WHERE "userId" = sqlc.arg('user_id')::text AND "channelId" = sqlc.arg('channel_id')::text;
