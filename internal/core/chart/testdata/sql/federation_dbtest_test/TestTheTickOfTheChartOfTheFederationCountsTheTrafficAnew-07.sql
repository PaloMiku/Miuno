-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		SELECT "___sub", "___pub", "___pubsub", "___subActive", "___pubActive" FROM __chart__federation
		ORDER BY id DESC LIMIT 1