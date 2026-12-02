-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO instance (id, "firstRetrievedAt", host)
		VALUES ($1, now(), 'remote.example')