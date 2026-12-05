-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only

UPDATE note_lottery_audit SET action = 'changed' WHERE id = $1
