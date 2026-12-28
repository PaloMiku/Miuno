/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

export type NovelTextColorCategory = 'quoted' | 'bracketed' | 'punctuation' | 'symbol' | 'number' | 'latin';

export type NovelTextColorSegment = {
	text: string;
	category: NovelTextColorCategory | null;
	start: number;
	end: number;
};

export const NOVEL_TEXT_COLOR_CLASS_PREFIX = 'miuno-novel-color-';

const QUOTE_PAIRS: Record<string, string> = {
	'"': '"',
	'“': '”',
	'‘': '’',
	'「': '」',
	'『': '』',
	'《': '》',
	'〈': '〉',
	'«': '»',
};

const BRACKET_PAIRS: Record<string, string> = {
	'(': ')',
	'（': '）',
	'[': ']',
	'【': '】',
	'〔': '〕',
	'{': '}',
	'｛': '｝',
};

const PUNCTUATION_RE = /\p{P}/u;
const SYMBOL_RE = /\p{Extended_Pictographic}|\p{S}|\uFE0F|\u20E3/u;
const NUMBER_RE = /\p{N}/u;
const LATIN_RE = /\p{Script=Latin}/u;
const COMBINING_RE = /\p{M}/u;

function closingPair(text: string, index: number, length: number): { closing: string; position: number } | null {
	const char = text.slice(index, index + length);
	const quoteClosing = QUOTE_PAIRS[char];
	const bracketClosing = BRACKET_PAIRS[char];
	const closing = quoteClosing ?? bracketClosing;
	if (closing == null) return null;
	if (char === '"' && /\s/.test(text.slice(index + length, index + length + 1))) return null;
	const position = text.indexOf(closing, index + length);
	if (position === -1) return null;
	const newline = text.indexOf('\n', index + length);
	if (newline !== -1 && newline < position) return null;
	return { closing, position };
}

export function segmentTextColoring(text: string): NovelTextColorSegment[] {
	const segments: NovelTextColorSegment[] = [];
	let plainStart = 0;
	let index = 0;

	const pushPlain = (end: number) => {
		if (end > plainStart) {
			segments.push({ text: text.slice(plainStart, end), category: null, start: plainStart, end });
		}
	};
	const push = (start: number, end: number, category: NovelTextColorCategory | null) => {
		if (end <= start) return;
		segments.push({ text: text.slice(start, end), category, start, end });
	};
	const flushPlain = (at: number) => {
		pushPlain(at);
		plainStart = at;
	};

	while (index < text.length) {
		const codePoint = text.codePointAt(index)!;
		const length = codePoint > 0xFFFF ? 2 : 1;

		const pair = closingPair(text, index, length);
		if (pair != null) {
			flushPlain(index);
			const category: NovelTextColorCategory = QUOTE_PAIRS[text.slice(index, index + length)] != null ? 'quoted' : 'bracketed';
			const end = pair.position + pair.closing.length;
			push(index, end, category);
			index = end;
			plainStart = end;
			continue;
		}

		const char = text.slice(index, index + length);

		if (PUNCTUATION_RE.test(char)) {
			flushPlain(index);
			push(index, index + length, 'punctuation');
			index += length;
			plainStart = index;
			continue;
		}

		if (NUMBER_RE.test(char)) {
			flushPlain(index);
			let end = index + length;
			while (end < text.length) {
				const cp = text.codePointAt(end)!;
				const l = cp > 0xFFFF ? 2 : 1;
				const c = text.slice(end, end + l);
				if (NUMBER_RE.test(c)) {
					end += l;
				} else if ((c === '.' || c === ',' || c === '．' || c === '，') && NUMBER_RE.test(text.slice(end + l, end + l + 1))) {
					end += l + 1;
				} else {
					break;
				}
			}
			push(index, end, 'number');
			index = end;
			plainStart = end;
			continue;
		}

		if (LATIN_RE.test(char)) {
			flushPlain(index);
			let end = index + length;
			while (end < text.length) {
				const cp = text.codePointAt(end)!;
				const l = cp > 0xFFFF ? 2 : 1;
				const c = text.slice(end, end + l);
				if (LATIN_RE.test(c) || COMBINING_RE.test(c)) {
					end += l;
				} else if ((c === "'" || c === '’' || c === '-') && end + l < text.length && LATIN_RE.test(text.slice(end + l, end + l + (text.codePointAt(end + l)! > 0xFFFF ? 2 : 1)))) {
					end += l;
				} else {
					break;
				}
			}
			push(index, end, 'latin');
			index = end;
			plainStart = end;
			continue;
		}

		if (SYMBOL_RE.test(char)) {
			flushPlain(index);
			let end = index + length;
			while (end < text.length) {
				const cp = text.codePointAt(end)!;
				const l = cp > 0xFFFF ? 2 : 1;
				if (!SYMBOL_RE.test(text.slice(end, end + l))) break;
				end += l;
			}
			push(index, end, 'symbol');
			index = end;
			plainStart = end;
			continue;
		}

		index += length;
	}

	pushPlain(text.length);
	return segments;
}

export function novelTextColorClass(category: NovelTextColorCategory): string {
	return NOVEL_TEXT_COLOR_CLASS_PREFIX + category;
}
