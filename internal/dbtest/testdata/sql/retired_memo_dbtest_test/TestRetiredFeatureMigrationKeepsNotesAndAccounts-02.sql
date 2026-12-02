-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
SELECT count(*) FROM unnest(ARRAY['antenna','clip','clip_note','clip_favorite','flash','flash_like']) AS name WHERE to_regclass(name) IS NOT NULL