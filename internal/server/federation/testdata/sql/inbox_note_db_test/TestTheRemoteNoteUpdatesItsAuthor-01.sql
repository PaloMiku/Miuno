-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
INSERT INTO note (id, "userId", visibility, uri, url, "userHost") VALUES ($1, $2, 'public', $3, $3, $4)