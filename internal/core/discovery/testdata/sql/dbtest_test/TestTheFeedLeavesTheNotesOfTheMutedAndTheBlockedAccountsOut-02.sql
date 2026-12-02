-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO blocking (id, "blockerId", "blockeeId")
		VALUES ($1, $2, $3)