/*
 * SPDX-FileCopyrightText: syuilo and other misskey contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type { SortOrder } from '@/components/MkSortOrderEditor.define.js';
import type { EmojiSearchQuery, GridSortOrderKey } from '@/pages/admin/custom-emojis-manager.impl.js';

/**
 * A filter that is actually applied to the current list request. Both views
 * render these so the manager never hides a condition that is still narrowing
 * the result set.
 */
export type ActiveEmojiFilter = {
	field: ActiveEmojiFilterField;
	value: string;
};

export type ActiveEmojiFilterField =
	| 'name'
	| 'category'
	| 'aliases'
	| 'type'
	| 'license'
	| 'host'
	| 'uri'
	| 'publicUrl'
	| 'sensitive'
	| 'localOnly'
	| 'roles'
	| 'updatedAtFrom'
	| 'updatedAtTo'
	| 'sort';

const LOCAL_TEXT_FIELDS = ['name', 'category', 'aliases', 'type', 'license'] as const;

const REMOTE_TEXT_FIELDS = ['name', 'host', 'license', 'uri', 'publicUrl'] as const;

/**
 * The applied conditions of a local-list query, in a stable order. Empty text
 * fields, an unset tri-state and an empty role list are not filters.
 */
export function activeLocalFilters(query: EmojiSearchQuery): ActiveEmojiFilter[] {
	const filters: ActiveEmojiFilter[] = [];
	for (const field of LOCAL_TEXT_FIELDS) {
		const value = query[field];
		if (value != null && value.trim() !== '') filters.push({ field, value });
	}
	if (query.sensitive != null) filters.push({ field: 'sensitive', value: query.sensitive });
	if (query.localOnly != null) filters.push({ field: 'localOnly', value: query.localOnly });
	if (query.roles.length > 0) filters.push({ field: 'roles', value: query.roles.map(it => it.name).join(', ') });
	if (query.updatedAtFrom != null && query.updatedAtFrom !== '') filters.push({ field: 'updatedAtFrom', value: query.updatedAtFrom });
	if (query.updatedAtTo != null && query.updatedAtTo !== '') filters.push({ field: 'updatedAtTo', value: query.updatedAtTo });
	return filters;
}

export type RemoteEmojiQuery = {
	name: string | null;
	host: string | null;
	license: string | null;
	uri: string | null;
	publicUrl: string | null;
};

/** The applied conditions of a remote-list query. */
export function activeRemoteFilters(query: RemoteEmojiQuery): ActiveEmojiFilter[] {
	const filters: ActiveEmojiFilter[] = [];
	for (const field of REMOTE_TEXT_FIELDS) {
		const value = query[field];
		if (value != null && value.trim() !== '') filters.push({ field, value });
	}
	return filters;
}

/** Human-readable sort keys, matching the order the backend receives. */
export function describeSortOrders(orders: SortOrder<GridSortOrderKey>[]): string {
	return orders.map(({ key, direction }) => `${direction}${key}`).join(', ');
}

/** Removes one text/tri-state/date condition, keeping every other condition. */
export function clearLocalFilter(query: EmojiSearchQuery, field: ActiveEmojiFilterField): EmojiSearchQuery {
	const next = { ...query };
	switch (field) {
		case 'name':
		case 'category':
		case 'aliases':
		case 'type':
		case 'license':
		case 'updatedAtFrom':
		case 'updatedAtTo':
		case 'sensitive':
		case 'localOnly':
			next[field] = null;
			break;
		case 'roles':
			next.roles = [];
			break;
		// The remote-only fields never apply to a local query.
		case 'host':
		case 'uri':
		case 'publicUrl':
		case 'sort':
			break;
	}
	return next;
}

/** Removes one remote condition. */
export function clearRemoteFilter(query: RemoteEmojiQuery, field: ActiveEmojiFilterField): RemoteEmojiQuery {
	const next = { ...query };
	if (field === 'name' || field === 'host' || field === 'license' || field === 'uri' || field === 'publicUrl') {
		next[field] = null;
	}
	return next;
}

/** True when the query narrows the result set in any way. */
