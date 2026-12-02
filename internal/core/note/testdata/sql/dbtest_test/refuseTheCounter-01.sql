-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		CREATE FUNCTION miuno_test_refuse_counter() RETURNS trigger AS $$
		BEGIN
			IF NEW."notesCount" <> OLD."notesCount" THEN
				RAISE EXCEPTION 'the counter is refused by the test';
			END IF;
			RETURN NEW;
		END;
		$$ LANGUAGE plpgsql