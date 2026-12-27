/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import * as Misskey from 'misskey-js';
import { Cache } from '@/utility/cache.js';
import { misskeyApi } from '@/utility/misskey-api.js';

async function fetchClips(): Promise<Misskey.entities.Clip[]> {
	const clips: Misskey.entities.Clip[] = [];
	let untilId: string | undefined;
	while (true) {
		const page = await misskeyApi('clips/list', { limit: 100, untilId });
		clips.push(...page);
		if (page.length < 100) break;
		const nextUntilId = page[page.length - 1]?.id;
		if (nextUntilId == null || nextUntilId === untilId) break;
		untilId = nextUntilId;
	}
	return clips;
}

export const clipsCache = new Cache<Misskey.entities.Clip[]>(1000 * 60 * 30, fetchClips);
export const rolesCache = new Cache(1000 * 60 * 30, () => misskeyApi('admin/roles/list', { limit: 30 }));
export const userListsCache = new Cache<Misskey.entities.UserList[]>(1000 * 60 * 30, () => misskeyApi('users/lists/list'));
export const antennasCache = new Cache<Misskey.entities.Antenna[]>(1000 * 60 * 30, () => misskeyApi('antennas/list', { limit: 30 }));
export const favoritedChannelsCache = new Cache<Misskey.entities.Channel[]>(1000 * 60 * 30, () => misskeyApi('channels/my-favorites', { limit: 100 }));
export const favoritedClipsCache = new Cache<Misskey.entities.Clip[]>(1000 * 60 * 30, () => misskeyApi('clips/my-favorites', {}));
