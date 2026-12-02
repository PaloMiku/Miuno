-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO meta (id, federation) VALUES ('x', 'all')
		ON CONFLICT (id) DO UPDATE SET federation = 'all'