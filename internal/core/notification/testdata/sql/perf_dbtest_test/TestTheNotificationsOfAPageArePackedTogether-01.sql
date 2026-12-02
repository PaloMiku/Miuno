-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO "user" (id, username, "usernameLower", "updatedAt")
		VALUES ($1, 'viewer', 'viewer', now())