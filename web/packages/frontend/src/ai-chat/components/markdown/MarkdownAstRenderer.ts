/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { defineComponent, Fragment, h, watch } from 'vue';
import { findCustomEmoji } from '@/custom-emojis.js';
import CitationLink from '../search/CitationLink.vue';
import CodeBlock from './CodeBlock.vue';
import ImageAsLink from './ImageAsLink.vue';
import Link from './Link.vue';
import MathFormula from './MathFormula.vue';
import type { PropType, VNode } from 'vue';
import type {
	BlockContent,
	DefinitionContent,
	List as ListNode,
	PhrasingContent,
	Root,
	Table as TableNode,
} from 'mdast';

const renderHtml = (value: string): VNode =>
	/^<br\s*\/?>$/i.test(value)
		? h('br')
		: h('span', { class: 'ds-markdown-html' }, value);

const renderList = (
	node: ListNode,
	loading: boolean,
	onToAssistant?: (message: string) => void,
): VNode =>
	h(
		node.ordered ? 'ol' : 'ul',
		{ start: node.ordered ? node.start || undefined : undefined },
		node.children.map((child, index) => {
			const checked = child.checked;
			const isTaskItem = typeof checked === 'boolean';
			return h(
				'li',
				{ key: index, class: isTaskItem ? 'ds-markdown-task-list-item' : undefined },
				[
					isTaskItem
						? h('span', { class: 'ds-markdown-task-checkbox' }, checked ? '☑  ' : '□  ')
						: null,
					...renderBlockContentOrDefinitionContent(child.children, loading, onToAssistant),
				],
			);
		}),
	);

const renderTable = (node: TableNode): VNode => {
	const columnCount = node.children[0]?.children.length ?? 0;
	return h('div', { class: 'markdown-table-wrapper' }, [
		h('table', [
			node.children[0]
				? h(
					'thead',
					h(
						'tr',
						node.children[0].children.map((cell, cellIndex) =>
							h('th', { key: cellIndex }, renderPhrasingContent(cell.children)),
						),
					),
				)
				: null,
			node.children[1]
				? h(
					'tbody',
					node.children.slice(1).map((row, rowIndex) => {
						const curColumnCount = row.children.length || 0;
						return h('tr', { key: rowIndex }, [
							...row.children.map((cell, cellIndex) =>
								h('td', { key: cellIndex }, renderPhrasingContent(cell.children)),
							),
							...Array.from({ length: columnCount - curColumnCount }, (_, idx) =>
								h('td', { key: `ptd_${idx}` }),
							),
						]);
					}),
				)
				: null,
		]),
	]);
};

const CUSTOM_EMOJI_PATTERN = /:([a-zA-Z0-9_+-]+):/g;

const renderTextLine = (line: string, keyPrefix: string): Array<VNode | string> => {
	if (!line.includes(':')) {
		return [line];
	}
	const result: Array<VNode | string> = [];
	let cursor = 0;
	for (const match of line.matchAll(CUSTOM_EMOJI_PATTERN)) {
		const name = match[1];
		const emoji = name ? findCustomEmoji(name) : null;
		const start = match.index ?? 0;
		if (!name || !emoji) {
			continue;
		}
		if (start > cursor) {
			result.push(line.slice(cursor, start));
		}
		result.push(
			h('img', {
				key: `${keyPrefix}-${start}`,
				class: 'ds-markdown-custom-emoji',
				src: emoji.url,
				alt: `:${name}:`,
				title: `:${name}:`,
				loading: 'lazy',
				decoding: 'async',
			}),
		);
		cursor = start + match[0].length;
	}
	if (cursor === 0) {
		return [line];
	}
	if (cursor < line.length) {
		result.push(line.slice(cursor));
	}
	return result;
};

const renderTextContent = (children: string): Array<VNode | string> => {
	const result: Array<VNode | string> = [];
	children.split(/\r?\n/).forEach((line, index) => {
		result.push(
			h('span', { key: index + 's' }, renderTextLine(line, String(index))),
			h('br', { key: index + 'br' }),
		);
	});
	result.pop();
	return result;
};

const renderPhrasingItem = (node: PhrasingContent): VNode | null => {
	switch (node.type) {
		case 'inlineMath':
			return h(MathFormula, { value: node.value, inline: true });
		case 'break':
			return h('br');
		case 'emphasis':
			return h('em', renderPhrasingContent(node.children));
		case 'image':
			return h(ImageAsLink, { node });
		case 'html':
			return renderHtml(node.value);
		case 'inlineCode':
			return h('code', node.value);
		case 'link':
			return h(Link, { node }, () => renderPhrasingContent(node.children));
		case 'strong':
			return h('strong', renderPhrasingContent(node.children));
		case 'text':
			return h(Fragment, renderTextContent(node.value));
		case 'citation':
			return h(CitationLink, { source: (node as unknown as { source: import('../../services/chat/view.js').Source }).source });
		default:
			// 删除线、脚注、引用式链接已在解析时换成文本
			return null;
	}
};

const renderPhrasingContent = (nodes: PhrasingContent[]): Array<VNode | null> =>
	nodes.map((node) => renderPhrasingItem(node));

const renderBlockContentOrDefinitionContent = (
	nodes: Array<BlockContent | DefinitionContent>,
	loading: boolean,
	onToAssistant?: (message: string) => void,
): Array<VNode | null> =>
	nodes.map((node) => {
		switch (node.type) {
			case 'math':
				return h(MathFormula, { value: node.value, inline: false });
			case 'thematicBreak':
				return h('hr');
			case 'blockquote':
				return h('blockquote', renderBlockContentOrDefinitionContent(node.children, loading, onToAssistant));
			case 'html':
				return renderHtml(node.value);
			case 'heading':
				return node.children.length === 0
					? null
					: h(`h${node.depth}`, renderPhrasingContent(node.children));
			case 'paragraph':
				return h('p', { class: 'ds-markdown-paragraph' }, renderPhrasingContent(node.children));
			case 'code':
				return h(CodeBlock, {
					code: node.value,
					infostring: node.lang || 'text',
					loading,
					onToAssistant,
				});
			case 'table':
				return renderTable(node);
			case 'list':
				return renderList(node, loading, onToAssistant);
			default:
				// 脚注与定义已在解析时换成段落
				return null;
		}
	});

export default defineComponent({
	name: 'MarkdownAstRenderer',
	props: {
		ast: { type: Object as PropType<Root>, required: true },
		className: { type: String, default: undefined },
		loading: { type: Boolean, default: false },
		onUpdate: { type: Function as PropType<() => void>, required: true },
		onToAssistant: { type: Function as PropType<(message: string) => void>, default: undefined },
	},
	setup(props) {
		watch(
			() => props.ast.children,
			() => props.onUpdate(),
			{ flush: 'post', immediate: true },
		);
		return () =>
			h('div', { class: ['ds-markdown', props.className] }, [
				...renderBlockContentOrDefinitionContent(
					props.ast.children as Array<BlockContent | DefinitionContent>,
					props.loading,
					props.onToAssistant,
				),
			]);
	},
});
