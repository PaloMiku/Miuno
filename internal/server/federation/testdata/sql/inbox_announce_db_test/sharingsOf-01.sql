-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
SELECT id FROM note WHERE "renoteId" = $1 ORDER BY id