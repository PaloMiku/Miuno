-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

			INSERT INTO "user" (id, username, "usernameLower", host, uri, "updatedAt")
			VALUES ($1, $2, $2, $3, $4, now())