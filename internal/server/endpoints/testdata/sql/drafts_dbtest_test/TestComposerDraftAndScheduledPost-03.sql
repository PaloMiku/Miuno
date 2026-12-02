-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
SELECT count(*) FROM note WHERE "userId" = $1 AND text = 'example'