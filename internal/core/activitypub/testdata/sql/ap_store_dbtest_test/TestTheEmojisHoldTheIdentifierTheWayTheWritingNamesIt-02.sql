-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
SELECT "originalUrl" FROM emoji WHERE host = $1 AND name = $2