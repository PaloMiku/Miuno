-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO note (id, "userId", visibility, text, "fileIds")
		VALUES ($1, $2, 'public', $3, ARRAY[$4]::character varying[])
