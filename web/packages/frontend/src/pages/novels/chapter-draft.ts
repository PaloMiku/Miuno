/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { miLocalStorage } from '@/local-storage.js';

export const NEW_CHAPTER_DRAFT_VERSION = 1;

export type NewChapterLocalDraft = {
	version: typeof NEW_CHAPTER_DRAFT_VERSION;
	accountId: string;
	bookId: string;
	title: string;
	body: string;
	afterword?: string;
	volumeId: string | null;
	updatedAt: number;
};

type NewChapterDraftKey = `miux:novels:chapter-draft:v${typeof NEW_CHAPTER_DRAFT_VERSION}:${string}:${string}`;

function draftKey(accountId: string, bookId: string): NewChapterDraftKey {
	return `miux:novels:chapter-draft:v${NEW_CHAPTER_DRAFT_VERSION}:${encodeURIComponent(accountId)}:${encodeURIComponent(bookId)}` as NewChapterDraftKey;
}

function isNewChapterLocalDraft(value: unknown): value is NewChapterLocalDraft {
	if (typeof value !== 'object' || value == null || Array.isArray(value)) return false;
	const draft = value as Record<string, unknown>;
	return draft.version === NEW_CHAPTER_DRAFT_VERSION
		&& typeof draft.accountId === 'string'
		&& typeof draft.bookId === 'string'
		&& typeof draft.title === 'string'
		&& typeof draft.body === 'string'
		&& (draft.afterword === undefined || typeof draft.afterword === 'string')
		&& (draft.volumeId === null || draft.volumeId === undefined || typeof draft.volumeId === 'string')
		&& typeof draft.updatedAt === 'number';
}

export function readNewChapterLocalDraft(accountId: string, bookId: string): NewChapterLocalDraft | null {
	const raw = miLocalStorage.getItem(draftKey(accountId, bookId));
	if (raw == null) return null;

	try {
		const parsed: unknown = JSON.parse(raw);
		if (isNewChapterLocalDraft(parsed) && parsed.accountId === accountId && parsed.bookId === bookId) {
			return { ...parsed, afterword: typeof parsed.afterword === 'string' ? parsed.afterword : '', volumeId: typeof parsed.volumeId === 'string' ? parsed.volumeId : null };
		}
	} catch (error) {
		console.error('[novels] failed to parse new chapter draft', error);
	}

	return null;
}

export function writeNewChapterLocalDraft(accountId: string, bookId: string, title: string, body: string, afterword: string = '', volumeId: string | null = null): boolean {
	const value: NewChapterLocalDraft = {
		version: NEW_CHAPTER_DRAFT_VERSION,
		accountId,
		bookId,
		title,
		body,
		afterword,
		volumeId,
		updatedAt: Date.now(),
	};
	return miLocalStorage.setItem(draftKey(accountId, bookId), JSON.stringify(value));
}

export function removeNewChapterLocalDraft(accountId: string, bookId: string): void {
	miLocalStorage.removeItem(draftKey(accountId, bookId));
}
