-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The longest body of a note that the accounts of this instance may send.
-- Instances that predate the setting keep the upstream default of 3000.

ALTER TABLE "meta" ADD COLUMN "maxNoteTextLength" integer DEFAULT 3000 NOT NULL;
