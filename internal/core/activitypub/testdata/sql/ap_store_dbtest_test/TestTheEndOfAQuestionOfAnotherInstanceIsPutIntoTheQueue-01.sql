-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO "user" (id, username, "usernameLower", host, uri, "updatedAt")
		VALUES ('authorRemote', 'author', 'author', 'remote.example', 'https://remote.example/users/author', now())