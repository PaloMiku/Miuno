-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO note (id, "userId", visibility, text, uri, "userHost")
		VALUES ($1, $2, 'followers', $3, $4, $5)