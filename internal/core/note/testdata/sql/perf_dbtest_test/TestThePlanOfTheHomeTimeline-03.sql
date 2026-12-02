-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO note (id, "userId", text, visibility)
		SELECT 'n' || lpad(i::text, 12, '0'),
			'u' || lpad((1 + (i % $1))::text, 10, '0'),
			'note ' || i,
			'public'
		FROM generate_series(1, $2) AS i