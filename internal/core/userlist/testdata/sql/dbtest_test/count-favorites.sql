-- SPDX-FileCopyrightText: misskey-go contributors
-- SPDX-License-Identifier: AGPL-3.0-only

		SELECT count(*) FROM user_list_favorite WHERE "userListId" = $1
