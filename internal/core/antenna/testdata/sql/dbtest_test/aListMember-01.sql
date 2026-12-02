-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		INSERT INTO user_list_membership (id, "userId", "userListId", "userListUserId")
		VALUES ($1, $2, $3, $3)
