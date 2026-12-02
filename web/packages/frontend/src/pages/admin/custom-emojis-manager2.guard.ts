/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { onBeforeUnmount, onMounted } from 'vue';

const guards = new Set<() => boolean>();

/**
 * Registers a draft predicate while the calling view is mounted. The manager
 * page consults every registered guard before it changes the active tab or
 * leaves the route, so a view that holds unsaved edits can ask first.
 */
export function useUnsavedDraftGuard(isDirty: () => boolean): void {
	const guard = () => isDirty();
	onMounted(() => {
		guards.add(guard);
	});
	onBeforeUnmount(() => {
		guards.delete(guard);
	});
}

export function hasUnsavedDrafts(): boolean {
	for (const guard of guards) {
		try {
			if (guard()) return true;
		} catch {
			// A broken guard must not block navigation.
		}
	}
	return false;
}
