-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		CREATE TRIGGER miuno_test_refuse_notifications
		BEFORE INSERT ON notification_timeline
		FOR EACH ROW EXECUTE FUNCTION miuno_test_refuse_notifications()