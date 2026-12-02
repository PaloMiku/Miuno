-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		CREATE FUNCTION miuno_test_refuse_counts() RETURNS trigger AS $$
		BEGIN
			IF NEW."reactions" IS DISTINCT FROM OLD."reactions" THEN
				RAISE EXCEPTION 'the counts are refused by the test';
			END IF;
			RETURN NEW;
		END;
		$$ LANGUAGE plpgsql