-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO channel_favorite (id, "userId", "channelId")
		VALUES ($1, $2, $3)