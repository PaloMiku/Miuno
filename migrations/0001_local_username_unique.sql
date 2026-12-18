-- SPDX-FileCopyrightText: Miuno
-- SPDX-License-Identifier: AGPL-3.0-only
--
-- The usernames of the local accounts share one namespace. The unique index
-- of the accounts pairs the username with the host, and the host of a local
-- account is null, so that index does not hold the local names apart. The
-- index of this migration holds the local names alone apart, so that a race
-- or a lookup that forgets the host cannot give two local accounts one name.
--
-- A database of v0.1.2 can already hold local accounts whose names differ
-- only by case, because the index of the accounts holds neither apart. The
-- names are made unique before the index is made: the account with the lowest
-- id keeps its name, and every later one gets its own id appended behind the
-- name it held. The suffix is lengthened further if that name is taken too.

DO $$
DECLARE
	conflict record;
	suffix text;
	new_username text;
	new_username_lower text;
	n integer;
BEGIN
	LOOP
		SELECT u.id, u.username, u."usernameLower"
		INTO conflict
		FROM "user" AS u
		WHERE u.host IS NULL
			AND EXISTS (
				SELECT 1
				FROM "user" AS earlier
				WHERE earlier.host IS NULL
					AND earlier."usernameLower" = u."usernameLower"
					AND earlier.id < u.id
			)
		ORDER BY u.id
		LIMIT 1;
		EXIT WHEN NOT FOUND;

		n := 0;
		LOOP
			suffix := '_' || conflict.id || CASE WHEN n = 0 THEN '' ELSE '_' || n::text END;
			new_username := left(conflict.username, 128 - length(suffix)) || suffix;
			new_username_lower := left(conflict."usernameLower", 128 - length(suffix)) || lower(suffix);
			EXIT WHEN NOT EXISTS (
				SELECT 1
				FROM "user"
				WHERE host IS NULL AND "usernameLower" = new_username_lower
			);
			n := n + 1;
		END LOOP;

		UPDATE "user"
		SET username = new_username, "usernameLower" = new_username_lower
		WHERE id = conflict.id;
	END LOOP;
END $$;

CREATE UNIQUE INDEX "IDX_user_local_usernameLower" ON "user" ("usernameLower") WHERE host IS NULL;
