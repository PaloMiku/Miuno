-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
SELECT count(*) FILTER (WHERE id = 'memo-entry'), count(*) FILTER (WHERE id IN ('other-scope', 'other-key')) FROM registry_item