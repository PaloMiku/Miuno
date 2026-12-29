/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { readAndCompressImage } from '@misskey-dev/browser-image-resizer';
import { get, getMany, set } from 'idb-keyval';
import { ebookExtensionOf, readBookInfo, stripExtension } from './localBooks.js';
import type { entities } from 'misskey-js';
import { misskeyApi } from '@/utility/misskey-api.js';

const scope = ['client', 'driveBooks'];

export type DriveBookEdits = {
	title?: string;
	author?: string;
	description?: string;
	// An absent ID uses the embedded cover. Null explicitly hides it.
	coverId?: string | null;
};

function parseEdits(value: unknown): DriveBookEdits {
	if (value == null || typeof value !== 'object') return {};
	const edits: DriveBookEdits = {};
	for (const key of ['title', 'author', 'description', 'coverId'] as const) {
		if (key in value) {
			const field = (value as Record<string, unknown>)[key];
			if (typeof field === 'string') edits[key] = field;
			else if (key === 'coverId' && field === null) edits.coverId = null;
		}
	}
	return edits;
}

export async function fetchDriveBookEdits(signal: AbortSignal) {
	const entries = await misskeyApi('i/registry/get-all', { scope }, undefined, signal);
	return Object.fromEntries(Object.entries(entries).map(([id, value]) => [id, parseEdits(value)]));
}

export async function fetchReaderEdits(key: string, signal: AbortSignal): Promise<DriveBookEdits> {
	try {
		return parseEdits(await misskeyApi('i/registry/get', { scope, key }, undefined, signal));
	} catch {
		// Optional account metadata must not block reading a file.
		return {};
	}
}

export async function saveDriveBookEdits(key: string, value: DriveBookEdits): Promise<void> {
	if (Object.keys(value).length) await misskeyApi('i/registry/set', { scope, key, value });
	else await misskeyApi('i/registry/remove', { scope, key });
}

export async function downloadDriveBook(file: entities.DriveFile, signal: AbortSignal): Promise<File> {
	if (!file.url) throw new Error('The file has no download URL.');
	const response = await window.fetch(file.url, { signal });
	if (!response.ok) throw new Error(`Failed to download file: ${response.status}`);
	const blob = await response.blob();
	return new File([blob], file.name, { type: file.type || blob.type || 'application/octet-stream' });
}

export function driveFileSize(bytes: number): string {
	if (bytes < 1024) return bytes + ' B';
	return bytes < 1024 * 1024 ? (bytes / 1024).toFixed(1) + ' KB' : (bytes / 1024 / 1024).toFixed(1) + ' MB';
}

export async function driveCoverUrl(fileId: string, signal: AbortSignal) {
	try {
		const file = await misskeyApi('drive/files/show', { fileId }, undefined, signal);
		if (!file.isSensitive && file.type.startsWith('image/')) return file.thumbnailUrl ?? file.url;
	} catch {
		// A removed cover leaves the title placeholder available.
	}
	return null;
}

function bookInfoKey(file: entities.DriveFile, accountId: string): string {
	return `miux:novels:info:${accountId}:${file.id}:${file.md5}:${file.name}`;
}

export function cachedDriveBooks(files: entities.DriveFile[], accountId: string) {
	return getMany<Awaited<ReturnType<typeof readBookInfo>>>(files.map(file => bookInfoKey(file, accountId))).catch(() => []);
}

export async function inspectDriveBook(file: entities.DriveFile, accountId: string, signal: AbortSignal, downloaded?: File) {
	if (ebookExtensionOf(file.name) === 'txt' || file.type === 'text/plain') {
		return { title: stripExtension(file.name), author: null, description: '', cover: null };
	}
	const key = bookInfoKey(file, accountId);
	const cached = await get<Awaited<ReturnType<typeof readBookInfo>>>(key).catch(() => undefined);
	if (cached) return cached;
	const info = await readBookInfo(downloaded ?? await downloadDriveBook(file, signal));
	signal.throwIfAborted();
	if (info.cover) {
		info.cover = await readAndCompressImage(info.cover, {
			mimeType: 'image/webp', maxWidth: 320, maxHeight: 480, quality: 0.85,
		}).catch(() => info.cover);
	}
	signal.throwIfAborted();
	await set(key, info).catch(() => undefined);
	return info;
}
