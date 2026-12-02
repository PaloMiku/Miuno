-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		SELECT "lastReadAt" FROM channel_read
		WHERE "userId" = $1 AND "channelId" = $2