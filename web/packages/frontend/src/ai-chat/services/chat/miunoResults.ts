/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type * as Misskey from 'misskey-js';
import type { ToolResultContentParam } from '../providers/types.js';

export type MiunoTrend = {
	tag: string
	usersCount: number | null
};

export type MiunoResultCard =
	| { type: 'note'; key: string; note: Misskey.entities.Note }
	| { type: 'user'; key: string; user: Misskey.entities.User }
	| { type: 'notification'; key: string; notification: Misskey.entities.Notification }
	| { type: 'announcement'; key: string; announcement: Misskey.entities.Announcement }
	| { type: 'trends'; key: string; trends: MiunoTrend[] }
	| { type: 'emojis'; key: string; emojis: Misskey.entities.EmojiSimple[]; total: number };

const MAX_STORED_EMOJIS = 60;

const DIRECT_TOOL_ENDPOINTS: Record<string, string> = {
	miuno_notes_timeline: 'notes/timeline',
	miuno_notes_local_timeline: 'notes/local-timeline',
	miuno_notes_global_timeline: 'notes/global-timeline',
	miuno_notes_hybrid_timeline: 'notes/hybrid-timeline',
	miuno_notes_show: 'notes/show',
	miuno_notes_search: 'notes/search',
	miuno_i_notifications: 'i/notifications',
	miuno_users_show: 'users/show',
	miuno_emojis: 'emojis',
	miuno_hashtags_trend: 'hashtags/trend',
	miuno_announcements: 'announcements',
};

const NOTE_LIST_ENDPOINTS = new Set([
	'notes/children',
	'notes/conversation',
	'notes/featured',
	'notes/global-timeline',
	'notes/hybrid-timeline',
	'notes/local-timeline',
	'notes/mentions',
	'notes/polls/recommendation',
	'notes/renotes',
	'notes/replies',
	'notes/search',
	'notes/search-by-tag',
	'notes/timeline',
	'notes/user-list-timeline',
	'users/featured-notes',
	'users/notes',
	'channels/timeline',
	'clips/notes',
	'antennas/notes',
]);

const USER_LIST_ENDPOINTS = new Set([
	'users',
	'users/search',
	'users/search-by-username-and-host',
	'users/recommendation',
	'hashtags/users',
	'pinned-users',
]);

const isRecord = (value: unknown): value is Record<string, unknown> =>
	typeof value === 'object' && value !== null && !Array.isArray(value);

const isNote = (value: unknown): value is Misskey.entities.Note => {
	if (!isRecord(value)) return false;
	return (
		typeof value.id === 'string' &&
		typeof value.createdAt === 'string' &&
		isRecord(value.user) &&
		typeof value.user.id === 'string'
	);
};

const isUser = (value: unknown): value is Misskey.entities.User => {
	if (!isRecord(value)) return false;
	return typeof value.id === 'string' && typeof value.username === 'string';
};

const isNotification = (value: unknown): value is Misskey.entities.Notification => {
	if (!isRecord(value)) return false;
	return (
		typeof value.id === 'string' &&
		typeof value.type === 'string' &&
		typeof value.createdAt === 'string'
	);
};

const isAnnouncement = (value: unknown): value is Misskey.entities.Announcement => {
	if (!isRecord(value)) return false;
	return (
		typeof value.id === 'string' &&
		typeof value.title === 'string' &&
		typeof value.text === 'string' &&
		typeof value.createdAt === 'string'
	);
};

const isEmoji = (value: unknown): value is Misskey.entities.EmojiSimple => {
	if (!isRecord(value)) return false;
	return (
		typeof value.name === 'string' &&
		typeof value.url === 'string' &&
		Array.isArray(value.aliases)
	);
};

const normalizeTag = (tag: string): string => tag.replace(/^#+/, '').trim();

const parseTrend = (value: unknown): MiunoTrend | null => {
	if (typeof value === 'string') {
		const tag = normalizeTag(value);
		return tag ? { tag, usersCount: null } : null;
	}
	if (!isRecord(value) || typeof value.tag !== 'string') return null;
	const tag = normalizeTag(value.tag);
	if (!tag) return null;
	const usersCount =
		typeof value.usersCount === 'number'
			? value.usersCount
			: typeof value.attachedUsersCount === 'number'
				? value.attachedUsersCount
				: null;
	return { tag, usersCount };
};

const extractText = (content: ToolResultContentParam): string => {
	if (typeof content === 'string') return content;
	return content
		.filter((part): part is Extract<typeof part, { type: 'text' }> => part.type === 'text')
		.map((part) => part.text)
		.join('\n');
};

const parseContent = (content: ToolResultContentParam): unknown => {
	const text = extractText(content).trim();
	if (!text) return null;
	try {
		return JSON.parse(text);
	} catch {
		return null;
	}
};

const resolveEndpoint = (name: string, input: unknown): string | null => {
	if (name === 'miuno_call_endpoint') {
		return isRecord(input) && typeof input.endpoint === 'string' ? input.endpoint : null;
	}
	return DIRECT_TOOL_ENDPOINTS[name] ?? null;
};

/**
 * 将 Miuno 工具结果中的实体整理成可在对话内原生渲染的卡片。
 * 只收集成功结果、可识别的实体，并按 id 去重；原始工具结果不改动。
 */
export const createMiunoCardCollector = () => {
	const cards: MiunoResultCard[] = [];
	const seen = new Set<string>();
	let trendsCard: Extract<MiunoResultCard, { type: 'trends' }> | null = null;
	let emojisCard: Extract<MiunoResultCard, { type: 'emojis' }> | null = null;

	const addNote = (value: unknown) => {
		if (!isNote(value)) return;
		const key = `note:${value.id}`;
		if (seen.has(key)) return;
		seen.add(key);
		cards.push({ type: 'note', key, note: value });
	};

	const addNotes = (value: unknown) => {
		if (!Array.isArray(value)) return;
		for (const item of value) addNote(item);
	};

	const addUser = (value: unknown) => {
		if (!isUser(value)) return;
		const key = `user:${value.id}`;
		if (seen.has(key)) return;
		seen.add(key);
		cards.push({ type: 'user', key, user: value });
	};

	const addUsers = (value: unknown) => {
		if (!Array.isArray(value)) return;
		for (const item of value) addUser(item);
	};

	const addUserOrUsers = (value: unknown) => {
		if (Array.isArray(value)) addUsers(value);
		else addUser(value);
	};

	const addNestedUsers = (value: unknown, field: string, fallbackField?: string) => {
		if (!Array.isArray(value)) return;
		for (const item of value) {
			if (!isRecord(item)) continue;
			const nested = item[field] ?? (fallbackField != null ? item[fallbackField] : undefined);
			addUser(nested);
		}
	};

	const addNotification = (value: unknown) => {
		if (!isNotification(value)) return;
		const key = `notification:${value.id}`;
		if (seen.has(key)) return;
		seen.add(key);
		cards.push({ type: 'notification', key, notification: value });
	};

	const addNotifications = (value: unknown) => {
		if (!Array.isArray(value)) return;
		for (const item of value) addNotification(item);
	};

	const addAnnouncement = (value: unknown) => {
		if (!isAnnouncement(value)) return;
		const key = `announcement:${value.id}`;
		if (seen.has(key)) return;
		seen.add(key);
		cards.push({ type: 'announcement', key, announcement: value });
	};

	const addAnnouncements = (value: unknown) => {
		if (!Array.isArray(value)) return;
		for (const item of value) addAnnouncement(item);
	};

	const addTrends = (value: unknown) => {
		const items = Array.isArray(value) ? value : [value];
		for (const item of items) {
			const trend = parseTrend(item);
			if (!trend) continue;
			const key = `trend:${trend.tag.toLowerCase()}`;
			if (seen.has(key)) continue;
			seen.add(key);
			if (!trendsCard) {
				trendsCard = { type: 'trends', key: 'trends', trends: [] };
				cards.push(trendsCard);
			}
			trendsCard.trends.push(trend);
		}
	};

	const addEmojis = (value: unknown) => {
		if (!isRecord(value) || !Array.isArray(value.emojis)) return;
		for (const item of value.emojis) {
			if (!isEmoji(item)) continue;
			const key = `emoji:${item.name}`;
			if (seen.has(key)) continue;
			seen.add(key);
			if (!emojisCard) {
				emojisCard = { type: 'emojis', key: 'emojis', emojis: [], total: 0 };
				cards.push(emojisCard);
			}
			emojisCard.total += 1;
			if (emojisCard.emojis.length < MAX_STORED_EMOJIS) {
				emojisCard.emojis.push(item);
			}
		}
	};

	const addToolResult = (name: string, input: unknown, content: ToolResultContentParam) => {
		const endpoint = resolveEndpoint(name, input);
		if (!endpoint) return;
		const data = parseContent(content);
		if (data == null) return;

		if (endpoint === 'notes/show') {
			addNote(data);
		} else if (endpoint === 'notes/create') {
			if (isRecord(data)) addNote(data.createdNote);
		} else if (NOTE_LIST_ENDPOINTS.has(endpoint)) {
			addNotes(data);
		} else if (endpoint === 'i/favorites') {
			if (Array.isArray(data)) {
				for (const item of data) {
					if (isRecord(item)) addNote(item.note);
				}
			}
		} else if (endpoint === 'users/show') {
			addUserOrUsers(data);
		} else if (endpoint === 'i') {
			addUser(data);
		} else if (USER_LIST_ENDPOINTS.has(endpoint)) {
			addUsers(data);
		} else if (endpoint === 'users/followers') {
			addNestedUsers(data, 'follower', 'followee');
		} else if (endpoint === 'users/following' || endpoint === 'following/list') {
			addNestedUsers(data, 'followee', 'follower');
		} else if (endpoint === 'blocking/list') {
			addNestedUsers(data, 'blockee');
		} else if (endpoint === 'mute/list' || endpoint === 'renote-mute/list') {
			addNestedUsers(data, 'mutee');
		} else if (endpoint === 'i/notifications' || endpoint === 'i/notifications-grouped') {
			addNotifications(data);
		} else if (endpoint === 'announcements') {
			addAnnouncements(data);
		} else if (endpoint === 'announcements/show') {
			addAnnouncement(data);
		} else if (endpoint === 'hashtags/trend' || endpoint === 'hashtags/list') {
			addTrends(data);
		} else if (endpoint === 'hashtags/show') {
			addTrends(data);
		} else if (endpoint === 'hashtags/search') {
			if (Array.isArray(data)) addTrends(data);
		} else if (endpoint === 'emojis') {
			addEmojis(data);
		}
	};

	return { cards, addToolResult };
};
