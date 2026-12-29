/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { miLocalStorage } from '@/local-storage.js';

export const NOVEL_DRAFT_VERSION = 1;

export type NovelDraftBase = {
	title: string;
	series: string;
	body: string;
	afterword?: string;
	published: boolean;
	volumeId?: string | null;
};

export type NovelLocalDraft = {
	version: typeof NOVEL_DRAFT_VERSION;
	accountId: string;
	novelId: string | null;
	title: string;
	series: string;
	body: string;
	afterword?: string;
	base: NovelDraftBase | null;
	volumeId?: string | null;
	updatedAt: number;
};

type NovelDraftStorageKey = `miux:novels:draft:v${typeof NOVEL_DRAFT_VERSION}:${string}:${string}`;

function getStorageKey(accountId: string, novelId: string | null, newDraftScope: string | null = null): NovelDraftStorageKey {
	const target = novelId ?? (newDraftScope != null ? `new:${newDraftScope}` : 'new');
	return `miux:novels:draft:v${NOVEL_DRAFT_VERSION}:${encodeURIComponent(accountId)}:${encodeURIComponent(target)}` as NovelDraftStorageKey;
}

function isRecord(value: unknown): value is Record<string, unknown> {
	return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function isNovelDraftBase(value: unknown): value is NovelDraftBase {
	return isRecord(value)
		&& typeof value.title === 'string'
		&& typeof value.series === 'string'
		&& typeof value.body === 'string'
		&& (value.afterword === undefined || typeof value.afterword === 'string')
		&& typeof value.published === 'boolean'
		&& (value.volumeId === undefined || value.volumeId === null || typeof value.volumeId === 'string');
}

function isNovelLocalDraft(value: unknown): value is NovelLocalDraft {
	return isRecord(value)
		&& value.version === NOVEL_DRAFT_VERSION
		&& typeof value.accountId === 'string'
		&& (value.novelId === null || typeof value.novelId === 'string')
		&& typeof value.title === 'string'
		&& typeof value.series === 'string'
		&& typeof value.body === 'string'
		&& (value.afterword === undefined || typeof value.afterword === 'string')
		&& (value.base === null || isNovelDraftBase(value.base))
		&& (value.volumeId === undefined || value.volumeId === null || typeof value.volumeId === 'string')
		&& typeof value.updatedAt === 'number';
}

export function readNovelLocalDraft(accountId: string, novelId: string | null, newDraftScope: string | null = null): NovelLocalDraft | null {
	const raw = miLocalStorage.getItem(getStorageKey(accountId, novelId, newDraftScope));
	if (raw == null) return null;

	try {
		const parsed: unknown = JSON.parse(raw);
		if (
			isNovelLocalDraft(parsed)
			&& parsed.accountId === accountId
			&& parsed.novelId === novelId
		) {
			return { ...parsed, afterword: typeof parsed.afterword === 'string' ? parsed.afterword : '' };
		}
	} catch (error) {
		console.error('[novels] failed to parse local draft', error);
	}

	return null;
}

export function writeNovelLocalDraft(
	accountId: string,
	novelId: string | null,
	draft: Pick<NovelLocalDraft, 'title' | 'series' | 'body' | 'afterword' | 'base'> & { volumeId?: string | null },
	newDraftScope: string | null = null,
): boolean {
	const value: NovelLocalDraft = {
		version: NOVEL_DRAFT_VERSION,
		accountId,
		novelId,
		title: draft.title,
		series: draft.series,
		body: draft.body,
		afterword: draft.afterword ?? '',
		base: draft.base,
		volumeId: draft.volumeId ?? null,
		updatedAt: Date.now(),
	};
	return miLocalStorage.setItem(getStorageKey(accountId, novelId, newDraftScope), JSON.stringify(value));
}

export function removeNovelLocalDraft(accountId: string, novelId: string | null, newDraftScope: string | null = null): void {
	miLocalStorage.removeItem(getStorageKey(accountId, novelId, newDraftScope));
}
