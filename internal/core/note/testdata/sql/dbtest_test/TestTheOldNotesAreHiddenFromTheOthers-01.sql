-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		UPDATE "user" SET "makeNotesHiddenBefore" = $1 WHERE id = $2