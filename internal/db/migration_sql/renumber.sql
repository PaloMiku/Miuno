-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
UPDATE public."misskey_go_migrations" SET version = $2 WHERE version = $1;
