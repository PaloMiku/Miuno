-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO following (id, "followeeId", "followerId")
		SELECT 'f' || lpad(i::text, 10, '0'), 'u' || lpad(i::text, 10, '0'), $1
		FROM generate_series(2, 201) AS i