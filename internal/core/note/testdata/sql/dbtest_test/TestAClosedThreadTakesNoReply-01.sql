-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO channel (id, "userId", name, "pinnedNoteIds", rules)
		VALUES ($1, $2, 'closed', '{}', '{}')
