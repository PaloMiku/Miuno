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

export function deleteBook(bookId: string) {
	return miunoApi('miuno/books/delete', { bookId });
}

export function fetchBookChapters(bookId: string, untilId?: string, signal?: AbortSignal) {
	return miunoApi('miuno/books/chapters', { bookId, untilId }, undefined, signal);
}

export type BookChapter = Awaited<ReturnType<typeof fetchBookChapters>>[number];

export function fetchBookVolumes(bookId: string, signal?: AbortSignal) {
	return miunoApi('miuno/books/volumes', { bookId }, undefined, signal);
}

export type BookVolume = Awaited<ReturnType<typeof fetchBookVolumes>>[number];

export function createBookVolume(bookId: string, title: string) {
	return miunoApi('miuno/books/volumes/create', { bookId, title });
}

export function updateBookVolume(volumeId: string, title: string) {
	return miunoApi('miuno/books/volumes/update', { volumeId, title });
}

export function deleteBookVolume(volumeId: string) {
	return miunoApi('miuno/books/volumes/delete', { volumeId });
}

export function reorderBookVolumes(bookId: string, items: { id: string; position: number }[]) {
	return miunoApi('miuno/books/volumes/order', { bookId, items });
}

export type BookChapterBatchInput = {
	operation: 'move' | 'publish' | 'draft' | 'delete' | 'rename';
	chapterIds: string[];
	volumeId?: string | null;
	find?: string;
	replace?: string;
};

export function batchBookChapters(bookId: string, input: BookChapterBatchInput) {
	return miunoApi('miuno/books/chapters/batch', { bookId, ...input });
}

export function reorderBookChapters(bookId: string, items: { id: string; position: number }[]) {
	return miunoApi('miuno/books/chapters/order', { bookId, items });
}

export function fetchChapter(chapterId: string, signal?: AbortSignal) {
	return miunoApi('miuno/books/chapter', { chapterId }, undefined, signal);
}

export type ChapterContext = Awaited<ReturnType<typeof fetchChapter>>;

export function bookPath(bookId: string): string {
	return `/novels/books/${encodeURIComponent(bookId)}`;
}

export function fetchBookComments(bookId: string, untilId?: string, signal?: AbortSignal, commentId?: string) {
	return miunoApi('miuno/books/comments', { bookId, untilId, commentId }, undefined, signal);
}

export type NovelComment = Awaited<ReturnType<typeof fetchBookComments>>[number];

export function createBookComment(bookId: string, body: string) {
	return miunoApi('miuno/books/comments/create', { bookId, body });
}

export function deleteNovelComment(commentId: string) {
	return miunoApi('miuno/books/comments/delete', { commentId });
}

export function fetchParagraphCommentCounts(chapterId: string, signal?: AbortSignal) {
	return miunoApi('miuno/books/paragraphs', { chapterId }, undefined, signal);
}

export function fetchParagraphComments(chapterId: string, paragraphIndex: number, untilId?: string, signal?: AbortSignal, commentId?: string) {
	return miunoApi('miuno/books/paragraphs/comments', { chapterId, paragraphIndex, untilId, commentId }, undefined, signal);
}

export function createParagraphComment(chapterId: string, paragraphIndex: number, body: string) {
	return miunoApi('miuno/books/paragraphs/comments/create', { chapterId, paragraphIndex, body });
}

export function fetchChapterComments(chapterId: string, untilId?: string, signal?: AbortSignal, commentId?: string) {
	return miunoApi('miuno/books/chapters/comments', { chapterId, untilId, commentId }, undefined, signal);
}

export function createChapterComment(chapterId: string, body: string) {
	return miunoApi('miuno/books/chapters/comments/create', { chapterId, body });
}

export function replyToComment(commentId: string, body: string) {
	return miunoApi('miuno/books/comments/reply', { commentId, body });
}

export function setCommentLike(commentId: string, liked: boolean) {
	return miunoApi('miuno/books/comments/like', { commentId, liked });
}

export function setAfterwordReaction(chapterId: string, reaction: string) {
	return miunoApi('miuno/books/afterword/reactions', { chapterId, reaction });
}
