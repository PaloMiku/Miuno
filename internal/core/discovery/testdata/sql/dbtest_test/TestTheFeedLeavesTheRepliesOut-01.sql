-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO note (id, "userId", "replyId", visibility, text)
		VALUES ($1, $2, $3, 'public', 'a reply to the note')