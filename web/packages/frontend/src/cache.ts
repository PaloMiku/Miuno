/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import * as Misskey from 'misskey-js';
import { Cache } from '@/utility/cache.js';
import { misskeyApi } from '@/utility/misskey-api.js';

/** 常驻列表缓存条目上限，避免账号数据量较大时长期占用内存。 */
const MAX_CLIPS = 1000;
const MAX_USER_LISTS = 500;

async function fetchClips(): Promise<Misskey.entities.Clip[]> {
	const clips: Misskey.entities.Clip[] = [];
	let untilId: string | undefined;
	while (clips.length < MAX_CLIPS) {
		const page = await misskeyApi('clips/list', { limit: 100, untilId });
		clips.push(...page.slice(0, MAX_CLIPS - clips.length));
		if (page.length < 100 || clips.length >= MAX_CLIPS) break;
		const nextUntilId = page[page.length - 1]?.id;
		if (nextUntilId == null || nextUntilId === untilId) break;
		untilId = nextUntilId;
	}
	return clips;
}

export const clipsCache = new Cache<Misskey.entities.Clip[]>(1000 * 60 * 30, fetchClips);
export const rolesCache = new Cache(1000 * 60 * 30, () => misskeyApi('admin/roles/list', { limit: 30 }));
export const userListsCache = new Cache<Misskey.entities.UserList[]>(1000 * 60 * 30, () => misskeyApi('users/lists/list').then(lists => lists.slice(0, MAX_USER_LISTS)));
export const antennasCache = new Cache<Misskey.entities.Antenna[]>(1000 * 60 * 30, () => misskeyApi('antennas/list', { limit: 30 }));
export const favoritedChannelsCache = new Cache<Misskey.entities.Channel[]>(1000 * 60 * 30, () => misskeyApi('channels/my-favorites', { limit: 100 }));
export const favoritedClipsCache = new Cache<Misskey.entities.Clip[]>(1000 * 60 * 30, () => misskeyApi('clips/my-favorites', {}).then(clips => clips.slice(0, MAX_CLIPS)));
