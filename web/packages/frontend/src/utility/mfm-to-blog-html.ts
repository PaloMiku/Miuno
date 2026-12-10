/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Minimal MFM -> HTML conversion for blog post bodies.
// The blog API stores sanitized HTML, while the composer edits MFM text.
// Only the constructs needed for long-form writing are converted; anything
// else degrades to its plain text.

import * as mfm from 'mfm-js';
import type { MfmNode } from 'mfm-js';

function escapeHtml(s: string): string {
	return s
		.replace(/&/g, '&amp;')
		.replace(/</g, '&lt;')
		.replace(/>/g, '&gt;')
		.replace(/"/g, '&quot;');
}

function safeUrl(u: string): string | null {
	try {
		const parsed = new URL(u);
		if (parsed.protocol === 'http:' || parsed.protocol === 'https:') {
			return u;
		}
	} catch {
		// not an absolute URL
	}
	return null;
}

function renderText(text: string): string {
	return escapeHtml(text).replace(/\n/g, '<br>');
}

function renderInlineNode(node: MfmNode): string {
	switch (node.type) {
		case 'text':
			return renderText(node.props.text);
		case 'plain':
			return renderInline(node.children);
		case 'bold':
			return `<strong>${renderInline(node.children)}</strong>`;
		case 'italic':
			return `<em>${renderInline(node.children)}</em>`;
		case 'strike':
			return `<s>${renderInline(node.children)}</s>`;
		case 'small':
			return `<small>${renderInline(node.children)}</small>`;
		case 'inlineCode':
			return `<code>${escapeHtml(node.props.code)}</code>`;
		case 'mathInline':
			return `<code>${escapeHtml(node.props.formula)}</code>`;
		case 'link': {
			const inner = renderInline(node.children);
			const url = safeUrl(node.props.url);
			if (!url) return inner !== '' ? inner : escapeHtml(node.props.url);
			return `<a href="${escapeHtml(url)}">${inner !== '' ? inner : escapeHtml(node.props.url)}</a>`;
		}
		case 'url': {
			const url = safeUrl(node.props.url);
			return url ? `<a href="${escapeHtml(url)}">${escapeHtml(node.props.url)}</a>` : escapeHtml(node.props.url);
		}
		case 'mention':
			return escapeHtml(`@${node.props.acct}`);
		case 'hashtag':
			return escapeHtml(`#${node.props.hashtag}`);
		case 'emojiCode':
			return escapeHtml(`:${node.props.name}:`);
		case 'unicodeEmoji':
			return escapeHtml(node.props.emoji);
		case 'fn':
		case 'center':
			return renderInline(node.children);
		case 'quote':
			return `<blockquote>${renderInline(node.children)}</blockquote>`;
		case 'blockCode':
			return `<pre><code>${escapeHtml(node.props.code)}</code></pre>`;
		case 'mathBlock':
			return `<pre><code>${escapeHtml(node.props.formula)}</code></pre>`;
		case 'search':
			return escapeHtml(node.props.content);
		default:
			return '';
	}
}

function renderInline(nodes: MfmNode[]): string {
	return nodes.map(renderInlineNode).join('');
}

export function mfmToBlogHtml(text: string): string {
	const nodes = mfm.parse(text);
	const out: string[] = [];
	let buffer = '';

	const flush = (): void => {
		if (buffer.trim() !== '') {
			out.push(`<p>${buffer}</p>`);
		}
		buffer = '';
	};

	for (const node of nodes) {
		switch (node.type) {
			case 'text': {
				const parts = node.props.text.split(/\n{2,}/);
				parts.forEach((part, i) => {
					if (i > 0) flush();
					buffer += renderText(part);
				});
				break;
			}
			case 'blockCode':
				flush();
				out.push(`<pre><code>${escapeHtml(node.props.code)}</code></pre>`);
				break;
			case 'mathBlock':
				flush();
				out.push(`<pre><code>${escapeHtml(node.props.formula)}</code></pre>`);
				break;
			case 'quote':
				flush();
				out.push(`<blockquote>${renderInline(node.children)}</blockquote>`);
				break;
			case 'center':
				flush();
				out.push(`<p>${renderInline(node.children)}</p>`);
				break;
			case 'search':
				flush();
				out.push(`<p>${escapeHtml(node.props.content)}</p>`);
				break;
			default:
				buffer += renderInlineNode(node);
		}
	}
	flush();
	return out.join('\n');
}

export function extractBlogTags(text: string): string[] {
	const tags = mfm.parse(text)
		.map(x => x.type === 'hashtag' ? x.props.hashtag : null)
		.filter((x): x is string => x != null && x.length <= 32);
	return [...new Set(tags)].slice(0, 10);
}

// Best-effort inverse of mfmToBlogHtml for re-editing an existing post.
// Formatting that has no MFM representation (for example headings written
// as HTML) degrades to plain text.
export function blogHtmlToMfmText(html: string): string {
	const doc = new DOMParser().parseFromString(html, 'text/html');

	function render(node: Node): string {
		if (node.nodeType === Node.TEXT_NODE) {
			return node.textContent ?? '';
		}
		if (node.nodeType !== Node.ELEMENT_NODE) {
			return '';
		}
		const el = node as HTMLElement;
		const children = (): string => Array.from(el.childNodes).map(render).join('');
		switch (el.tagName) {
			case 'BR':
				return '\n';
			case 'P':
			case 'DIV':
				return `${children()}\n\n`;
			case 'STRONG':
			case 'B':
				return `**${children()}**`;
			case 'EM':
			case 'I':
				return `*${children()}*`;
			case 'S':
			case 'STRIKE':
			case 'DEL':
				return `~~${children()}~~`;
			case 'CODE':
				return `\`${el.textContent ?? ''}\``;
			case 'PRE':
				return `\n\n\`\`\`\n${el.textContent ?? ''}\n\`\`\`\n\n`;
			case 'A': {
				const href = el.getAttribute('href') ?? '';
				const inner = children();
				if (href === '' || href === inner) return inner !== '' ? inner : href;
				return `[${inner}](${href})`;
			}
			case 'IMG':
				return `![${el.getAttribute('alt') ?? ''}](${el.getAttribute('src') ?? ''})`;
			case 'BLOCKQUOTE': {
				const inner = children().trim();
				return `\n\n${inner.split('\n').map(line => `> ${line}`).join('\n')}\n\n`;
			}
			case 'LI':
				return `- ${children().trim()}\n`;
			case 'H1':
			case 'H2':
			case 'H3':
			case 'H4':
			case 'H5':
			case 'H6':
				return `\n\n${'#'.repeat(Number(el.tagName[1]))} ${children().trim()}\n\n`;
			default:
				return children();
		}
	}

	return Array.from(doc.body.childNodes)
		.map(render)
		.join('')
		.replace(/\n{3,}/g, '\n\n')
		.trim();
}
