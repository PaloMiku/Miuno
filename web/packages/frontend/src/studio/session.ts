/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { onActivated, onBeforeUnmount, onDeactivated, onMounted } from 'vue';
import { miLocalStorage } from '@/local-storage.js';
import { mainRouter } from '@/router.js';
import type { Router } from '@/router.js';

function ownsSession(owner: string) {
	try {
		const account: { id?: string } | null = JSON.parse(miLocalStorage.getItem('account') ?? 'null');
		return account?.id === owner;
	} catch {
		return false;
	}
}

export function useStudioSession(owner: string, key: string, unsettled: () => boolean, onLoss: () => void, onResume?: () => void, onPause?: () => void) {
	const storageKey = `studio:${owner}:${key}`;
	let controller = new AbortController();
	let routeActive = true;
	let frozen = false;
	let lost = false;

	function checkpoint<T>(recovery: T | null) {
		try {
			if (recovery && ownsSession(owner)) {
				sessionStorage.setItem(storageKey, JSON.stringify(recovery));
			} else {
				sessionStorage.removeItem(storageKey);
			}
		} catch {
			// The in-memory buffer and close protection still work if storage is full or disabled.
		}
	}

	function recovered<T>(): T | undefined {
		try {
			const data = ownsSession(owner) ? sessionStorage.getItem(storageKey) : null;
			return data ? JSON.parse(data) as T : undefined;
		} catch {
			return undefined;
		}
	}

	function stopOnAccountChange() {
		if (ownsSession(owner) || lost) return;
		lost = true;
		controller.abort();
		checkpoint(null);
		onLoss();
	}

	function beforeUnload(event: BeforeUnloadEvent) {
		stopOnAccountChange();
		if (!controller.signal.aborted && unsettled()) {
			event.preventDefault();
			event.returnValue = '';
		}
	}

	function storageChanged(event: StorageEvent) {
		if (event.key === 'account' || event.key == null) stopOnAccountChange();
	}

	function pause() {
		if (controller.signal.aborted) return;
		controller.abort();
		onPause?.();
	}

	function resume() {
		if (!routeActive || frozen || lost || !controller.signal.aborted) return;
		controller = new AbortController();
		stopOnAccountChange();
		if (!lost) onResume?.();
	}

	function freeze() {
		frozen = true;
		pause();
	}

	function thaw() {
		frozen = false;
		resume();
	}

	function pageHide(event: PageTransitionEvent) {
		if (event.persisted) freeze();
	}

	function pageShow(event: PageTransitionEvent) {
		if (event.persisted) thaw();
	}

	window.addEventListener('storage', storageChanged);
	window.addEventListener('beforeunload', beforeUnload);
	window.addEventListener('pagehide', pageHide);
	window.addEventListener('pageshow', pageShow);
	window.document.addEventListener('freeze', freeze);
	window.document.addEventListener('resume', thaw);
	onDeactivated(() => {
		routeActive = false;
		pause();
	});
	onActivated(() => {
		routeActive = true;
		resume();
	});
	onBeforeUnmount(() => {
		window.removeEventListener('storage', storageChanged);
		window.removeEventListener('beforeunload', beforeUnload);
		window.removeEventListener('pagehide', pageHide);
		window.removeEventListener('pageshow', pageShow);
		window.document.removeEventListener('freeze', freeze);
		window.document.removeEventListener('resume', thaw);
		controller.abort();
	});

	return {
		get signal() { return controller.signal; },
		checkpoint,
		recovered,
		isCurrent: () => {
			stopOnAccountChange();
			return !controller.signal.aborted;
		},
	};
}

// Nirax's push hook also hosts Deck navigation. Chain it for as long as this
// editor is active. Top-level history traversal is guarded when cancelable.
export function useStudioLeaveGuard(router: Router, unsettled: () => boolean, message: () => string) {
	let remove: (() => void) | undefined;
	const shouldStay = () => unsettled() && !window.confirm(message());

	function attach() {
		if (remove) return;
		const previous = router.navHook;
		const guard: NonNullable<Router['navHook']> = (path, flag) => shouldStay() || previous?.(path, flag) === true;
		router.navHook = guard;
		const historyNavigation = router === mainRouter ? window.navigation : undefined;
		const traverse = (event: NavigateEvent) => {
			if (event.navigationType === 'traverse' && event.destination.sameDocument && event.cancelable && shouldStay()) event.preventDefault();
		};
		historyNavigation?.addEventListener('navigate', traverse);
		remove = () => {
			if (router.navHook === guard) router.navHook = previous;
			historyNavigation?.removeEventListener('navigate', traverse);
			remove = undefined;
		};
	}

	onMounted(attach);
	onActivated(attach);
	onDeactivated(() => remove?.());
	onBeforeUnmount(() => remove?.());
}
