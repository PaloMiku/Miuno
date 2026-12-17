/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { shallowRef, computed, markRaw, reactive, watch } from 'vue';
import * as Misskey from 'misskey-js';
import { misskeyApi, misskeyApiGet } from '@/utility/misskey-api.js';
import { get, set } from '@/utility/idb-proxy.js';
import { normalizeEmojiCase, normalizeEmojiCategory } from '@@/js/emoji-name.js';

const storageCache = await get('emojis').catch((error: unknown) => {
	console.error('[storage] failed to load custom emojis', error);
	return undefined;
});
export const customEmojis = shallowRef<Misskey.entities.EmojiSimple[]>(Array.isArray(storageCache) ? storageCache : []);
export const customEmojisByCategory = computed<Map<string, Misskey.entities.EmojiSimple[]>>(() => {
	const index = new Map<string, Misskey.entities.EmojiSimple[]>();
	for (const emoji of customEmojis.value) {
		const category = normalizeEmojiCategory(emoji.category);
		let emojis = index.get(category);
		if (emojis == null) {
			emojis = [];
			index.set(category, emojis);
		}
		emojis.push(emoji);
	}
	return index;
});

export const customEmojiCategories = computed<[ ...string[], null ]>(() => {
	return markRaw([
		...Array.from(customEmojisByCategory.value.keys()).filter(category => category !== ''),
		null,
	]);
});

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

let persistTimer: number | null = null;

function schedulePersistEmojis() {
	if (persistTimer != null) window.clearTimeout(persistTimer);
	persistTimer = window.setTimeout(() => {
		persistTimer = null;
		void set('emojis', customEmojis.value).catch((error: unknown) => {
			console.error('[storage] failed to save custom emojis', error);
		});
	}, 200);
}

function cancelScheduledPersist() {
	if (persistTimer != null) {
		window.clearTimeout(persistTimer);
		persistTimer = null;
	}
}

export function addCustomEmoji(emoji: Misskey.entities.EmojiSimple) {
	const next: Misskey.entities.EmojiSimple[] = [];
	let replaced = false;
	for (const item of customEmojis.value) {
		if (normalizeEmojiCase(item.name) === normalizeEmojiCase(emoji.name)) {
			if (!replaced) {
				next.push(emoji);
				replaced = true;
			}
			continue;
		}
		next.push(item);
	}
	if (!replaced) next.unshift(emoji);
	customEmojis.value = next;
	schedulePersistEmojis();
}

export function updateCustomEmojis(emojis: Misskey.entities.EmojiSimple[]) {
	const incoming = new Map(emojis.map(emoji => [normalizeEmojiCase(emoji.name), emoji]));
	const next: Misskey.entities.EmojiSimple[] = [];
	const seen = new Set<string>();
	for (const item of customEmojis.value) {
		const key = normalizeEmojiCase(item.name);
		if (seen.has(key)) continue;
		seen.add(key);
		const replacement = incoming.get(key);
		if (replacement != null) {
			next.push(replacement);
			incoming.delete(key);
		} else {
			next.push(item);
		}
	}
	customEmojis.value = [...incoming.values(), ...next];
	schedulePersistEmojis();
}

export function removeCustomEmojis(emojis: Misskey.entities.EmojiSimple[]) {
	const names = new Set(emojis.map(emoji => normalizeEmojiCase(emoji.name)));
	customEmojis.value = customEmojis.value.filter(item => !names.has(normalizeEmojiCase(item.name)));
	schedulePersistEmojis();
}

export async function fetchCustomEmojis(force = false) {
	const now = Date.now();

	let res;
	if (force) {
		res = await misskeyApi('emojis', {});
	} else {
		const lastFetchedAt = await get('lastEmojisFetchedAt').catch((error: unknown) => {
			console.error('[storage] failed to load emoji cache timestamp', error);
			return undefined;
		});
		if (lastFetchedAt && (now - lastFetchedAt) < 1000 * 60 * 60) return;
		res = await misskeyApiGet('emojis', {});
	}

	cancelScheduledPersist();
	customEmojis.value = res.emojis;
	void set('emojis', res.emojis).catch((error: unknown) => {
		console.error('[storage] failed to save custom emojis', error);
	});
	void set('lastEmojisFetchedAt', now).catch((error: unknown) => {
		console.error('[storage] failed to save emoji cache timestamp', error);
	});
}
