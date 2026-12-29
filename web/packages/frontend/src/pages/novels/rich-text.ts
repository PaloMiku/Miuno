/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

export type NovelRichFragment =
	| { type: 'text'; value: string; }
	| { type: 'image'; alt: string; url: string; source: string; };

const IMAGE_PATTERN = /!\[([^\]]*)\]\(([^)\s]+)\)/g;

export function parseNovelRichText(text: string): NovelRichFragment[] {
	const fragments: NovelRichFragment[] = [];
	let last = 0;
	IMAGE_PATTERN.lastIndex = 0;
	let match: RegExpExecArray | null;
	while ((match = IMAGE_PATTERN.exec(text)) !== null) {
		if (match.index > last) fragments.push({ type: 'text', value: text.slice(last, match.index) });
		fragments.push({ type: 'image', alt: match[1], url: match[2], source: match[0] });
		last = match.index + match[0].length;
	}
	if (last < text.length) fragments.push({ type: 'text', value: text.slice(last) });
	return fragments.length ? fragments : [{ type: 'text', value: '' }];
}

export function splitNovelParagraphs(body: string): string[] {
	if (body === '') return [];
	return body.split(/\r?\n\s*\r?\n/).map(paragraph => paragraph.trim()).filter(paragraph => paragraph !== '');
}
