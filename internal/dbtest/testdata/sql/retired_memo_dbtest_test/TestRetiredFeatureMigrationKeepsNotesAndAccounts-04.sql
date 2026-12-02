-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
SELECT policies = '{"pinLimit":3}'::jsonb FROM meta WHERE id = 'retired-meta'