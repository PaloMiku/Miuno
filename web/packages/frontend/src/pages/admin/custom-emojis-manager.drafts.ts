/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type { GridItem } from '@/pages/admin/custom-emojis-manager.impl.js';

/**
 * Identifies who may see the unsaved drafts. Drafts are kept in memory, so
 * they must not survive a change of account or instance.
 */
export function draftScopeKey(host: string, userId: string | null): string {
	return `${host}/${userId ?? 'signed-out'}`;
}

/**
 * The unsaved edits of the Emoji manager, keyed by the stable Emoji id.
 *
 * The store is outside the component so that switching tabs or navigating
 * away and back merges the drafts into the reloaded page instead of losing
 * them. It is deliberately scoped: a different account starts empty.
 */
export class EmojiDraftStore {
	private scope = '';

	readonly drafts = new Map<string, GridItem>();
	/**
	 * `updatedAt` of the server row each draft was first edited from. A draft
	 * whose base is older than the current row is stale and must not be
	 * submitted silently.
	 */
	readonly bases = new Map<string, string | null>();
	readonly stale = new Set<string>();

	/**
	 * Applies the scope of the current account. Returns true when a previous
	 * scope was discarded.
	 */
	enforce(host: string, userId: string | null): boolean {
		const next = draftScopeKey(host, userId);
		if (this.scope === '') {
			this.scope = next;
			return false;
		}
		if (this.scope === next) return false;
		this.clear();
		this.scope = next;
		return true;
	}

	clear(): void {
		this.drafts.clear();
		this.bases.clear();
		this.stale.clear();
	}

	get scopeKey(): string {
		return this.scope;
	}
}

export const emojiDraftStore = new EmojiDraftStore();
