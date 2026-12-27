-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Clear temporary second-factor secrets that older releases left behind after
-- enabling the second factor.

UPDATE user_profile
SET "twoFactorTempSecret" = NULL
WHERE "twoFactorEnabled" = TRUE
  AND "twoFactorTempSecret" IS NOT NULL;
