-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only
-- Remove the account-synchronised contents of the retired memo widget.
DELETE FROM registry_item
WHERE key = 'memo' AND scope = ARRAY['client', 'base']::varchar[] AND domain IS NULL;
