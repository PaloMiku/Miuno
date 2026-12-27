-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- A conditional role no longer grants the administrator or moderator
-- privilege. Clear the flags that an older release left on such roles.

UPDATE "role"
SET "isAdministrator" = FALSE, "isModerator" = FALSE
WHERE "target" = 'conditional'
  AND ("isAdministrator" = TRUE OR "isModerator" = TRUE);
