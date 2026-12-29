/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { miLocalStorage } from '@/local-storage.js';

export const NOVEL_PAGE_SIZE = 20;

export type NovelSummary = {
	id: string;
	title: string;
	series: string;
	authorId: string;
	username: string;
	draft: boolean;
	excerpt: string;
	length: number;
};

export type NovelReadProgress = {
	novelId: string;
	title: string;
	updatedAt: number;
};

const NOVEL_PROGRESS_VERSION = 1;

type NovelProgressStorageKey = `miux:novels:reading:v${typeof NOVEL_PROGRESS_VERSION}:${string}:${string}`;

type StoredNovelReadProgress = NovelReadProgress & {
	version: typeof NOVEL_PROGRESS_VERSION;
	accountId: string;
	bookKey: string;
};

export function novelBookKey(authorId: string, series: string, standaloneId?: string): string {
	const normalizedSeries = series.trim();
	if (normalizedSeries !== '') {
		return `series:${encodeURIComponent(authorId)}:${encodeURIComponent(normalizedSeries)}`;
	}
	return `work:${encodeURIComponent(authorId)}:${encodeURIComponent(standaloneId ?? '')}`;
}

export function addNovelChapterPath(series: string): string {
	return `/novels/new#${encodeURIComponent(series)}`;
}

function getNovelProgressKey(accountId: string, bookKey: string): NovelProgressStorageKey {
	return `miux:novels:reading:v${NOVEL_PROGRESS_VERSION}:${encodeURIComponent(accountId)}:${encodeURIComponent(bookKey)}` as NovelProgressStorageKey;
}

function isStoredNovelReadProgress(value: unknown): value is StoredNovelReadProgress {
	if (typeof value !== 'object' || value == null || Array.isArray(value)) return false;
	const progress = value as Record<string, unknown>;
	return progress.version === NOVEL_PROGRESS_VERSION
		&& typeof progress.accountId === 'string'
		&& typeof progress.bookKey === 'string'
		&& typeof progress.novelId === 'string'
		&& typeof progress.title === 'string'
		&& typeof progress.updatedAt === 'number';
}

export function readNovelReadProgress(accountId: string, bookKey: string): NovelReadProgress | null {
	const raw = miLocalStorage.getItem(getNovelProgressKey(accountId, bookKey));
	if (raw == null) return null;

	try {
		const parsed: unknown = JSON.parse(raw);
		if (isStoredNovelReadProgress(parsed) && parsed.accountId === accountId && parsed.bookKey === bookKey) {
			return {
				novelId: parsed.novelId,
				title: parsed.title,
				updatedAt: parsed.updatedAt,
			};
		}
	} catch (error) {
		console.error('[novels] failed to parse reading progress', error);
	}

	return null;
}

export function writeNovelReadProgress(accountId: string, bookKey: string, novelId: string, title: string): boolean {
	const value: StoredNovelReadProgress = {
		version: NOVEL_PROGRESS_VERSION,
		accountId,
		bookKey,
		novelId,
		title,
		updatedAt: Date.now(),
	};
	return miLocalStorage.setItem(getNovelProgressKey(accountId, bookKey), JSON.stringify(value));
}

export function removeNovelReadProgress(accountId: string, bookKey: string): void {
	miLocalStorage.removeItem(getNovelProgressKey(accountId, bookKey));
}

export function workMatchesBook(work: Pick<NovelSummary, 'authorId' | 'series'>, authorId: string, series: string): boolean {
	return work.authorId === authorId && work.series.trim() === series.trim();
}
