-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		UPDATE instance SET "isNotResponding" = TRUE, "notRespondingSince" = now() - interval '8 days'
		WHERE host = $1