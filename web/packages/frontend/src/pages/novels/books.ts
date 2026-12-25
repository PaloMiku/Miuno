/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { miunoApi } from '@/utility/misskey-api.js';

export const BOOK_PAGE_SIZE = 20;

export function fetchBookList(authorId?: string, untilId?: string, signal?: AbortSignal) {
	return miunoApi('miuno/books/list', { authorId, untilId }, undefined, signal);
}

export type BookSummary = Awaited<ReturnType<typeof fetchBookList>>[number];

export function fetchMyBooks(untilId?: string, signal?: AbortSignal) {
	return miunoApi('miuno/books/mine', { untilId }, undefined, signal);
}

export function fetchBookshelf(untilId?: string, signal?: AbortSignal) {
	return miunoApi('miuno/books/shelf', { untilId }, undefined, signal);
}

export type BookshelfItem = Awaited<ReturnType<typeof fetchBookshelf>>[number];

export function fetchBook(bookId: string, signal?: AbortSignal) {
	return miunoApi('miuno/books/show', { bookId }, undefined, signal);
}

export type BookDetail = Awaited<ReturnType<typeof fetchBook>>;

export function fetchBookChapters(bookId: string, untilId?: string, signal?: AbortSignal) {
	return miunoApi('miuno/books/chapters', { bookId, untilId }, undefined, signal);
}

export type BookChapter = Awaited<ReturnType<typeof fetchBookChapters>>[number];

export function fetchChapter(chapterId: string, signal?: AbortSignal) {
	return miunoApi('miuno/books/chapter', { chapterId }, undefined, signal);
}

export type ChapterContext = Awaited<ReturnType<typeof fetchChapter>>;

export function bookPath(bookId: string): string {
	return `/novels/books/${encodeURIComponent(bookId)}`;
}
