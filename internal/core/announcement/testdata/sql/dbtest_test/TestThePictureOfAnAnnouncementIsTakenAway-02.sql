-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		UPDATE announcement SET "imageUrl" = 'https://example.test/picture.png'
		WHERE id = $1