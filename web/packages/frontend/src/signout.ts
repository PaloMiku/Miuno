/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { cloudBackup } from '@/preferences/utility.js';
import { store } from '@/store.js';
import { waiting } from '@/os.js';
import { unisonReload } from '@/utility/unison-reload.js';
import { clear } from '@/utility/idb-proxy.js';
import { $i } from '@/i.js';
import { encodePushSubscriptionKey } from '@/utility/encode-push-subscription-key.js';
import { misskeyApi } from '@/utility/misskey-api.js';
import { AI_CHAT_STORAGE_PREFIX } from '@/ai-chat/services/storage.js';

export async function signout() {
	if (!$i) return;

	waiting();

	if (store.s.enablePreferencesAutoCloudBackup) {
		try {
			await cloudBackup();
		} catch (error) {
			console.error('Failed to back up preferences before signout', error);
		}
	}

	try {
		localStorage.clear();
	} catch (error) {
		console.error('[storage] failed to clear localStorage', error);
	}

	const chatDatabaseNames = new Set<string>([`${AI_CHAT_STORAGE_PREFIX}${$i.id}`]);
	const indexedDBWithDatabases = indexedDB as IDBFactory & { databases?: () => Promise<{ name?: string }[]> };
	if (typeof indexedDBWithDatabases.databases === 'function') {
		try {
			for (const database of await indexedDBWithDatabases.databases()) {
				if (database.name?.startsWith(AI_CHAT_STORAGE_PREFIX)) chatDatabaseNames.add(database.name);
			}
		} catch (error) {
			console.error('Failed to list IndexedDB databases before signout', error);
		}
	}

	const idbAbortController = new AbortController();
	const timeout = window.setTimeout(() => idbAbortController.abort(), 5000);

	const idbPromises = ['MisskeyClient', ...chatDatabaseNames].map((name) => new Promise<void>((res, rej) => {
		const delidb = indexedDB.deleteDatabase(name);
		delidb.onsuccess = () => res();
		delidb.onerror = e => rej(e);
		delidb.onblocked = () => idbAbortController.signal.aborted && rej(new Error('Operation aborted'));
	}));

	try {
		await Promise.race([
			Promise.all([
				...idbPromises,
				// idb keyval-storeはidb-keyvalライブラリによる別管理
				clear(),
			]),
			new Promise((_, rej) => idbAbortController.signal.addEventListener('abort', () => rej(new Error('Operation timed out')))),
		]);
	} catch {
		// nothing
	} finally {
		window.clearTimeout(timeout);
	}

	//#region Remove service worker registration
	try {
		if (navigator.serviceWorker.controller) {
			const registration = await navigator.serviceWorker.ready;
			const push = await registration.pushManager.getSubscription();
			if (push) {
				// Service Workerごと登録解除するので、この購読に紐づく全アカウントの登録を解除する
				await misskeyApi('sw/unregister', {
					endpoint: push.endpoint,
					auth: encodePushSubscriptionKey(push.getKey('auth')),
					publickey: encodePushSubscriptionKey(push.getKey('p256dh')),
				}, null);
			}
		}

		await navigator.serviceWorker.getRegistrations()
			.then(registrations => {
				return Promise.all(registrations.map(registration => registration.unregister()));
			});
	} catch {
		// nothing
	}
	//#endregion

	unisonReload('/');
}
