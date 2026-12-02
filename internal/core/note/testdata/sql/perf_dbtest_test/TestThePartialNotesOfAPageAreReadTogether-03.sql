-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

			INSERT INTO note (id, "userId", text, visibility, reactions)
			VALUES ($1, $2, $3, 'followers', $4::jsonb)