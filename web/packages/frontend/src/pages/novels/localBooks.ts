/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { unzipSync, unzlibSync } from 'fflate';

export const SUPPORTED_EBOOK_EXTENSIONS = ['txt', 'epub', 'mobi', 'azw3', 'azw', 'fb2', 'cbz', 'umd', 'jar', 'pdf'] as const;

const SUPPORTED_EBOOK_TYPES = new Set([
	'text/plain',
	'application/epub+zip',
	'application/x-mobipocket-ebook',
	'application/vnd.amazon.mobi8-ebook',
	'application/x-fictionbook+xml',
	'application/vnd.comicbook+zip',
	'application/x-umd',
	'application/java-archive',
	'application/x-java-archive',
	'application/pdf',
]);

export type LocalBookImage = {
	src: string;
	alt: string;
	width?: number;
	height?: number;
};

export type LocalBookChapter = {
	id: string;
	title: string;
	volume: string | null;
	paragraphs: string[];
	images?: LocalBookImage[];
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
	return parseTxtContent(decodeTxt(bytes), fallbackTitle);
}

function parseTxtContent(rawText: string, fallbackTitle: string): LocalBook {
	const text = rawText.replace(/\r\n?/g, '\n');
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

const UMD_SIGNATURE = [0x89, 0x9b, 0x9a, 0xde] as const;

function isUmd(bytes: Uint8Array): boolean {
	return bytes.length >= UMD_SIGNATURE.length && UMD_SIGNATURE.every((value, index) => bytes[index] === value);
}

function readU32Le(bytes: Uint8Array, offset: number): number {
	return (bytes[offset] | (bytes[offset + 1] << 8) | (bytes[offset + 2] << 16) | (bytes[offset + 3] << 24)) >>> 0;
}

function decodeUtf16Le(bytes: Uint8Array): string {
	return new TextDecoder('utf-16le').decode(bytes).replace(/\0+$/, '');
}

function umdImageMime(bytes: Uint8Array): string | null {
	if (bytes.length >= 3 && bytes[0] === 0xff && bytes[1] === 0xd8 && bytes[2] === 0xff) return 'image/jpeg';
	if (bytes.length >= 8 && bytes[0] === 0x89 && bytes[1] === 0x50 && bytes[2] === 0x4e && bytes[3] === 0x47) return 'image/png';
	if (bytes.length >= 6 && bytes[0] === 0x47 && bytes[1] === 0x49 && bytes[2] === 0x46) return 'image/gif';
	if (bytes.length >= 2 && bytes[0] === 0x42 && bytes[1] === 0x4d) return 'image/bmp';
	if (bytes.length >= 12 && bytes[0] === 0x52 && bytes[1] === 0x49 && bytes[2] === 0x46 && bytes[3] === 0x46 &&
		bytes[8] === 0x57 && bytes[9] === 0x45 && bytes[10] === 0x42 && bytes[11] === 0x50) return 'image/webp';
	return null;
}

function bytesToDataUrl(bytes: Uint8Array, mime: string): string {
	let binary = '';
	const chunkSize = 0x8000;
	for (let offset = 0; offset < bytes.length; offset += chunkSize) {
		binary += String.fromCharCode(...bytes.subarray(offset, offset + chunkSize));
	}
	return 'data:' + mime + ';base64,' + btoa(binary);
}

const UMD_OWNER_KEEP = new Set([0x0a, 0xf0, 0xf1]);

type UmdFunctionBlock = { id: number; payload: Uint8Array };
type UmdDataBlock = { id: number; owner: number; data: Uint8Array };

function scanUmd(bytes: Uint8Array): { rawType: number; functions: UmdFunctionBlock[]; dataBlocks: UmdDataBlock[] } {
	let pos = 4;
	let owner = 0;
	let rawType = bytes[9] ?? 1;
	const functions: UmdFunctionBlock[] = [];
	const dataBlocks: UmdDataBlock[] = [];
	while (pos + 5 <= bytes.length) {
		const marker = bytes[pos];
		if (marker === 0x23) {
			const id = bytes[pos + 1] | (bytes[pos + 2] << 8);
			const total = bytes[pos + 4];
			if (total < 5 || pos + total > bytes.length) break;
			const payload = bytes.subarray(pos + 5, pos + total);
			functions.push({ id, payload });
			if (id === 0x01 && payload.length > 0) rawType = payload[0];
			if (!UMD_OWNER_KEEP.has(id)) owner = id;
			pos += total;
			continue;
		}
		if (marker === 0x24) {
			if (pos + 9 > bytes.length) break;
			const id = readU32Le(bytes, pos + 1);
			const total = readU32Le(bytes, pos + 5);
			if (total < 9 || pos + total > bytes.length) break;
			dataBlocks.push({ id, owner, data: bytes.subarray(pos + 9, pos + total) });
			pos += total;
			continue;
		}
		break;
	}
	return { rawType, functions, dataBlocks };
}

function umdPointerTarget(functions: UmdFunctionBlock[], type: number, dataIds: Set<number>): number | null {
	for (const fn of functions) {
		if (fn.id !== type) continue;
		if (fn.payload.length >= 6) {
			const value = readU32Le(fn.payload, 2);
			if (dataIds.has(value)) return value;
		}
		if (fn.payload.length >= 4) {
			const value = readU32Le(fn.payload, 0);
			if (dataIds.has(value)) return value;
		}
	}
	return null;
}

function umdCoverTarget(functions: UmdFunctionBlock[], dataIds: Set<number>): number | null {
	for (const fn of functions) {
		if (fn.id !== 0x82) continue;
		if (fn.payload.length >= 5) {
			const value = readU32Le(fn.payload, 1);
			if (dataIds.has(value)) return value;
		}
		if (fn.payload.length >= 4) {
			const value = readU32Le(fn.payload, 0);
			if (dataIds.has(value)) return value;
		}
	}
	return null;
}

function parseUmdTitles(bytes: Uint8Array): string[] {
	const titles: string[] = [];
	let pos = 0;
	while (pos < bytes.length) {
		const byteLength = bytes[pos++];
		if (byteLength === 0) continue;
		if (pos + byteLength > bytes.length) break;
		titles.push(decodeUtf16Le(bytes.subarray(pos, pos + byteLength)).trim());
		pos += byteLength;
	}
	return titles;
}

function parseUmd(bytes: Uint8Array, fallbackTitle: string): { book: LocalBook; cover: Blob | null } {
	if (!isUmd(bytes) || bytes.length < 12 || bytes[4] !== 0x23) {
		throw new Error('The file is not a UMD book.');
	}
	const { rawType, functions, dataBlocks } = scanUmd(bytes);
	const type = bytes[9] ?? rawType;
	if (type !== 0x01 && type !== 0x02 && type !== 0x03) {
		throw new Error('The UMD book type is not supported.');
	}

	let title = '';
	let author = '';
	for (const fn of functions) {
		if (fn.id === 0x02) title = decodeUtf16Le(fn.payload).trim();
		else if (fn.id === 0x03) author = decodeUtf16Le(fn.payload).trim();
	}

	const dataIds = new Set(dataBlocks.map(block => block.id));
	const offsetId = umdPointerTarget(functions, 0x83, dataIds);
	const titleId = umdPointerTarget(functions, 0x84, dataIds);
	const pageOffsetId = umdPointerTarget(functions, 0x87, dataIds);
	const indexId = umdPointerTarget(functions, 0x81, dataIds);
	const coverId = umdCoverTarget(functions, dataIds);

	const reserved = new Set<number>();
	for (const id of [offsetId, titleId, pageOffsetId, indexId, coverId]) {
		if (id != null) reserved.add(id);
	}

	const offsetBlock = offsetId == null ? null : dataBlocks.find(block => block.id === offsetId) ?? null;
	const titleBlock = titleId == null ? null : dataBlocks.find(block => block.id === titleId) ?? null;
	let offsets: Uint32Array | null = null;
	if (offsetBlock != null && offsetBlock.data.length % 4 === 0) {
		offsets = new Uint32Array(offsetBlock.data.length / 4);
		for (let index = 0; index < offsets.length; index++) offsets[index] = readU32Le(offsetBlock.data, index * 4);
	}
	const titles = titleBlock != null ? parseUmdTitles(titleBlock.data) : [];

	const imageBlocks: UmdDataBlock[] = [];
	for (const block of dataBlocks) {
		if (reserved.has(block.id)) continue;
		if (umdImageMime(block.data) == null) continue;
		if (type === 0x01 && block.owner !== 0x0e && block.owner !== 0x0f) continue;
		imageBlocks.push(block);
	}
	const imageSet = new Set(imageBlocks);

	const contentChunks: Uint8Array[] = [];
	let allContentLength = 0;
	for (const block of dataBlocks) {
		if (reserved.has(block.id) || imageSet.has(block)) continue;
		try {
			const chunk = unzlibSync(block.data);
			contentChunks.push(chunk);
			allContentLength += chunk.length;
		} catch {
			if (type === 0x01) throw new Error('The UMD content block is malformed.');
		}
	}
	const allContent = new Uint8Array(allContentLength);
	let written = 0;
	for (const chunk of contentChunks) {
		allContent.set(chunk, written);
		written += chunk.length;
	}

	const textChapters: LocalBookChapter[] = [];
	if (allContent.length > 0) {
		const decoder = new TextDecoder('utf-16le');
		if (offsets != null && offsets.length > 0) {
			for (let index = 0; index < offsets.length; index++) {
				const start = offsets[index];
				const end = index + 1 < offsets.length ? offsets[index + 1] : allContent.length;
				if (start > end || end > allContent.length) continue;
				const text = decoder.decode(allContent.subarray(start, end))
					.replace(/\u2029/g, '\n')
					.replace(/\0/g, '');
				const paragraphs = txtParagraphs(text.replace(/\r\n?/g, '\n').split('\n'));
				if (paragraphs.length === 0) continue;
				textChapters.push({
					id: 'umd-' + index,
					title: titles[index] ?? '',
					volume: null,
					paragraphs,
				});
			}
		} else if (type === 0x01) {
			throw new Error('The UMD chapter table is missing.');
		}
	}

	const imageChapters: LocalBookChapter[] = [];
	for (const [index, block] of imageBlocks.entries()) {
		const mime = umdImageMime(block.data);
		if (mime == null) continue;
		const pageTitle = titles[index] || `第 ${index + 1} 页`;
		imageChapters.push({
			id: 'umd-image-' + index,
			title: pageTitle,
			volume: null,
			paragraphs: [],
			images: [{ src: bytesToDataUrl(block.data, mime), alt: pageTitle }],
		});
	}

	const chapters = [...textChapters, ...imageChapters];
	if (chapters.length === 0) throw new Error('The book has no readable chapters.');

	let cover: Blob | null = null;
	const coverBlock = coverId != null
		? dataBlocks.find(block => block.id === coverId)
		: dataBlocks.find(block => block.owner === 0x82 && umdImageMime(block.data) != null);
	if (coverBlock != null) {
		const mime = umdImageMime(coverBlock.data);
		if (mime != null) cover = new Blob([coverBlock.data.slice()], { type: mime });
	}
	if (cover == null && imageBlocks.length > 0) {
		const mime = umdImageMime(imageBlocks[0].data);
		if (mime != null) cover = new Blob([imageBlocks[0].data.slice()], { type: mime });
	}
	if (cover == null) {
		for (let offset = 0; offset + 19 <= bytes.length; offset++) {
			if (bytes[offset] === 0x23 && bytes[offset + 1] === 0x82 && bytes[offset + 10] === 0x24) {
				const coverSize = readU32Le(bytes, offset + 15);
				if (coverSize >= 9) {
					const coverLength = coverSize - 9;
					if (offset + 19 + coverLength <= bytes.length) {
						const data = bytes.subarray(offset + 19, offset + 19 + coverLength);
						const mime = umdImageMime(data);
						if (mime != null) {
							cover = new Blob([data.slice()], { type: mime });
							break;
						}
					}
				}
			}
			if (bytes[offset] === 0x23 && bytes[offset + 1] === 0x0c && bytes[offset + 2] === 0 &&
				bytes[offset + 3] === 0x01 && bytes[offset + 4] === 0x09) {
				break;
			}
		}
	}

	const bookTitle = title !== '' ? title : fallbackTitle;
	return {
		book: {
			title: bookTitle,
			author: author !== '' ? author : null,
			chapters,
		},
		cover,
	};
}

function canRenderPdf(): boolean {
	return typeof window !== 'undefined' && typeof window.document !== 'undefined';
}

async function openPdf(file: File) {
	const [pdfjs, worker] = await Promise.all([
		import('pdfjs-dist'),
		import('pdfjs-dist/build/pdf.worker.min.mjs?url'),
	]);
	if (typeof worker.default === 'string') pdfjs.GlobalWorkerOptions.workerSrc = worker.default;
	const data = new Uint8Array(await file.arrayBuffer());
	const loadingTask = pdfjs.getDocument({ data });
	const document = await loadingTask.promise;
	return { pdfjs, document, loadingTask };
}

function pdfMetadataText(value: unknown): string | null {
	return typeof value === 'string' && value.trim() !== '' ? value.trim() : null;
}

type PdfTextItem = {
	str: string;
	transform?: number[];
	width?: number;
	height?: number;
	hasEOL?: boolean;
};

function pdfPageParagraphs(items: unknown[]): string[] {
	const lines: Array<{ text: string; x: number; y: number; size: number }> = [];
	let current = '';
	let startX = 0;
	let lastEndX = 0;
	let lastY: number | null = null;
	let size = 10;
	const flush = (): void => {
		const text = current.replace(/\s+/g, ' ').trim();
		if (text !== '') lines.push({ text, x: startX, y: lastY ?? 0, size });
		current = '';
		startX = 0;
		lastEndX = 0;
	};
	for (const raw of items) {
		if (raw == null || typeof raw !== 'object' || !('str' in raw)) continue;
		const item = raw as PdfTextItem;
		if (item.str === '') {
			if (item.hasEOL) flush();
			continue;
		}
		const transform = item.transform ?? [1, 0, 0, 1, 0, 0];
		const x = Number(transform[4] ?? 0);
		const y = Number(transform[5] ?? 0);
		const itemSize = Math.hypot(Number(transform[0] ?? 1), Number(transform[1] ?? 0)) || Number(item.height) || 10;
		if (lastY != null && Math.abs(y - lastY) > Math.max(size, itemSize) * 0.6) flush();
		if (current === '') {
			startX = x;
			lastEndX = x;
			size = itemSize;
		} else {
			const gap = x - lastEndX;
			const cjk = /[\u3000-\u9fff]$/.test(current) || /^[\u3000-\u9fff]/.test(item.str);
			if (gap > itemSize * 0.3 && !cjk) current += ' ';
		}
		current += item.str;
		lastEndX = x + (Number(item.width) || item.str.length * itemSize * 0.5);
		lastY = y;
		if (item.hasEOL) flush();
	}
	flush();

	const paragraphs: string[] = [];
	let block = '';
	let previous: { text: string; x: number; y: number; size: number } | null = null;
	for (const line of lines) {
		const newParagraph = previous == null
			|| Math.abs(previous.y - line.y) > Math.max(previous.size, line.size) * 2.1
			|| line.x > previous.x + line.size * 0.8;
		if (newParagraph) {
			if (block !== '') paragraphs.push(block);
			block = line.text;
		} else {
			const cjk = /[\u3000-\u9fff]$/.test(block) || /^[\u3000-\u9fff]/.test(line.text);
			block += (cjk ? '' : ' ') + line.text;
		}
		previous = line;
	}
	if (block !== '') paragraphs.push(block);
	return paragraphs;
}

async function renderPdfPage(page: any, scale: number, type: string, quality?: number): Promise<string> {
	const viewport = page.getViewport({ scale });
	const canvas = window.document.createElement('canvas');
	canvas.width = Math.max(1, Math.floor(viewport.width));
	canvas.height = Math.max(1, Math.floor(viewport.height));
	const context = canvas.getContext('2d');
	if (context == null) throw new Error('The canvas is unavailable.');
	await page.render({ canvas, canvasContext: context, viewport }).promise;
	return canvas.toDataURL(type, quality);
}

async function parsePdf(file: File, fallbackTitle: string): Promise<{ book: LocalBook; cover: Blob | null }> {
	const { document, loadingTask } = await openPdf(file);
	try {
		const metadata = await document.getMetadata().catch(() => null);
		const info = metadata?.info as { Title?: unknown; Author?: unknown } | undefined;
		const title = pdfMetadataText(info?.Title) ?? fallbackTitle;
		const author = pdfMetadataText(info?.Author);
		const chapters: LocalBookChapter[] = [];
		const pageCount = document.numPages;
		let firstImageSrc: string | null = null;
		for (let pageNumber = 1; pageNumber <= pageCount; pageNumber++) {
			const page = await document.getPage(pageNumber);
			const pageTitle = `第 ${pageNumber} 页`;
			let image: LocalBookImage | null = null;
			if (canRenderPdf()) {
				try {
					const base = page.getViewport({ scale: 1 });
					const scale = Math.min(1.5, 1400 / Math.max(1, base.width));
					const viewport = page.getViewport({ scale });
					const src = await renderPdfPage(page, scale, 'image/jpeg', 0.85);
					image = { src, alt: pageTitle, width: Math.round(viewport.width), height: Math.round(viewport.height) };
					if (pageNumber === 1) firstImageSrc = src;
				} catch {
					// Fall back to the text layer below.
				}
			}
			if (image != null) {
				chapters.push({ id: 'pdf-' + (pageNumber - 1), title: pageTitle, volume: null, paragraphs: [], images: [image] });
			} else {
				const content = await page.getTextContent();
				const paragraphs = pdfPageParagraphs(content.items as unknown[]);
				if (paragraphs.length > 0) {
					chapters.push({ id: 'pdf-' + (pageNumber - 1), title: pageTitle, volume: null, paragraphs });
				}
			}
			page.cleanup?.();
		}
		if (chapters.length === 0) throw new Error('The book has no readable chapters.');

		let cover: Blob | null = null;
		if (firstImageSrc != null) {
			try {
				cover = await (await window.fetch(firstImageSrc)).blob();
			} catch {
				// A missing cover must not hide the book.
			}
		}
		return { book: { title, author, chapters }, cover };
	} finally {
		await loadingTask.destroy();
	}
}

async function readPdfInfo(file: File, fallbackTitle: string) {
	const { document, loadingTask } = await openPdf(file);
	try {
		const metadata = await document.getMetadata().catch(() => null);
		const info = metadata?.info as { Title?: unknown; Author?: unknown } | undefined;
		let cover: Blob | null = null;
		if (canRenderPdf()) {
			try {
				const page = await document.getPage(1);
				const base = page.getViewport({ scale: 1 });
				const scale = Math.min(1, 320 / Math.max(1, base.width));
				const dataUrl = await renderPdfPage(page, scale, 'image/jpeg', 0.8);
				cover = await (await window.fetch(dataUrl)).blob();
				page.cleanup?.();
			} catch {
				// A missing cover must not hide the book.
			}
		}
		return {
			title: pdfMetadataText(info?.Title) ?? fallbackTitle,
			author: pdfMetadataText(info?.Author),
			description: '',
			cover,
		};
	} finally {
		await loadingTask.destroy();
	}
}

const JAR_TEXT_EXTENSIONS = new Set(['txt', 'md', 'html', 'htm', 'xhtml']);
const JAR_IGNORED_EXTENSIONS = new Set([
	'class', 'png', 'jpg', 'jpeg', 'gif', 'bmp', 'webp', 'ico', 'svg',
	'wav', 'mp3', 'ogg', 'mid', 'midi', 'amr', 'aac', 'jar', 'zip', 'mf', 'sf', 'rsa', 'dsa',
]);

function htmlToText(html: string): string {
	const doc = new DOMParser().parseFromString(html, 'text/html');
	for (const node of Array.from(doc.querySelectorAll('script, style'))) node.remove();
	for (const node of Array.from(doc.querySelectorAll('p, div, li, h1, h2, h3, h4, h5, h6, br'))) {
		if (node.tagName === 'BR') node.replaceWith('\n');
		else node.after('\n');
	}
	return doc.body?.textContent ?? html;
}

function looksLikeText(text: string): boolean {
	const sample = text.slice(0, 4000);
	let bad = 0;
	for (const char of sample) {
		const code = char.codePointAt(0) ?? 0;
		if (char === '\uFFFD' || (code < 0x20 && char !== '\n' && char !== '\r' && char !== '\t')) bad++;
	}
	return sample.length > 0 && bad <= sample.length * 0.05;
}

function parseJar(bytes: Uint8Array, fallbackTitle: string): LocalBook {
	let entries: Record<string, Uint8Array>;
	try {
		entries = unzipSync(bytes);
	} catch {
		throw new Error('The JAR archive cannot be read.');
	}
	const files = Object.entries(entries).filter(([name, data]) =>
		!name.endsWith('/') && data.length > 0 && !/^META-INF\//i.test(name));
	let candidates = files.filter(([name]) => JAR_TEXT_EXTENSIONS.has(ebookExtensionOf(name)));
	if (candidates.length === 0) {
		candidates = files
			.filter(([name]) => !JAR_IGNORED_EXTENSIONS.has(ebookExtensionOf(name)))
			.filter(([, data]) => looksLikeText(decodeTxt(data)));
	}
	if (candidates.length === 0) throw new Error('The JAR archive holds no readable text.');
	candidates.sort(([a], [b]) => a.localeCompare(b, undefined, { numeric: true, sensitivity: 'base' }));

	const chapters: LocalBookChapter[] = [];
	for (const [index, [name, data]] of candidates.entries()) {
		const extension = ebookExtensionOf(name);
		let text = decodeTxt(data);
		if (extension === 'html' || extension === 'htm' || extension === 'xhtml') text = htmlToText(text);
		const entryTitle = stripExtension(name.split('/').pop() ?? name) || fallbackTitle;
		const parsed = parseTxtContent(text, entryTitle);
		for (const chapter of parsed.chapters) {
			chapters.push({
				...chapter,
				id: 'jar-' + index + '-' + chapters.length,
				title: chapter.title || entryTitle,
			});
		}
	}
	if (chapters.length === 0) throw new Error('The book has no readable chapters.');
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
	const sectionsLength = Array.isArray(book.sections) ? book.sections.length : 0;
	const visitedGroups = new Set<import('foliate-js/view.js').FoliateTocItem[]>();
	const frames: Array<{ items: import('foliate-js/view.js').FoliateTocItem[]; index: number; volume: string | null; depth: number }> = [];
	if (Array.isArray(book.toc) && book.toc.length > 0) {
		visitedGroups.add(book.toc);
		frames.push({ items: book.toc, index: 0, volume: null, depth: 0 });
	}
	let visited = 0;
	while (frames.length > 0 && visited < 10000) {
		const frame = frames[frames.length - 1];
		if (frame.index >= frame.items.length) {
			frames.pop();
			continue;
		}
		const item = frame.items[frame.index++];
		visited++;
		if (item == null) continue;
		const subitems = Array.isArray(item.subitems) ? item.subitems : [];
		const hasChildren = subitems.length > 0;
		const label = normalizeText(item.label ?? '');
		const nextVolume = frame.depth === 0 && hasChildren && label !== '' ? label : frame.volume;
		if (!hasChildren && item.href && typeof book.resolveHref === 'function') {
			try {
				const resolved = book.resolveHref(item.href);
				if (resolved != null && Number.isInteger(resolved.index) && resolved.index >= 0 && resolved.index < sectionsLength) {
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
							volume: frame.depth === 0 ? null : frame.volume,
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
		if (hasChildren && frame.depth < 32 && !visitedGroups.has(subitems)) {
			visitedGroups.add(subitems);
			frames.push({ items: subitems, index: 0, volume: nextVolume, depth: frame.depth + 1 });
		}
	}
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

const CBZ_IMAGE_TYPES: Record<string, string> = {
	jpg: 'image/jpeg',
	jpeg: 'image/jpeg',
	jfif: 'image/jpeg',
	jpe: 'image/jpeg',
	png: 'image/png',
	gif: 'image/gif',
	bmp: 'image/bmp',
	webp: 'image/webp',
	avif: 'image/avif',
	jxl: 'image/jxl',
	svg: 'image/svg+xml',
};

const CBZ_NAME_COLLATOR = new Intl.Collator('en', { numeric: true, sensitivity: 'base' });

function cbzImageMime(name: string, bytes?: Uint8Array): string | null {
	if (bytes != null) {
		const sniffed = umdImageMime(bytes);
		if (sniffed != null) return sniffed;
	}
	return CBZ_IMAGE_TYPES[ebookExtensionOf(name)] ?? null;
}

function decodeXmlEntities(value: string): string {
	return value.replace(/&(#x[0-9a-f]+|#\d+|amp|lt|gt|quot|apos);/gi, (match, entity: string) => {
		const lower = entity.toLowerCase();
		if (lower === 'amp') return '&';
		if (lower === 'lt') return '<';
		if (lower === 'gt') return '>';
		if (lower === 'quot') return '"';
		if (lower === 'apos') return '\'';
		const codePoint = lower.startsWith('#x') ? Number.parseInt(lower.slice(2), 16) : Number.parseInt(lower.slice(1), 10);
		if (Number.isFinite(codePoint) && codePoint >= 0 && codePoint <= 0x10ffff) {
			try {
				return String.fromCodePoint(codePoint);
			} catch {
				return match;
			}
		}
		return match;
	});
}

function xmlTagText(xml: string, tag: string): string {
	const match = new RegExp('<' + tag + '(?:\\s[^>]*)?>([\\s\\S]*?)</' + tag + '>', 'i').exec(xml);
	return match == null ? '' : decodeXmlEntities(match[1]).trim();
}

function parseCbz(bytes: Uint8Array, fallbackTitle: string): { book: LocalBook; cover: Blob | null } {
	let entries: Record<string, Uint8Array>;
	try {
		entries = unzipSync(bytes, {
			filter: info => {
				if (info.name.endsWith('/')) return false;
				const normalized = info.name.replace(/\\/g, '/');
				const base = normalized.split('/').pop() ?? '';
				if (normalized.startsWith('__MACOSX/') || base.startsWith('.')) return false;
				return base.toLowerCase() === 'comicinfo.xml' || Object.hasOwn(CBZ_IMAGE_TYPES, ebookExtensionOf(base));
			},
		});
	} catch (error) {
		throw new Error('The CBZ file is damaged or unsupported.', { cause: error });
	}
	const names = Object.keys(entries);
	const imageNames = names
		.filter(name => Object.hasOwn(CBZ_IMAGE_TYPES, ebookExtensionOf(name)))
		.sort((a, b) => CBZ_NAME_COLLATOR.compare(a, b));
	if (imageNames.length === 0) throw new Error('The CBZ file contains no images.');

	let title = fallbackTitle;
	let author: string | null = null;
	const comicInfoName = names.find(name => (name.split('/').pop() ?? '').toLowerCase() === 'comicinfo.xml');
	if (comicInfoName != null) {
		const xml = new TextDecoder().decode(entries[comicInfoName]);
		const parsedTitle = xmlTagText(xml, 'Title');
		const parsedAuthor = xmlTagText(xml, 'Writer');
		if (parsedTitle !== '') title = parsedTitle;
		if (parsedAuthor !== '') author = parsedAuthor;
	}

	const chapters: LocalBookChapter[] = [];
	let cover: Blob | null = null;
	for (const name of imageNames) {
		const data = entries[name];
		const mime = cbzImageMime(name, data);
		if (mime == null || data.length === 0) continue;
		cover ??= new Blob([data.slice()], { type: mime });
		const pageNumber = chapters.length + 1;
		const pageTitle = `第 ${pageNumber} 页`;
		chapters.push({
			id: 'cbz-' + (pageNumber - 1),
			title: pageTitle,
			volume: null,
			paragraphs: [],
			images: [{ src: bytesToDataUrl(data, mime), alt: pageTitle }],
		});
	}

	return { book: { title, author, chapters }, cover };
}

function withTimeout<T>(promise: Promise<T>, ms: number, message: string): Promise<T> {
	return new Promise((resolve, reject) => {
		const timer = globalThis.setTimeout(() => reject(new Error(message)), ms);
		promise.then(
			value => {
				globalThis.clearTimeout(timer);
				resolve(value);
			},
			error => {
				globalThis.clearTimeout(timer);
				reject(error);
			},
		);
	});
}

async function openFoliateBook(file: File) {
	if (file.size === 0) throw new Error('The book file is empty.');
	const { makeBook } = await import('foliate-js/view.js');
	try {
		return await withTimeout(makeBook(file), 45000, 'The book took too long to parse.');
	} catch (error) {
		const detail = error instanceof Error && error.message !== '' ? ' ' + error.message : '';
		throw new Error('Unable to parse this book.' + detail, { cause: error });
	}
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
	const extension = ebookExtensionOf(file.name);
	const fallbackTitle = stripExtension(file.name);
	if (extension === 'umd') {
		const { book, cover } = parseUmd(new Uint8Array(await file.arrayBuffer()), fallbackTitle);
		return { title: book.title, author: book.author, description: '', cover };
	}
	if (extension === 'pdf' || file.type === 'application/pdf') {
		return readPdfInfo(file, fallbackTitle);
	}
	if (extension === 'cbz' || file.type === 'application/vnd.comicbook+zip') {
		const { book, cover } = parseCbz(new Uint8Array(await file.arrayBuffer()), fallbackTitle);
		return { title: book.title, author: book.author, description: '', cover };
	}
	if (extension === 'jar' || file.type === 'application/java-archive' || file.type === 'application/x-java-archive') {
		const book = parseJar(new Uint8Array(await file.arrayBuffer()), fallbackTitle);
		return { title: book.title, author: book.author, description: '', cover: null as Blob | null };
	}
	const book = await openFoliateBook(file);
	try {
		const info = bookInfo(book, fallbackTitle);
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
			const coverPromise = book.getCover?.();
			if (coverPromise != null) cover = await withTimeout(Promise.resolve(coverPromise), 10000, 'Cover loading timed out.');
		} catch {
			// A missing cover must not hide the book's metadata.
		}
		return { ...info, cover };
	} finally {
		book.destroy?.();
	}
}

async function loadSectionDocument(section: import('foliate-js/view.js').FoliateSection): Promise<Document> {
	const loadOnce = async (): Promise<Document> => {
		const createDocument = section.createDocument;
		if (typeof createDocument === 'function') {
			return await withTimeout(Promise.resolve().then(() => createDocument.call(section)), 10000, 'Section parsing timed out.');
		}
		const load = section.load;
		if (typeof load === 'function') {
			const source = await withTimeout(Promise.resolve().then(() => load.call(section)), 10000, 'Section loading timed out.');
			if (typeof source === 'string') {
				const response = await withTimeout(window.fetch(source), 10000, 'Section loading timed out.');
				if (!response.ok) throw new Error('Section request failed.');
				const html = await withTimeout(response.text(), 10000, 'Section loading timed out.');
				return new DOMParser().parseFromString(html, 'text/html');
			}
		}
		throw new Error('Section cannot be loaded.');
	};
	let lastError: unknown;
	for (let attempt = 0; attempt < 2; attempt++) {
		try {
			return await loadOnce();
		} catch (error) {
			lastError = error;
		}
	}
	throw lastError instanceof Error ? lastError : new Error('Section cannot be loaded.');
}

async function readChapters(book: import('foliate-js/view.js').FoliateBook): Promise<LocalBookChapter[]> {
	const tocBySection = collectTocChapters(book);
	const sections = Array.isArray(book.sections) ? book.sections : [];
	if (sections.length === 0) throw new Error('The book has no readable sections.');
	const chapters: LocalBookChapter[] = [];
	let failedSections = 0;
	const maxFailedSections = 5;

	for (let index = 0; index < sections.length; index++) {
		const section = sections[index];
		let doc: Document;
		try {
			doc = await loadSectionDocument(section);
			failedSections = 0;
		} catch {
			failedSections++;
			if (failedSections >= maxFailedSections) break;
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
	if (extension === 'umd' || file.type === 'application/x-umd') {
		return parseUmd(new Uint8Array(await file.arrayBuffer()), fallbackTitle).book;
	}
	if (extension === 'pdf' || file.type === 'application/pdf') {
		return (await parsePdf(file, fallbackTitle)).book;
	}
	if (extension === 'cbz' || file.type === 'application/vnd.comicbook+zip') {
		return parseCbz(new Uint8Array(await file.arrayBuffer()), fallbackTitle).book;
	}
	if (extension === 'jar' || file.type === 'application/java-archive' || file.type === 'application/x-java-archive') {
		return parseJar(new Uint8Array(await file.arrayBuffer()), fallbackTitle);
	}
	const book = await openFoliateBook(file);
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
