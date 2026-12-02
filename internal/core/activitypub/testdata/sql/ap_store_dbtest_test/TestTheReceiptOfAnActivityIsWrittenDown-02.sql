-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		SELECT "suspensionState", "isNotResponding", "latestRequestReceivedAt"
		FROM instance WHERE host = $1