-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO "user" (id, username, "usernameLower", "updatedAt") VALUES ('memo-user', 'memo-user', 'memo-user', now());
		INSERT INTO registry_item (id, "updatedAt", "userId", key, scope, value) VALUES
		('memo-entry', now(), 'memo-user', 'memo', ARRAY['client','base'], '"old memo"'),
		('other-scope', now(), 'memo-user', 'memo', ARRAY['client','other'], '"keep"'),
		('other-key', now(), 'memo-user', 'visibility', ARRAY['client','base'], '"keep"');