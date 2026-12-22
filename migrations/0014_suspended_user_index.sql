-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- Every note list excludes the notes of suspended accounts with an anti join
-- on "user"."isSuspended". Most accounts are not suspended, so an index that
-- holds only the suspended ones keeps the check a tiny lookup instead of a
-- scan of the account table.
CREATE INDEX user_suspended_id_idx
    ON public."user" (id)
    WHERE "isSuspended" = TRUE;
