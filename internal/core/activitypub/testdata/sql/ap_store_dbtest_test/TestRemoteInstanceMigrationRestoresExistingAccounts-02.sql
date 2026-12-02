-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO "user" (id, username, "usernameLower", "updatedAt") VALUES ('local', 'local', 'local', now());
		INSERT INTO following (id, "followerId", "followeeId", "followeeHost")
		SELECT 'relation', 'local', id, host FROM "user" WHERE host = 'old.example' LIMIT 1