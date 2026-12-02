-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

			INSERT INTO following (id, "followeeId", "followerId")
			VALUES ($1, $2, $3)