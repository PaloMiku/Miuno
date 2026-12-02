-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

			INSERT INTO following (id, "followerId", "followeeId", "followerHost", "followeeHost")
			VALUES ($1, $2, $3, $4, $5)