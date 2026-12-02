-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		SELECT "___notes_total", "___notes_inc" FROM __chart__instance
		WHERE "group" = 'remote.example' ORDER BY id DESC LIMIT 1