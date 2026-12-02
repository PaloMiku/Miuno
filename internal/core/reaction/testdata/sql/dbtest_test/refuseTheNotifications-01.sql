-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		CREATE FUNCTION miuno_test_refuse_notifications() RETURNS trigger AS $$
		BEGIN
			RAISE EXCEPTION 'the notifications are refused by the test';
		END;
		$$ LANGUAGE plpgsql