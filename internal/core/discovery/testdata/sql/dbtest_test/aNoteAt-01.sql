-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO note (id, "userId", visibility, text, uri, url, "userHost", reactions)
		VALUES ($1, $2, 'public', $3, NULLIF($4, ''), NULLIF($4, ''), $5, jsonb_build_object('like', $6::int))