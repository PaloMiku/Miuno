-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		UPDATE "user" SET "makeNotesHiddenBefore" = 0 WHERE id = $1