-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

			INSERT INTO emoji (id, name, host, "originalUrl", "publicUrl")
			VALUES ($1, $2, $3, $4, $4)