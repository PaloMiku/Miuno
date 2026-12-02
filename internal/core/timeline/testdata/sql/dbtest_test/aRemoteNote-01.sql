-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO note (id, "userId", visibility, text, uri, url, "userHost")
		VALUES ($1, $2, $3, $4, $5, $5, $6)