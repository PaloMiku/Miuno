/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { shallowRef, reactive, watch } from 'vue';
import * as Misskey from 'misskey-js';
import { misskeyApi, misskeyApiGet } from '@/misskey-api.js';
import { normalizeEmojiCase } from '@@/js/emoji-name.js';

function get(key: string) {
	try {
		const value = localStorage.getItem(key);
		if (value === null) return null;
		return JSON.parse(value);
	} catch (error) {
		console.error('[storage] failed to read', key, error);
		return null;
	}
}

function set(key: string, value: any) {
	try {
		localStorage.setItem(key, JSON.stringify(value));
	} catch (error) {
		console.error('[storage] failed to write', key, error);
	}
}

const storageCache = await get('emojis');
export const customEmojis = shallowRef<Misskey.entities.EmojiSimple[]>(Array.isArray(storageCache) ? storageCache : []);

export const customEmojisMap = reactive(new Map<string, Misskey.entities.EmojiSimple>());
watch(customEmojis, emojis => {
	customEmojisMap.clear();
	for (const emoji of emojis) {
		customEmojisMap.set(emoji.name, emoji);
	}
}, { immediate: true });

export function findCustomEmoji(name: string): Misskey.entities.EmojiSimple | null {
	const exact = customEmojisMap.get(name);
	if (exact != null) return exact;
	const normalized = normalizeEmojiCase(name);
	for (const emoji of customEmojis.value) {
		if (normalizeEmojiCase(emoji.name) === normalized) return emoji;
	}
	return null;
}

export async function fetchCustomEmojis(force = false) {
	const now = Date.now();

	let res;
	if (force) {
		res = await misskeyApi('emojis', {});
	} else {
		const lastFetchedAt = await get('lastEmojisFetchedAt');
		if (lastFetchedAt && (now - lastFetchedAt) < 1000 * 60 * 60) return;
		res = await misskeyApiGet('emojis', {});
	}

	customEmojis.value = res.emojis;
	set('emojis', res.emojis);
	set('lastEmojisFetchedAt', now);
}
