-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The difficulty of the proof of work of the built-in Cap challenge service.
-- A null value keeps the configured default of captcha.challengeDifficulty.
ALTER TABLE meta ADD COLUMN "capDifficulty" integer;
