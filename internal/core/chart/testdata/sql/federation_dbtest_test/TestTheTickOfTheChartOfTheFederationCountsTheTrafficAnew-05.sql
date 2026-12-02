-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

			INSERT INTO instance (id, "firstRetrievedAt", host, "suspensionState", "isNotResponding")
			VALUES ($1, now(), $2, $3, $4)