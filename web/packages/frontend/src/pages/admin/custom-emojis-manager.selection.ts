/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type { EmojiRow } from '@/pages/admin/custom-emojis-manager.impl.js';

/** The only fields selection needs, so remote rows can use it too. */
export type Selectable = Pick<EmojiRow, 'id' | 'checked'>;

/**
 * Selection is always a set of stable Emoji ids, never row positions: rows are
 * rebuilt on every page load and their order changes with sorting.
 *
 * The table mirrors the selection into `EmojiRow.checked` because the grid
 * owns the checkbox cell. The card view will keep the same id set directly.
 */
export function selectedIdsOf(rows: readonly Selectable[]): string[] {
	return rows.filter(it => it.checked).map(it => it.id);
}

export function countSelected(rows: readonly Selectable[]): number {
	return rows.reduce((count, it) => count + (it.checked ? 1 : 0), 0);
}

/** Keeps only the ids that are on the current page. */
export function pruneSelection(ids: Iterable<string>, rows: readonly Selectable[]): Set<string> {
	const visible = new Set(rows.map(it => it.id));
	const result = new Set<string>();
	for (const id of ids) {
		if (visible.has(id)) result.add(id);
	}
	return result;
}

export function toggleId(ids: Set<string>, id: string): Set<string> {
	const next = new Set(ids);
	if (next.has(id)) next.delete(id);
	else next.add(id);
	return next;
}
