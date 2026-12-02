-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO muting (id, "muterId", "muteeId")
		VALUES ($1, $2, $3)