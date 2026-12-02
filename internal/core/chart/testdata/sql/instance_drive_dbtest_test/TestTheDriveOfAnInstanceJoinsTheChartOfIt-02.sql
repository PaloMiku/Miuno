-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO "user" (id, username, "usernameLower", host, uri, "updatedAt")
		VALUES ($1, 'bob', 'bob', 'remote.example', 'https://remote.example/users/bob', now())