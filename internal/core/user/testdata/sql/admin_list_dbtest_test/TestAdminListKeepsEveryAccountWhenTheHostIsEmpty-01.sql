-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

			INSERT INTO "user" (id, username, "usernameLower", "updatedAt", host)
			VALUES ($1, $2, $3, now(), $4)
