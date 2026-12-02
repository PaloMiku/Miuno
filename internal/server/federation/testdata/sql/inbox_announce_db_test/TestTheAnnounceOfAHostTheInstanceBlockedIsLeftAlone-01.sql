-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO meta (id, federation, "blockedHosts") VALUES ('x', 'all', '{blocked.example}')
		ON CONFLICT (id) DO UPDATE SET federation = 'all', "blockedHosts" = '{blocked.example}'