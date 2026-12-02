-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO note (id, "userId", visibility, "channelId", tags, "fileIds")
		VALUES
		  ($1, $4, 'public', $5, ARRAY['news']::varchar[], ARRAY[]::varchar[]),
		  ($2, $4, 'public', $5, ARRAY['news']::varchar[], ARRAY['file-1']::varchar[]),
		  ($3, $4, 'public', $5, ARRAY['other']::varchar[], ARRAY['file-2']::varchar[])