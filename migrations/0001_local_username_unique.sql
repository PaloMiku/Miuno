-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The usernames of the local accounts share one namespace. The unique index
-- of the accounts pairs the username with the host, and the host of a local
-- account is null, so that index does not hold the local names apart. The
-- index of this migration holds the local names alone apart, so that a race
-- or a lookup that forgets the host cannot give two local accounts one name.

CREATE UNIQUE INDEX "IDX_user_local_usernameLower" ON "user" ("usernameLower") WHERE host IS NULL;
