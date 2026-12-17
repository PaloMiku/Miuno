/*
 * SPDX-FileCopyrightText: syuilo and misskey-project
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// FirefoxのプライベートモードなどではindexedDBが使用不可能なので、
// indexedDBが使えない環境ではlocalStorageを使う
import {
	get as iget,
	set as iset,
	del as idel,
	clear as iclear,
} from 'idb-keyval';
import { miLocalStorage } from '@/local-storage.js';

const PREFIX = 'idbfallback::';
const PROBE_TIMEOUT_MS = 3000;

let idbAvailable = typeof window !== 'undefined' ? !!(window.indexedDB && typeof window.indexedDB.open === 'function') : true;

if (idbAvailable) {
	let probeTimer: number | undefined;
	try {
		await Promise.race([
			iset('idb-test', 'test'),
			new Promise<never>((_, reject) => {
				probeTimer = window.setTimeout(() => reject(new Error('IndexedDB probe timed out')), PROBE_TIMEOUT_MS);
			}),
		]);
	} catch (err) {
		console.error('idb error', err);
		console.error('indexedDB is unavailable. It will use localStorage.');
		idbAvailable = false;
	} finally {
		if (probeTimer !== undefined) window.clearTimeout(probeTimer);
	}
} else {
	console.error('indexedDB is unavailable. It will use localStorage.');
}

export async function get(key: string) {
	if (idbAvailable) return iget(key);
	return miLocalStorage.getItemAsJson(`${PREFIX}${key}`);
}

export async function set(key: string, val: any) {
	if (idbAvailable) return iset(key, val);
	if (!miLocalStorage.setItemAsJson(`${PREFIX}${key}`, val)) {
		throw new Error(`Failed to persist ${key} to localStorage`);
	}
}

export async function del(key: string) {
	if (idbAvailable) return idel(key);
	return miLocalStorage.removeItem(`${PREFIX}${key}`);
}

export async function clear() {
	if (idbAvailable) return iclear();
	try {
		const keys: string[] = [];
		for (let i = 0; i < window.localStorage.length; i++) {
			const key = window.localStorage.key(i);
			if (key?.startsWith(PREFIX)) keys.push(key);
		}
		for (const key of keys) {
			window.localStorage.removeItem(key);
		}
	} catch (error) {
		console.error('[storage] failed to clear fallback storage', error);
	}
}
