/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { miunoApi } from '@/utility/misskey-api.js';
import { miLocalStorage } from '@/local-storage.js';

export const NOVEL_PAGE_SIZE = 20;
export const NOVEL_NEIGHBOR_PAGE_LIMIT = 5;

export function fetchSeriesPage(authorId: string, series: string, untilId?: string, signal?: AbortSignal) {
	return miunoApi('miuno/novels/list', { untilId, authorId, series }, undefined, signal);
}

export type NovelSummary = Awaited<ReturnType<typeof fetchSeriesPage>>[number];

export function fetchNovelDetail(id: string, signal?: AbortSignal) {
	return miunoApi('miuno/novels/show', { id }, undefined, signal);
}

export type NovelDetail = Awaited<ReturnType<typeof fetchNovelDetail>>;

export type NovelBook = {
	key: string;
	authorId: string;
	username: string;
	series: string;
	chapters: NovelSummary[];
	latest: NovelSummary;
	hasDrafts: boolean;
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

export function novelBookPath(authorId: string, series: string): string {
	return `/novels/series/${encodeURIComponent(authorId)}#${encodeURIComponent(series.trim())}`;
}

export function addNovelChapterPath(series: string): string {
	return `/novels/new#${encodeURIComponent(series)}`;
}

export function groupNovelBooks(works: NovelSummary[]): NovelBook[] {
	const books = new Map<string, NovelBook>();
	const seen = new Set<string>();

	for (const work of works) {
		if (seen.has(work.id)) continue;
		seen.add(work.id);

		const series = work.series.trim();
		const key = novelBookKey(work.authorId, series, work.id);
		let book = books.get(key);
		if (book == null) {
			book = {
				key,
				authorId: work.authorId,
				username: work.username,
				series,
				chapters: [],
				latest: work,
				hasDrafts: false,
			};
			books.set(key, book);
		}
		book.chapters.push(work);
		if (work.draft) book.hasDrafts = true;
	}

	return [...books.values()];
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

export function workMatchesBook(work: Pick<NovelDetail, 'authorId' | 'series'>, authorId: string, series: string): boolean {
	return work.authorId === authorId && work.series.trim() === series.trim();
}
