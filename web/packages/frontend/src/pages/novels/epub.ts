/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { strToU8, zipSync } from 'fflate';
import * as mfm from 'mfm-js';
import { BOOK_PAGE_SIZE, bookPath, fetchBookChapters, fetchBookVolumes, fetchChapter } from './books.js';
import { parseNovelRichText, splitNovelParagraphs } from './rich-text.js';
import type { BookChapter, BookDetail } from './books.js';

function xml(value: string): string {
	return value.toWellFormed().replace(/[^\t\n\r\u0020-\uD7FF\uE000-\uFFFD\u{10000}-\u{10FFFF}]/gu, '')
		.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');
}

function inline(nodes: mfm.MfmNode[]): string {
	return nodes.map((node): string => {
		switch (node.type) {
			case 'text': return xml(node.props.text).replace(/\r?\n/g, '<br/>');
			case 'bold': return `<strong>${inline(node.children)}</strong>`;
			case 'italic': return `<em>${inline(node.children)}</em>`;
			case 'small': return `<small>${inline(node.children)}</small>`;
			case 'strike': return `<s>${inline(node.children)}</s>`;
			case 'quote': return `<span style="display:block;margin-left:1em">${inline(node.children)}</span>`;
			case 'center': return `<span style="display:block;text-align:center">${inline(node.children)}</span>`;
			case 'plain': return inline(node.children);
			case 'blockCode':
			case 'inlineCode': return `<code style="white-space:pre-wrap">${xml(node.props.code)}</code>`;
			case 'mathBlock':
			case 'mathInline': return xml(node.props.formula);
			case 'url':
			case 'link': {
				const label = node.type === 'link' ? inline(node.children) : xml(node.props.url);
				if (!URL.canParse(node.props.url) || !/^https?:\/\//i.test(node.props.url)) return label;
				return `<a href="${xml(new URL(node.props.url).href)}">${label}</a>`;
			}
			case 'fn': {
				const { name, args } = node.props;
				const text = inline(node.children);
				if (name === 'ruby' && node.children.length === 1 && node.children[0].type === 'text') {
					const parts = node.children[0].props.text.match(/^(.+)\s+(\S+)$/);
					if (parts) return `<ruby>${xml(parts[1])}<rt>${xml(parts[2])}</rt></ruby>`;
				}
				if (/^x[234]$/.test(name)) return `<span style="font-size:${name[1]}em">${text}</span>`;
				if ((name === 'fg' || name === 'bg') && typeof args.color === 'string' && /^(?:[a-f\d]{3}|[a-f\d]{6})$/i.test(args.color)) {
					return `<span style="${name === 'fg' ? 'color' : 'background-color'}:#${args.color}">${text}</span>`;
				}
				return text;
			}
			default: return xml(mfm.toString(node));
		}
	}).join('');
}

function page(title: string, body: string): string {
	return `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">
<head><title>${xml(title)}</title><style>img{max-width:100%;height:auto}p{white-space:pre-wrap}</style></head>
<body><h1>${xml(title)}</h1>${body}</body></html>`;
}

export async function buildEpub(book: BookDetail, options: { source: boolean; drafts: boolean }, signal: AbortSignal) {
	const volumes = await fetchBookVolumes(book.id, signal);
	const chapters: BookChapter[] = [];
	let cursor: string | undefined;
	for (;;) {
		const batch = await fetchBookChapters(book.id, cursor, signal);
		chapters.push(...batch.filter(chapter => options.drafts || !chapter.draft));
		if (batch.length < BOOK_PAGE_SIZE) break;
		cursor = batch.at(-1)?.id;
	}
	if (!chapters.length) return null;
	chapters.reverse();

	const files: Record<string, Uint8Array> = {
		mimetype: strToU8('application/epub+zip'),
		'META-INF/container.xml': strToU8(`<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
<rootfiles><rootfile full-path="EPUB/book.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`),
	};
	const manifest: string[] = [];
	const spine: string[] = [];

	function add(path: string, data: string | Uint8Array, type: string, properties = ''): void {
		const id = 'item' + manifest.length;
		files['EPUB/' + path] = typeof data === 'string' ? strToU8(data) : data;
		manifest.push(`<item id="${id}" href="${path}" media-type="${type}"${properties ? ` properties="${properties}"` : ''}/>`);
		if (type === 'application/xhtml+xml') spine.push(`<itemref idref="${id}"/>`);
	}

	const images = new Map<string, string>();
	let missingImages = false;

	async function image(url: string, alt: string, cover = false): Promise<string> {
		let path = images.get(url);
		if (!path) {
			try {
				const src = new URL(url, window.location.href);
				if (!['http:', 'https:'].includes(src.protocol)) throw new Error('Unsupported image URL');
				const response = await window.fetch(src, { signal: AbortSignal.any([signal, AbortSignal.timeout(15000)]), credentials: 'omit', referrerPolicy: 'no-referrer' });
				const blob = await response.blob();
				if (!response.ok || !/^image\/(jpeg|png|gif|webp)$/.test(blob.type)) throw new Error('Unsupported image');
				path = `image${images.size}.${blob.type.slice(6)}`;
				add(path, new Uint8Array(await blob.arrayBuffer()), blob.type, cover ? 'cover-image' : '');
				images.set(url, path);
			} catch {
				signal.throwIfAborted();
				missingImages = true;
				return xml(alt);
			}
		}
		return `<img src="${path}" alt="${xml(alt)}"/>`;
	}

	async function render(body: string): Promise<string> {
		const paragraphs = [];
		for (const paragraph of splitNovelParagraphs(body)) {
			let content = '';
			for (const fragment of parseNovelRichText(paragraph)) {
				content += fragment.type === 'image' ? await image(fragment.url, fragment.alt) : inline(mfm.parse(fragment.value));
			}
			paragraphs.push(`<p>${content}</p>`);
		}
		return paragraphs.join('\n');
	}

	const cover = book.coverUrl ? await image(book.coverUrl, '', true) : '';
	add('title.xhtml', page(book.title, `${cover}<p>${xml(book.username)}</p><p>${xml(book.description)}</p>`), 'application/xhtml+xml');
	const toc: string[] = [];
	const sources = [];
	const volumeIds = new Set(volumes.map(volume => volume.id));
	for (const volume of [...volumes, null]) {
		const links = [];
		for (const entry of chapters) {
			if (volume ? entry.volumeId !== volume.id : entry.volumeId && volumeIds.has(entry.volumeId)) continue;
			const context = await fetchChapter(entry.id, signal);
			const chapter = context.chapter;
			if (context.book.id !== book.id || chapter.id !== entry.id || (!options.drafts && chapter.draft)) {
				throw new Error('Chapter changed during EPUB export');
			}
			const name = 'chapter' + spine.length;
			const body = await render(chapter.body);
			const afterword = chapter.afterword ? '<hr/>' + await render(chapter.afterword) : '';
			add(name + '.xhtml', page(chapter.title, body + afterword), 'application/xhtml+xml');
			links.push(`<li><a href="${name}.xhtml">${xml(chapter.title)}</a></li>`);
			if (options.source) {
				const source = name + '.mfm';
				const after = chapter.afterword ? name + '-afterword.mfm' : null;
				files['META-INF/miuno/' + source] = strToU8(chapter.body);
				if (after) files['META-INF/miuno/' + after] = strToU8(chapter.afterword);
				sources.push({ id: entry.id, title: chapter.title, volume: volume?.title ?? null, volumeId: volume?.id ?? null, draft: chapter.draft, source, afterword: after });
			}
		}
		if (links.length) toc.push(volume ? `<li><span>${xml(volume.title)}</span><ol>${links.join('')}</ol></li>` : links.join(''));
	}
	if (options.source) {
		files['META-INF/miuno/book.json'] = strToU8(JSON.stringify({
			title: book.title, author: book.username, description: book.description, chapters: sources,
		}));
	}
	add('nav.xhtml', page(book.title, `<nav epub:type="toc"><ol>${toc.join('')}</ol></nav>`), 'application/xhtml+xml', 'nav');
	files['EPUB/book.opf'] = strToU8(`<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid">
<metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
<dc:identifier id="uid">${xml(window.location.origin + bookPath(book.id))}</dc:identifier>
<dc:title>${xml(book.title)}</dc:title><dc:creator>${xml(book.username)}</dc:creator>
<dc:language>und</dc:language><dc:description>${xml(book.description)}</dc:description>
<meta property="dcterms:modified">${new Date().toISOString().slice(0, 19)}Z</meta></metadata>
<manifest>${manifest.join('')}</manifest><spine>${spine.join('')}</spine></package>`);
	signal.throwIfAborted();
	const data = zipSync({ ...files, mimetype: [files.mimetype, { level: 0 }] });
	return { blob: new Blob([data.slice()], { type: 'application/epub+zip' }), missingImages };
}
