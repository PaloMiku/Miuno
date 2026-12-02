-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		UPDATE channel SET "lastNotedAt" = $1 WHERE "userId" = $2