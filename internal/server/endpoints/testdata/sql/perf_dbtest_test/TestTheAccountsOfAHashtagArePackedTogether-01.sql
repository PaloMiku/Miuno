-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
UPDATE "user" SET tags = ARRAY[$1]::varchar[] WHERE id = $2