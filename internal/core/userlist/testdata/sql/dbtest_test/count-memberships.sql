-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		SELECT count(*) FROM user_list_membership WHERE "userListId" = $1
