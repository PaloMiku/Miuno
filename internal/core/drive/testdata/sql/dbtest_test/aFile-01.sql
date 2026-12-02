-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO drive_file (
			id, "userId", md5, name, type, size, "storedInternal", url
		)
		VALUES ($1, $2, $3, $4, 'image/png', 1024, TRUE, $5)
