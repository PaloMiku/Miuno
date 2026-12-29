/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

export const SUPPORTED_EBOOK_EXTENSIONS = ['txt', 'epub', 'mobi', 'azw3', 'azw', 'fb2', 'cbz'] as const;

const SUPPORTED_EBOOK_TYPES = new Set([
	'text/plain',
	'application/epub+zip',
	'application/x-mobipocket-ebook',
	'application/vnd.amazon.mobi8-ebook',
	'application/x-fictionbook+xml',
	'application/vnd.comicbook+zip',
]);

export type LocalBookChapter = {
	id: string;
	title: string;
	volume: string | null;
	paragraphs: string[];
};

export type LocalBook = {
	title: string;
	author: string | null;
	chapters: LocalBookChapter[];
};

export function ebookExtensionOf(name: string): string {
	const dot = name.lastIndexOf('.');
	return dot < 0 ? '' : name.slice(dot + 1).toLowerCase();
}

export function isSupportedEbookFile(file: { name: string; type?: string }): boolean {
	const extension = ebookExtensionOf(file.name);
	if ((SUPPORTED_EBOOK_EXTENSIONS as readonly string[]).includes(extension)) return true;
	return file.type != null && SUPPORTED_EBOOK_TYPES.has(file.type);
}

export function stripExtension(name: string): string {
	const dot = name.lastIndexOf('.');
	return (dot > 0 ? name.slice(0, dot) : name).trim() || name.trim();
}

function textScore(text: string): number {
	const sample = text.slice(0, 6000);
	let score = 0;
	for (const char of sample) {
		const code = char.codePointAt(0) ?? 0;
		if (char === '\uFFFD') score -= 10;
		else if (code < 0x20 && char !== '\n' && char !== '\r' && char !== '\t') score -= 3;
		else if (code >= 0x4e00 && code <= 0x9fff) score += 1;
	}
	for (const char of '的一是不了人我在有他这為之大来來以个個中上们們章节章節') {
		if (sample.includes(char)) score += 2;
	}
	return score;
}

function decodeTxt(bytes: Uint8Array): string {
	try {
		return new TextDecoder('utf-8', { fatal: true }).decode(bytes).replace(/^\uFEFF/, '');
	} catch {
		// Fall through to legacy Chinese encodings.
	}
	let best = '';
	let bestScore = Number.NEGATIVE_INFINITY;
	for (const encoding of ['gb18030', 'big5']) {
		try {
			const decoded = new TextDecoder(encoding).decode(bytes).replace(/^\uFEFF/, '');
			const score = textScore(decoded);
			if (score > bestScore) {
				best = decoded;
				bestScore = score;
			}
		} catch {
			// The encoding is not supported by this browser.
		}
	}
	return best !== '' ? best : new TextDecoder('utf-8').decode(bytes).replace(/^\uFEFF/, '');
}

const TXT_CHAPTER_HEADING = /^\s*(?:第[零一二三四五六七八九十百千万两0-9]+[章节節回卷部篇集话話]|序章|楔子|引子|前言|尾声|尾聲|后记|後記|番外(?:篇)?(?:\s|$)|外传|外傳|终章|終章|chapter\s+[0-9ivxlcdm]+)/i;

function txtParagraphs(lines: string[]): string[] {
	const text = lines.join('\n').trim();
	if (text === '') return [];
	const blocks = text.split(/\n\s*\n+/).map(block => block.split('\n').map(line => line.trim()).filter(Boolean).join('')).filter(Boolean);
	if (blocks.length === 1) {
		const singleLines = lines.map(line => line.trim()).filter(Boolean);
		if (singleLines.length > 1) return singleLines;
	}
	return blocks;
}

function parseTxt(bytes: Uint8Array, fallbackTitle: string): LocalBook {
	const text = decodeTxt(bytes).replace(/\r\n?/g, '\n');
	const lines = text.split('\n');
	const chapters: LocalBookChapter[] = [];
	let currentTitle: string | null = null;
	let currentLines: string[] = [];

	const pushChapter = (): void => {
		const paragraphs = txtParagraphs(currentLines);
		if (paragraphs.length > 0) {
			chapters.push({
				id: 'txt-' + chapters.length,
				title: currentTitle ?? '',
				volume: null,
				paragraphs,
			});
		}
		currentLines = [];
	};

	for (const line of lines) {
		const trimmed = line.trim();
		const isHeading = trimmed !== '' && trimmed.length <= 80 && TXT_CHAPTER_HEADING.test(trimmed);
		if (isHeading) {
			pushChapter();
			currentTitle = trimmed;
		} else {
			currentLines.push(line);
		}
	}
	pushChapter();

	if (chapters.length === 0) {
		chapters.push({ id: 'txt-0', title: fallbackTitle, volume: null, paragraphs: [] });
	}
	if (chapters.length === 1 && chapters[0].title === '') {
		chapters[0].title = fallbackTitle;
	}
	return { title: fallbackTitle, author: null, chapters };
}

function metadataText(value: unknown): string | null {
	if (typeof value === 'string') {
		const trimmed = value.trim();
		return trimmed === '' ? null : trimmed;
	}
	if (Array.isArray(value)) return value.map(metadataText).filter(Boolean).join(', ') || null;
	if (value != null && typeof value === 'object') {
		if ('name' in value) return metadataText(value.name);
		// EPUB can supply a language map in place of a single title or name.
		return metadataText(Object.values(value).find(item => typeof item === 'string' && item.trim()));
	}
	return null;
}

const BLOCK_SELECTOR = 'p, h1, h2, h3, h4, h5, h6, li, blockquote, pre, figcaption, dt, dd, td, div';
const BR_SENTINEL = '\u0000';

function normalizeText(text: string): string {
	return text.replace(/\s+/g, ' ').trim();
}

type TocChapterEntry = {
	sectionIndex: number;
	fragment: string | null;
	title: string;
	volume: string | null;
};

function documentBlocks(doc: Document): HTMLElement[] {
	const body = doc.body;
	if (body == null) return [];
	for (const selector of ['script', 'style', 'nav', 'svg', 'rt', 'rp', 'head']) {
		for (const element of Array.from(body.querySelectorAll(selector))) element.remove();
	}
	return Array.from(body.querySelectorAll<HTMLElement>(BLOCK_SELECTOR))
		.filter(element => element.querySelector(BLOCK_SELECTOR) == null);
}

function elementParagraphs(element: HTMLElement): string[] {
	if (/^h[1-6]$/i.test(element.tagName)) {
		const text = normalizeText(element.textContent ?? '');
		return text === '' ? [] : [text];
	}
	const clone = element.cloneNode(true) as HTMLElement;
	for (const br of Array.from(clone.querySelectorAll('br'))) br.replaceWith(BR_SENTINEL);
	const paragraphs: string[] = [];
	let current: string[] = [];
	const flush = (): void => {
		const text = normalizeText(current.join(' '));
		if (text !== '') paragraphs.push(text);
		current = [];
	};
	for (const segment of (clone.textContent ?? '').split(BR_SENTINEL)) {
		const text = normalizeText(segment);
		if (text === '') {
			if (current.length > 0) flush();
		} else {
			current.push(text);
		}
	}
	flush();
	return paragraphs;
}

function paragraphsFromBlocks(blocks: HTMLElement[], title: string): string[] {
	const paragraphs: string[] = [];
	const normalizedTitle = normalizeText(title);
	for (const element of blocks) {
		for (const text of elementParagraphs(element)) {
			if (/^h[1-6]$/i.test(element.tagName) && text === normalizedTitle) continue;
			paragraphs.push(text);
		}
	}
	return paragraphs;
}

function headingOfBlocks(blocks: HTMLElement[]): string {
	for (const element of blocks) {
		if (!/^h[1-6]$/i.test(element.tagName)) continue;
		const text = normalizeText(element.textContent ?? '');
		if (text !== '' && text.length <= 200) return text;
	}
	return '';
}

function collectTocChapters(book: import('foliate-js/view.js').FoliateBook): Map<number, TocChapterEntry[]> {
	const entriesBySection = new Map<number, TocChapterEntry[]>();
	const seen = new Set<string>();
	const walk = (items: import('foliate-js/view.js').FoliateTocItem[], volume: string | null, depth: number): void => {
		for (const item of items) {
			const hasChildren = item.subitems != null && item.subitems.length > 0;
			const label = normalizeText(item.label ?? '');
			const nextVolume = depth === 0 && hasChildren && label !== '' ? label : volume;
			if (!hasChildren && item.href && typeof book.resolveHref === 'function') {
				try {
					const resolved = book.resolveHref(item.href);
					if (resolved != null) {
						const hashIndex = item.href.indexOf('#');
						const rawFragment = hashIndex < 0 ? '' : item.href.slice(hashIndex + 1);
						const fragment = rawFragment === '' ? null : rawFragment;
						const key = resolved.index + '#' + (fragment ?? '');
						if (!seen.has(key)) {
							seen.add(key);
							const entry: TocChapterEntry = {
								sectionIndex: resolved.index,
								fragment,
								title: label,
								volume: depth === 0 ? null : volume,
							};
							const existing = entriesBySection.get(resolved.index);
							if (existing != null) existing.push(entry);
							else entriesBySection.set(resolved.index, [entry]);
						}
					}
				} catch {
					// The table of contents entry cannot be resolved.
				}
			}
			if (item.subitems != null) walk(item.subitems, nextVolume, depth + 1);
		}
	};
	if (book.toc != null) walk(book.toc, null, 0);
	return entriesBySection;
}

function findFragmentElement(doc: Document, fragment: string): Element | null {
	const byId = doc.getElementById(fragment);
	if (byId != null) return byId;
	const byName = Array.from(doc.querySelectorAll('[name]')).find(element => element.getAttribute('name') === fragment);
	if (byName != null) return byName;
	try {
		const decoded = decodeURIComponent(fragment);
		if (decoded !== fragment) {
			const decodedById = doc.getElementById(decoded);
			if (decodedById != null) return decodedById;
			return Array.from(doc.querySelectorAll('[name]')).find(element => element.getAttribute('name') === decoded) ?? null;
		}
	} catch {
		// The fragment is not percent-encoded.
	}
	return null;
}

function compareDocumentOrder(a: Element, b: Element): number {
	if (a === b) return 0;
	const position = a.compareDocumentPosition(b);
	if ((position & Node.DOCUMENT_POSITION_FOLLOWING) !== 0) return -1;
	if ((position & Node.DOCUMENT_POSITION_PRECEDING) !== 0) return 1;
	return 0;
}

function splitSectionBlocks(blocks: HTMLElement[], entries: TocChapterEntry[], doc: Document): Array<{ title: string; volume: string | null; blocks: HTMLElement[] }> {
	const anchors = entries
		.map((entry, entryIndex) => ({
			entryIndex,
			anchor: entry.fragment == null ? null : findFragmentElement(doc, entry.fragment),
		}))
		.filter((entry): entry is { entryIndex: number; anchor: Element } => entry.anchor != null)
		.sort((a, b) => compareDocumentOrder(a.anchor, b.anchor));

	if (anchors.length === 0) {
		return [{ title: entries[0].title, volume: entries[0].volume, blocks }];
	}

	const introEntryIndex = entries.findIndex(entry => entry.fragment == null);
	const defaultEntryIndex = introEntryIndex >= 0 ? introEntryIndex : anchors[0].entryIndex;
	const buckets = new Map<number, HTMLElement[]>();
	for (const block of blocks) {
		let owner = defaultEntryIndex;
		for (const { entryIndex, anchor } of anchors) {
			const anchorIsBeforeBlock = anchor === block
				|| anchor.contains(block)
				|| block.contains(anchor)
				|| (anchor.compareDocumentPosition(block) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;
			if (anchorIsBeforeBlock) owner = entryIndex;
			else break;
		}
		const bucket = buckets.get(owner);
		if (bucket != null) bucket.push(block);
		else buckets.set(owner, [block]);
	}

	return entries.map((entry, entryIndex) => ({
		title: entry.title,
		volume: entry.volume,
		blocks: buckets.get(entryIndex) ?? [],
	}));
}

function chaptersFromSection(doc: Document, blocks: HTMLElement[], entries: TocChapterEntry[] | undefined, sectionIndex: number, sectionId: string | undefined): LocalBookChapter[] {
	const parts = entries != null && entries.length > 0
		? splitSectionBlocks(blocks, entries, doc)
		: [{ title: headingOfBlocks(blocks), volume: entries?.[0]?.volume ?? null, blocks }];

	const chapters: LocalBookChapter[] = [];
	let partIndex = 0;
	for (const part of parts) {
		const title = part.title !== '' ? part.title : headingOfBlocks(part.blocks);
		const paragraphs = paragraphsFromBlocks(part.blocks, title);
		if (paragraphs.length === 0) {
			if (parts.length === 1) {
				const fallback = normalizeText(doc.body?.textContent ?? '');
				if (fallback !== '') paragraphs.push(fallback);
			} else {
				continue;
			}
		}
		if (paragraphs.length === 0) continue;
		chapters.push({
			id: (sectionId ?? 'section-' + sectionIndex) + ':' + partIndex,
			title,
			volume: part.volume,
			paragraphs,
		});
		partIndex++;
	}
	return chapters;
}

function bookInfo(book: import('foliate-js/view.js').FoliateBook, fallbackTitle: string) {
	const metadata = book.metadata ?? {};
	return {
		title: metadataText(metadata.title) ?? fallbackTitle,
		author: metadataText(metadata.author) ?? metadataText(metadata.creator),
		description: metadataText(metadata.description) ?? '',
	};
}

export async function readBookInfo(file: File) {
	const { makeBook } = await import('foliate-js/view.js');
	const book = await makeBook(file);
	try {
		const info = bookInfo(book, stripExtension(file.name));
		if (/<[a-z][^>]*>|&(?:#\d+|\w+);/i.test(info.description)) {
			// Keep markup from embedded descriptions inert, including external images.
			const template = window.document.createElement('template');
			template.innerHTML = info.description;
			for (const node of template.content.querySelectorAll('script, style')) node.remove();
			for (const node of template.content.querySelectorAll('p, br, div, li')) node.after('\n');
			info.description = template.content.textContent?.trim() ?? '';
		}
		let cover: Blob | null = null;
		try {
			cover = await book.getCover?.() ?? null;
		} catch {
			// A missing cover must not hide the book's metadata.
		}
		return { ...info, cover };
	} finally {
		book.destroy?.();
	}
}

async function readChapters(book: import('foliate-js/view.js').FoliateBook): Promise<LocalBookChapter[]> {
	const tocBySection = collectTocChapters(book);
	const sections = book.sections ?? [];
	const chapters: LocalBookChapter[] = [];

	for (let index = 0; index < sections.length; index++) {
		const section = sections[index];
		let doc: Document;
		try {
			doc = await section.createDocument();
		} catch {
			continue;
		}
		const blocks = documentBlocks(doc);
		chapters.push(...chaptersFromSection(doc, blocks, tocBySection.get(index), index, section.id));
	}

	if (chapters.length === 0) {
		throw new Error('The book has no readable chapters.');
	}

	return chapters;
}

export async function parseLocalBook(file: File): Promise<LocalBook> {
	const extension = ebookExtensionOf(file.name);
	const fallbackTitle = stripExtension(file.name);
	if (extension === 'txt' || file.type === 'text/plain') {
		const bytes = new Uint8Array(await file.arrayBuffer());
		return parseTxt(bytes, fallbackTitle);
	}
	const { makeBook } = await import('foliate-js/view.js');
	const book = await makeBook(file);
	try {
		return { ...bookInfo(book, fallbackTitle), chapters: await readChapters(book) };
	} finally {
		book.destroy?.();
	}
}

export function groupLocalChapters<T>(chapters: LocalBookChapter[], summarize: (chapter: LocalBookChapter, index: number) => T) {
	const groups: { volumeId: string; volume: { title: string; chapterCount: number } | null; chapters: T[] }[] = [];
	for (const [index, chapter] of chapters.entries()) {
		let group = groups.at(-1);
		if (!group || (group.volume?.title ?? null) !== chapter.volume) {
			group = {
				volumeId: String(index),
				volume: chapter.volume ? { title: chapter.volume, chapterCount: 0 } : null,
				chapters: [],
			};
			groups.push(group);
		}
		group.chapters.push(summarize(chapter, index));
		if (group.volume) group.volume.chapterCount++;
	}
	return groups;
}
