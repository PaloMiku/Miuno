-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
UPDATE channel SET "lastNotedAt" = now() WHERE id = $1