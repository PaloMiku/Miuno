-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

			INSERT INTO channel_following (id, "followeeId", "followerId", role)
			VALUES ($1, $2, $3, $4)