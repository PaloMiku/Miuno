-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

			INSERT INTO "user" (id, username, "usernameLower", "updatedAt", host, uri)
			VALUES ($1, $2, $2, now(), $3, $4)