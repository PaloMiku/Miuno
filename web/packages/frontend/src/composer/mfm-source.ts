/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import * as mfm from 'mfm-js';
import { MFM_TAGS, MFM_PARAMS } from '@@/js/const.js';
import type { TextRange } from './text.js';
import { parseNovelRichText } from '@/pages/novels/rich-text.js';

export type Part = TextRange & {
	kind: string;
	open: string;
	close: string;
	children: Part[];
	tag?: string;
	args?: Record<string, string | true>;
};

export function body(part: Part): TextRange {
	return { start: part.start + part.open.length, end: part.end - part.close.length };
}

// Leave image markup in the gaps for the visual editor. MFM otherwise
// consumes the label and URL as a link and leaves the leading ! as text.
export function readParts(source: string): Part[] {
	const parts: Part[] = [];
	let offset = 0;
	for (const fragment of parseNovelRichText(source)) {
		if (fragment.type === 'image') {
			offset += fragment.source.length;
		} else {
			parts.push(...readMfm(fragment.value, offset));
			offset += fragment.value.length;
		}
	}
	return parts;
}

// Match the parser's tree against the original string. Never serialize the AST
// back into the post: aliases and whitespace between blocks are significant.
function readMfm(source: string, base: number): Part[] {
	let pos = 0;

	function take(value: string) {
		if (!source.startsWith(value, pos)) return false;
		pos += value.length;
		return true;
	}

	function read(nodes: mfm.MfmNode[]): Part[] {
		const result: Part[] = [];
		for (const node of nodes) {
			const block = ['center', 'blockCode', 'quote', 'search', 'mathBlock'].includes(node.type);
			if (block) while (take('\n')) { /* preserve separators in the text gap */ }
			const start = pos;
			let kind: string = node.type;
			let open = '';
			let close = '';
			let children: Part[] = [];
			let tag: string | undefined;
			let args: Part['args'];
			switch (node.type) {
				case 'text':
					if (take(node.props.text)) continue;
					if (node.props.text.startsWith('\n') && take(node.props.text.replace(/^\n+/, ''))) continue;
					break;
				case 'unicodeEmoji':
					if (take(node.props.emoji)) continue;
					break;
				case 'bold':
				case 'italic':
				case 'strike': {
					const options = { bold: ['**', '__', '<b>'], italic: ['<i>', '*', '_'], strike: ['~~', '<s>'] };
					open = options[node.type].find(s => source.startsWith(s, pos)) ?? '';
					close = open.startsWith('<') ? open.replaceAll('<', '</') : open;
					break;
				}
				case 'small':
				case 'center':
				case 'plain':
					open = `<${node.type}>`;
					close = `</${node.type}>`;
					if (node.type === 'plain') kind = 'raw';
					if (source.startsWith(open + '\n', pos)) open += '\n';
					break;
				case 'fn': {
					tag = node.props.name;
					args = node.props.args;
					open = source.startsWith('***', pos) ? '***' : source.slice(pos).match(/^\$\[[^\s\]]+ /)?.[0] ?? '';
					close = open === '***' ? open : ']';
					const rawArgs = open.slice(2, -1).split('.').slice(1).join('.');
					if ((rawArgs && rawArgs.split(',').length !== Object.keys(args).length) || !MFM_TAGS.includes(tag) || Object.entries(args).some(([key, value]) =>
						!MFM_PARAMS[tag ?? '']?.includes(key + (value === true ? '' : '=')))) kind = 'raw';
					break;
				}
				case 'link':
					open = node.props.silent ? '?[' : '[';
					close = `](${node.props.url})`;
					break;
				case 'quote': {
					const lines = source.slice(pos).match(/^>[^\n]*(?:\n>[^\n]*)*/)?.[0] ?? '';
					for (const line of lines.split('\n')) {
						const prefix = line.startsWith('> ') ? '> ' : '>';
						const inner = line.slice(prefix.length);
						const offset = pos + prefix.length;
						const nested = inner.startsWith('>') ? [] : readMfm(inner, offset);
						result.push({ kind, start: pos, end: pos + line.length, open: prefix, close: '', children: nested });
						pos += line.length + 1;
					}
					pos--;
					while (take('\n')) { /* block delimiter */ }
					continue;
				}
				case 'inlineCode':
				case 'blockCode':
					open = node.type === 'inlineCode' ? '`' : source.slice(pos).match(/^```[^\n]*\n/)?.[0] ?? '';
					close = node.type === 'inlineCode' ? '`' : '\n```';
					if (!take(open + node.props.code + close)) pos = start;
					break;
				default:
					if (!['mention', 'hashtag', 'emojiCode', 'url'].includes(kind)) kind = 'raw';
					take(mfm.toString(node));
			}
			if ('children' in node && open && take(open)) {
				children = read(node.children ?? []);
				if (!take(close)) {
					if (take('\n' + close)) close = '\n' + close;
					else pos = start;
				}
			}
			if (pos === start) {
				// Ambiguous spelling: retain the remaining source as editable text.
				result.push({ start, end: source.length, kind: 'raw', open: '', close: '', children: [] });
				pos = source.length;
				return result;
			}
			result.push({ start, end: pos, kind, open, close, children, tag, args });
			if (block) while (take('\n')) { /* block delimiter */ }
		}
		return result;
	}

	function shift(p: Part): Part {
		return { ...p, start: p.start + base, end: p.end + base, children: p.children.map(shift) };
	}

	const parts = read(mfm.parse(source));
	return base ? parts.map(shift) : parts;
}

export function ancestors(parts: Part[], range: TextRange): Part[] {
	const part = parts.find(p => p.start <= range.start && range.end <= p.end &&
		(range.start !== range.end || (range.start > p.start && (range.end < p.end || !p.close))));
	return part ? [part, ...ancestors(part.children, range)] : [];
}
