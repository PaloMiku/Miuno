-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO webhook (id, "userId", name, "on", url, secret)
		VALUES ($1, $2, 'test', ARRAY['note'], $3, 'secret')