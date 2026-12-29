/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { fromMarkdown } from 'mdast-util-from-markdown';
import { gfmFromMarkdown } from 'mdast-util-gfm';
import { mathFromMarkdown } from 'mdast-util-math';
import { gfm } from 'micromark-extension-gfm';
import { math } from 'micromark-extension-llm-math';
import type { Code, Heading, List, ListItem, PhrasingContent, Root, RootContent, Table } from 'mdast';

type LinkDefinitions = ReadonlyMap<string, string>;

function escapeLinkDestination(url: string): string {
	return url.replaceAll(' ', '%20').replaceAll('(', '%28').replaceAll(')', '%29');
}

function stripHtmlTags(value: string): string {
	let result = '';
	let i = 0;
	while (i < value.length) {
		if (value.startsWith('<!--', i)) {
			const end = value.indexOf('-->', i + 4);
			if (end === -1) break;
			i = end + 3;
			continue;
		}
		if (value[i] === '<') {
			let j = i + 1;
			if (value[j] === '/') j++;
			if (j < value.length && /[A-Za-z]/.test(value[j])) {
				let quote: string | null = null;
				while (j < value.length) {
					const ch = value[j];
					if (quote != null) {
						if (ch === quote) quote = null;
					} else if (ch === '"' || ch === "'") {
						quote = ch;
					} else if (ch === '>') {
						break;
					}
					j++;
				}
				if (j < value.length) {
					i = j + 1;
					continue;
				}
			}
			result += '&lt;';
			i++;
			continue;
		}
		result += value[i];
		i++;
	}
	return result;
}

function renderInlineCode(value: string): string {
	const fence = '`'.repeat(Math.max(1, ...(value.match(/`+/g) ?? []).map(s => s.length + 1)));
	const pad = value.startsWith('`') || value.endsWith('`') || (value.startsWith(' ') && value.endsWith(' ') && value.trim() !== '') ? ' ' : '';
	return fence + pad + value + pad + fence;
}

function renderLink(label: string, url: string): string {
	const text = label.trim() || url;
	return `[${text}](${escapeLinkDestination(url)})`;
}

function renderImage(alt: string, url: string): string {
	return `![${alt.replaceAll(']', '\\]').replaceAll('\n', ' ')}](${escapeLinkDestination(url)})`;
}

function renderInline(nodes: PhrasingContent[], links: LinkDefinitions): string {
	return nodes.map(node => {
		switch (node.type) {
			case 'text':
				return node.value;
			case 'emphasis':
				return `*${renderInline(node.children, links)}*`;
			case 'strong':
				return `**${renderInline(node.children, links)}**`;
			case 'delete':
				return `~~${renderInline(node.children, links)}~~`;
			case 'inlineCode':
				return renderInlineCode(node.value);
			case 'break':
				return '\n';
			case 'link':
				return renderLink(renderInline(node.children, links), node.url);
			case 'image':
				return renderImage(node.alt ?? '', node.url);
			case 'imageReference': {
				const url = links.get(node.identifier);
				return url == null ? (node.alt ?? node.identifier) : renderImage(node.alt ?? '', url);
			}
			case 'linkReference': {
				const label = renderInline(node.children, links);
				const url = links.get(node.identifier);
				return url == null ? label : renderLink(label, url);
			}
			case 'footnoteReference':
				return `[${node.identifier}]`;
			case 'html':
				return stripHtmlTags(node.value);
			case 'inlineMath':
				return node.value.trim() === '' ? '' : `$$${node.value}$$`;
			default:
				return 'value' in node && typeof node.value === 'string' ? node.value : '';
		}
	}).join('');
}

function renderCode(node: Code): string {
	const fence = '`'.repeat(Math.max(3, ...(node.value.match(/`+/g) ?? []).map(s => s.length + 1)));
	const value = node.value.replace(/\n$/, '');
	return `${fence}${node.lang ?? ''}\n${value}\n${fence}`;
}

function renderHeading(node: Heading, links: LinkDefinitions): string {
	const text = renderInline(node.children, links).trim();
	return text === '' ? '' : `**${text}**`;
}

function renderListItem(item: ListItem, links: LinkDefinitions): string {
	return item.children.map(child => {
		switch (child.type) {
			case 'paragraph':
				return renderInline(child.children, links);
			case 'list':
				return renderList(child, links);
			default:
				return renderBlock(child, links);
		}
	}).filter(Boolean).join('\n');
}

function renderList(node: List, links: LinkDefinitions): string {
	let index = node.start ?? 1;
	return node.children.map(item => {
		const marker = node.ordered ? `${index++}. ` : '• ';
		const checkbox = item.checked == null ? '' : item.checked ? '[x] ' : '[ ] ';
		const lines = renderListItem(item, links).split('\n');
		return marker + checkbox + (lines[0] ?? '') + lines.slice(1).map(line => `\n${' '.repeat(marker.length + checkbox.length)}${line}`).join('');
	}).join('\n');
}

function renderTable(node: Table, links: LinkDefinitions): string {
	return node.children.map(row => row.children
		.map(cell => renderInline(cell.children, links).replaceAll('\n', ' ').trim())
		.join(' ｜ '))
		.join('\n');
}

function renderBlock(node: RootContent, links: LinkDefinitions): string {
	switch (node.type) {
		case 'paragraph':
			return renderInline(node.children, links);
		case 'heading':
			return renderHeading(node, links);
		case 'blockquote': {
			const lines = node.children.map(child => renderBlock(child, links)).filter(Boolean).join('\n\n').split('\n');
			return lines.map(line => line === '' ? '>' : `> ${line}`).join('\n');
		}
		case 'list':
			return renderList(node, links);
		case 'code':
			return renderCode(node);
		case 'thematicBreak':
			return '———';
		case 'table':
			return renderTable(node, links);
		case 'html':
			return stripHtmlTags(node.value).trim();
		case 'math':
			return node.value.trim() === '' ? '' : `$$\n${node.value}\n$$`;
		case 'footnoteDefinition': {
			const content = node.children.map(child => renderBlock(child, links)).filter(Boolean).join('\n\n');
			return content === '' ? '' : `[${node.identifier}] ${content}`;
		}
		case 'definition':
			return '';
		default:
			return 'value' in node && typeof node.value === 'string' ? node.value : '';
	}
}

/**
 * Convert Markdown (GFM) into the Miuno manuscript / MFM dialect used by the editor.
 */
export function markdownToManuscript(source: string): string {
	const input = source.replace(/\r\n?/g, '\n').replace(/^\uFEFF/, '');
	if (input.trim() === '') return '';

	const tree: Root = fromMarkdown(input, {
		extensions: [
			// Indented lines are common in manuscripts; treat them as paragraphs instead of code blocks.
			{ ...gfm(), disable: { null: ['codeIndented'] } },
			math({ singleDollarTextMath: false }),
		],
		mdastExtensions: [gfmFromMarkdown(), mathFromMarkdown()],
	});

	const links = new Map<string, string>();
	for (const node of tree.children) {
		if (node.type === 'definition') links.set(node.identifier, node.url);
	}

	return tree.children
		.map(node => renderBlock(node, links))
		.filter(block => block.trim() !== '')
		.join('\n\n');
}
