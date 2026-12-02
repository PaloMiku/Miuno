-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO channel_read (id, "userId", "channelId", "lastReadAt")
		SELECT $1, f."followerId", f."followeeId", c."lastNotedAt"
		FROM channel_following AS f
		JOIN channel AS c ON c.id = f."followeeId"