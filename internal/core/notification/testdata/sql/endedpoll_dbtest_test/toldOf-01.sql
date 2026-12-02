-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		SELECT count(*) FROM notification_timeline WHERE "userId" = $1