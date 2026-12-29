/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { downloadDriveBook, fetchReaderEdits } from './driveBookInfo.js';
import { parseLocalBook } from './localBooks.js';
import { readLocalDriveProgress, saveDriveProgress, syncDriveProgress } from './driveSync.js';
import type { ReaderAnchor } from './reader.js';
import type { LocalBook, LocalBookChapter } from './localBooks.js';
import { i18n } from '@/i18n.js';
import { misskeyApi } from '@/utility/misskey-api.js';

export type DriveChapter = {
	book: null;
	chapter: LocalBookChapter;
	previous?: LocalBookChapter;
	next?: LocalBookChapter;
};

export function driveDetailPath(fileId: string): string {
	return `/novels/drive/${fileId}/details`;
}

export function driveReadPath(fileId: string, chapterId?: string): string {
	return `/novels/drive/${fileId}` + (chapterId == null ? '' : '?chapter=' + encodeURIComponent(chapterId));
}

export function readDriveProgress(fileId: string, accountId: string | null) {
	const saved = readLocalDriveProgress(fileId, accountId);
	if (!saved) return null;
	return {
		chapterId: saved.chapterId,
		chapterTitle: saved.chapterTitle,
		index: saved.index,
		position: saved.position,
		anchor: saved.anchor,
	};
}

// Reuse the last parsed file while its details or reader are still mounted.
let recent: { key: string; data: WeakRef<{ book: LocalBook; downloaded: File }> } | undefined;

export async function loadDriveReader(fileId: string, accountId: string | null, signal: AbortSignal) {
	const [file, edits, syncedProgress] = await Promise.all([
		misskeyApi('drive/files/show', { fileId }, undefined, signal),
		fetchReaderEdits(fileId, signal),
		accountId == null ? Promise.resolve(readLocalDriveProgress(fileId, accountId)) : syncDriveProgress(fileId, accountId, signal),
	]);
	const key = JSON.stringify([accountId, fileId, file.md5, file.name, file.type]);
	let data = recent?.key === key ? recent.data.deref() : undefined;
	if (!data) {
		const downloaded = await downloadDriveBook(file, signal);
		data = { downloaded, book: await parseLocalBook(downloaded) };
		signal.throwIfAborted();
		recent = { key, data: new WeakRef(data) };
	}
	const book = { ...data.book };
	book.title = edits.title || book.title;
	book.author = edits.author ?? book.author;
	signal.throwIfAborted();
	const { chapters } = book;
	const indices = new Map<string, number>();
	for (const [index, chapter] of chapters.entries()) {
		indices.set(chapter.id, index);
		if (!chapter.title) chapter.title = `${i18n.ts._novels.chapterTitle} ${index + 1}`;
	}

	function restore() {
		const saved = syncedProgress ?? readLocalDriveProgress(fileId, accountId);
		if (!saved) return null;
		const index = indices.get(saved.chapterId);
		if (index != null) return { index, position: saved.position, anchor: saved.anchor };
		return chapters[saved.index] ? { index: saved.index, position: 0, anchor: null } : null;
	}

	function chapterAt(index: number): DriveChapter {
		const chapter = chapters[index];
		if (!chapter) throw new Error('Chapter not found.');
		return { book: null, chapter, previous: chapters[index - 1], next: chapters[index + 1] };
	}

	function chapterById(id: string): DriveChapter {
		return chapterAt(indices.get(id) ?? -1);
	}

	function save(chapterId: string, position: number, anchor: ReaderAnchor | null, force = false): void {
		const index = indices.get(chapterId);
		if (index == null) return;
		saveDriveProgress(fileId, accountId, {
			chapterId,
			chapterTitle: chapters[index].title,
			index,
			position,
			anchor,
		}, force);
	}

	const progress = restore() ?? { index: 0, position: 0, anchor: null };
	return { book, file, edits, data, restore, initial: chapterAt(progress.index), progress, chapterById, save };
}
