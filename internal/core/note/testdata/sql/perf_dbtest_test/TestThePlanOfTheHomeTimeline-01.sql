-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO "user" (id, username, "usernameLower", "updatedAt")
		SELECT 'u' || lpad(i::text, 10, '0'), 'user' || i, 'user' || i, now()
		FROM generate_series(1, $1) AS i