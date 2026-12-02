-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		SELECT count(*) FROM note_reaction WHERE "noteId" = $1 AND "userId" = $2