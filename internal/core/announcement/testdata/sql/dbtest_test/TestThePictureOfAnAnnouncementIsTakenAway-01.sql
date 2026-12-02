-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO announcement (id, "updatedAt", title, text, "imageUrl")
		VALUES ($1, now(), 'a title', 'a text', 'https://example.test/picture.png')