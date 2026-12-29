/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { onActivated, onDeactivated, ref, watch } from 'vue';

export function matchesShelf(query: string, ...fields: (string | null | undefined)[]): boolean {
	return fields.some(field => field?.toLowerCase().includes(query));
}

// Shelf APIs are paginated without a search parameter. Only scan further while searching.
export function useShelfSearchPages(canLoad: () => boolean, loadMore: () => void): void {
	const active = ref(true);
	onActivated(() => active.value = true);
	onDeactivated(() => active.value = false);
	watch(() => active.value && canLoad(), (ready, _, onCleanup) => {
		if (!ready) return;
		const timer = window.setTimeout(loadMore, 150);
		onCleanup(() => window.clearTimeout(timer));
	}, { immediate: true });
}
