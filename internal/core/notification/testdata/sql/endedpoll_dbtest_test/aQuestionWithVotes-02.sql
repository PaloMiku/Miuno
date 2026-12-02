-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO poll ("noteId", multiple, choices, votes, "noteVisibility", "userId", "userHost")
		VALUES ($1, FALSE, $2, $3, 'public', $4, $5)