-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

			INSERT INTO poll_vote (id, "userId", "noteId", choice)
			VALUES ($1, $2, $3, $4)