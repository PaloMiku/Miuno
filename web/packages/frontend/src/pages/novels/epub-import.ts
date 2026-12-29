/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { unzipSync } from 'fflate';
import { z } from 'zod/v4';
import { createBookVolume } from './books.js';
import { miunoApi } from '@/utility/misskey-api.js';

const sourceDir = 'META-INF/miuno/';
const decoder = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });

function validText(value: string, max: number): boolean {
	return value.length <= max * 2 && value.isWellFormed() && !value.includes('\0') && Array.from(value).length <= max;
}

const titleSchema = z.string().refine(value => !!value.trim() && validText(value, 150));
const indexSchema = z.object({
	title: titleSchema,
	description: z.string().refine(value => validText(value, 2000)),
	chapters: z.array(z.object({
		title: titleSchema,
		volume: titleSchema.nullable(),
		volumeId: z.string().min(1).nullable().optional(),
		draft: z.boolean(),
		source: z.string().regex(/^chapter\d+\.mfm$/),
		afterword: z.string().regex(/^chapter\d+-afterword\.mfm$/).nullable(),
	})).min(1).max(20000),
});

export class EpubTooLarge extends Error {}

export async function readMfmEpub(file: File) {
	if (file.size > 256 * 1024 * 1024) throw new EpubTooLarge();
	const seen = new Set<string>();
	let size = 0;
	const files = unzipSync(new Uint8Array(await file.arrayBuffer()), {
		filter(entry) {
			const name = entry.name;
			if (name !== 'mimetype' && name !== sourceDir + 'book.json' && !/^META-INF\/miuno\/chapter\d+(-afterword)?\.mfm$/.test(name)) return false;
			if (seen.has(name)) throw new Error('Duplicate source file');
			seen.add(name);
			size += Math.max(entry.size, entry.originalSize);
			if (size > 64 * 1024 * 1024 || seen.size > 40002) throw new EpubTooLarge();
			return true;
		},
	});

	function read(path: string): string {
		if (!seen.delete(path)) throw new Error('Missing or reused source file');
		return decoder.decode(files[path]);
	}

	if (read('mimetype') !== 'application/epub+zip') throw new Error('Invalid EPUB');
	const index = indexSchema.parse(JSON.parse(read(sourceDir + 'book.json')));
	const chapters = index.chapters.map(entry => {
		const body = read(sourceDir + entry.source);
		const afterword = entry.afterword ? read(sourceDir + entry.afterword) : '';
		if (!validText(body, 50000) || (!entry.draft && !body.trim()) || !validText(afterword, 5000)) {
			throw new Error('Invalid manuscript');
		}
		return { ...entry, body, afterword };
	});
	return { title: index.title, description: index.description, chapters };
}

type Manuscript = Awaited<ReturnType<typeof readMfmEpub>>;

export async function importChapters(bookId: string, chapters: Manuscript['chapters'], signal: AbortSignal, progress: (count: number, waiting: boolean) => void): Promise<void> {
	let count = 0;

	async function write(action: () => Promise<{ id: string }>): Promise<string> {
		signal.throwIfAborted();
		try {
			return (await action()).id;
		} catch (error) {
			// Only a rejected request is safe to retry. A network failure may follow a committed write.
			if (!(error && typeof error === 'object' && 'code' in error && error.code === 'RATE_LIMIT_EXCEEDED')) throw error;
			progress(count, true);
			await new Promise(resolve => window.setTimeout(resolve, 61000));
			signal.throwIfAborted();
			progress(count, false);
			return (await action()).id;
		}
	}

	let volumeId: string | null = null;
	for (const chapter of chapters) {
		const previous = count > 0 ? chapters[count - 1] : null;
		const volume = chapter.volume;
		if (volume === null) {
			volumeId = null;
		} else if (volume !== previous?.volume || chapter.volumeId !== previous.volumeId) {
			volumeId = await write(() => createBookVolume(bookId, volume));
		}
		const { title, body, afterword, draft } = chapter;
		await write(() => miunoApi('miuno/books/chapters/create', { bookId, volumeId, title, body, afterword, draft }));
		progress(++count, false);
	}
}
