/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { lang } from '@@/js/config.js';

export async function initializeSw() {
	if (!('serviceWorker' in navigator)) return;

	navigator.serviceWorker.register('/sw.js', { scope: '/', type: 'classic' }).catch(() => {
		// The service worker may be unavailable in private windows or restricted contexts.
	});
	navigator.serviceWorker.ready.then(registration => {
		registration.active?.postMessage({
			msg: 'initialize',
			lang,
		});
	}).catch(() => {
		// The service worker may be unavailable in private windows or restricted contexts.
	});
}

export function syncSwTheme(theme: Record<string, string> | null) {
	if (!('serviceWorker' in navigator)) return;

	navigator.serviceWorker.ready.then(registration => {
		registration.active?.postMessage({
			msg: 'theme',
			theme,
		});
	}).catch(() => {
		// The service worker may be unavailable in private windows or restricted contexts.
	});
}
