-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO "note" (id, "userId", visibility, "userHost", "hasPoll")
		VALUES ($1, $2, 'public', $3, TRUE)