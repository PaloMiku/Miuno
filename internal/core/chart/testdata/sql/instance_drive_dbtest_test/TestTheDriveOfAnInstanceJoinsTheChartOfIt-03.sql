-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		SELECT "___drive_totalFiles", "___drive_incFiles", "___drive_incUsage", "___drive_decFiles", "___drive_decUsage"
		FROM __chart__instance WHERE "group" = 'remote.example' ORDER BY id DESC LIMIT 1