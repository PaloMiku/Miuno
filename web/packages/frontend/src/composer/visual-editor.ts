/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { h, render } from 'vue';
import { Schema } from 'prosemirror-model';
import { EditorState, TextSelection } from 'prosemirror-state';
import { EditorView, Decoration, DecorationSet } from 'prosemirror-view';
import { novelTextColorClass, segmentTextColoring } from '@@/js/novel-text-coloring.js';
import { body } from './mfm-source.js';
import type { AppContext } from 'vue';
import type { Node } from 'prosemirror-model';
import type { TextRange } from './text.js';
import type { Part } from './mfm-source.js';
import { parseNovelRichText } from '@/pages/novels/rich-text.js';
import MkMfm from '@/components/global/MkMfm.js';

const graphemes = new Intl.Segmenter(undefined, { granularity: 'grapheme' });

const schema = new Schema({
	nodes: {
		doc: { content: 'inline*', whitespace: 'pre' },
		text: { group: 'inline' },
		span: {
			inline: true, group: 'inline', content: 'inline*', whitespace: 'pre',
			attrs: { kind: {}, open: {}, close: {} },
			toDOM: node => ['span', { 'data-format': node.attrs.kind }, 0],
		},
		emoji: {
			inline: true, group: 'inline', atom: true,
			attrs: { source: {} },
			toDOM: node => ['span', node.attrs.source],
		},
		image: {
			inline: true, group: 'inline', atom: true,
			attrs: { source: {}, alt: {}, url: {} },
			toDOM: node => ['img', { src: node.attrs.url, alt: node.attrs.alt, 'data-source': node.attrs.source, contenteditable: 'false' }],
		},
	},
});

function richInline(value: string): Node[] {
	const nodes: Node[] = [];
	for (const fragment of parseNovelRichText(value)) {
		if (fragment.type === 'text') {
			if (fragment.value) nodes.push(schema.text(fragment.value));
		} else {
			nodes.push(schema.node('image', { source: fragment.source, alt: fragment.alt, url: fragment.url }));
		}
	}
	return nodes;
}

function documentFor(text: string, parts: Part[]) {
	function content(range: TextRange, children: Part[]): Node[] {
		const nodes: Node[] = [];
		let offset = range.start;

		function gap(end: number) {
			if (end > offset) nodes.push(...richInline(text.slice(offset, end)));
		}

		for (const p of children) {
			gap(p.start);
			if (p.kind === 'emojiCode') {
				nodes.push(schema.node('emoji', { source: text.slice(p.start, p.end) }));
			} else if (p.kind === 'raw') {
				nodes.push(schema.node('span', { kind: 'raw', open: '', close: '' }, richInline(text.slice(p.start, p.end))));
			} else {
				nodes.push(schema.node('span', { kind: p.kind, open: p.open, close: p.close }, content(body(p), p.children)));
			}
			offset = p.end;
		}
		gap(range.end);
		return nodes;
	}

	return schema.node('doc', null, content({ start: 0, end: text.length }, parts));
}

// A structural boundary occupies one ProseMirror position but may contain
// several MFM characters. Keep UTF-16 offsets for the textarea and DOM.
function indexDocument(doc: Node) {
	let text = '';
	const offsets = [0];

	function append(value: string) {
		text += value;
		offsets.push(text.length);
	}

	function visit(node: Node) {
		if (node.isText) {
			for (let i = 1; i <= node.nodeSize; i++) offsets.push(text.length + i);
			text += node.text;
		} else if (node.type.name === 'emoji' || node.type.name === 'image') {
			append(node.attrs.source);
		} else {
			append(node.attrs.open);
			node.forEach(visit);
			append(node.attrs.close);
		}
	}

	doc.forEach(visit);

	function position(offset: number) {
		const i = offsets.findIndex(n => n >= offset);
		if (i < 0) return offsets.length - 1;
		return i > 0 && offsets[i] - offset > offset - offsets[i - 1] ? i - 1 : i;
	}

	return { text, offsets, position };
}

// Browsers put the caret on either side of an inline element interchangeably.
// At that boundary ProseMirror's default Backspace deletes the entire node.
function deleteAtBoundary(view: EditorView, backward: boolean) {
	const { selection, doc, tr } = view.state;
	// Drop one paragraph separator with an isolated image, keeping the
	// separator between the surrounding paragraphs and any extra blank lines.
	const startPos = selection.from - (selection.empty && backward ? 1 : 0);
	if (startPos >= 0 && selection.to - selection.from <= 1 && doc.nodeAt(startPos)?.type.name === 'image') {
		const endPos = startPos + 1;
		const before = doc.resolve(startPos).nodeBefore?.text?.endsWith('\n\n');
		const after = doc.resolve(endPos).nodeAfter?.text?.startsWith('\n\n');
		const removeAfter = after && (before || startPos === 0);
		const removeBefore = before && endPos === doc.content.size;
		view.dispatch(tr.delete(removeBefore ? startPos - 2 : startPos, removeAfter ? endPos + 2 : endPos).scrollIntoView());
		return true;
	}
	if (!selection.empty) return false;
	let pos = selection.from;
	let parent = doc.resolve(pos);
	const adjacent = () => backward ? parent.nodeBefore : parent.nodeAfter;
	if (adjacent()?.isText) return false;
	const direction = backward ? -1 : 1;
	while (!adjacent() && parent.depth > 0) {
		pos += direction;
		parent = doc.resolve(pos);
	}
	let node = adjacent();
	if (!node) return false;
	while (!node.isLeaf && node.content.size) {
		pos += direction;
		parent = doc.resolve(pos);
		node = adjacent();
		if (!node) return false;
	}
	const segment = node.text ? graphemes.segment(node.text).containing(backward ? node.text.length - 1 : 0) : null;
	const size = segment?.segment.length ?? node.nodeSize;
	const start = backward ? pos - size : pos;
	if (parent.depth && parent.parent.content.size === size && parent.parent.attrs.open) {
		tr.delete(parent.before(), parent.after());
	} else {
		tr.delete(start, start + size);
	}
	view.dispatch(tr.scrollIntoView());
	return true;
}

export function mountVisualEditor(host: HTMLElement, context: AppContext, options: {
	read: () => { text: string; parts: Part[] };
	change: (text: string, range: TextRange) => void;
	select: (range: TextRange) => void;
	locked: () => boolean;
	enter: () => void;
	editingPanel: () => boolean;
	keydown: (event: KeyboardEvent) => void;
	textColoring?: () => boolean;
}) {
	const initial = options.read();
	const doc = documentFor(initial.text, initial.parts);
	let index = indexDocument(doc);
	let visible = true;
	let focused = false;

	const effects = new IntersectionObserver(entries => {
		for (const entry of entries) {
			entry.target.classList.toggle('mfm-offscreen', !entry.isIntersecting);
		}
	});

	function preview(source: string) {
		const el = window.document.createElement('span');
		el.contentEditable = 'false';
		el.className = 'mfm-example';
		const vnode = h(MkMfm, { text: source });
		vnode.appContext = context;
		render(vnode, el);
		effects.observe(el);
		return el;
	}

	function release(node: globalThis.Node) {
		const element = node as HTMLElement;
		effects.unobserve(element);
		render(null, element);
	}

	function decorations(state: EditorState) {
		const list: Decoration[] = [];
		const { from, to } = state.selection;
		const colorText = options.textColoring?.() ?? false;
		if (colorText) {
			state.doc.descendants((node, pos, parent) => {
				if (!node.isText || node.text == null) return;
				if (parent?.type.name === 'span' && parent.attrs.kind === 'fn') return;
				for (const segment of segmentTextColoring(node.text)) {
					if (segment.category != null) {
						list.push(Decoration.inline(pos + segment.start, pos + segment.end, {
							class: novelTextColorClass(segment.category),
						}));
					}
				}
			});
		}
		state.doc.descendants((node, pos) => {
			if (node.attrs.kind !== 'fn') return;
			const end = pos + node.nodeSize;
			const active = (focused || options.editingPanel()) && from < end && to > pos;
			list.push(Decoration.node(pos, end, { class: active ? 'mfm-active' : 'mfm-playing' }));
			if (!active && visible && !window.document.hidden) {
				const source = index.text.slice(index.offsets[pos], index.offsets[end]);
				list.push(Decoration.widget(pos, () => preview(source), {
					key: source,
					destroy: release,
				}));
				return false;
			}
			return;
		});
		return DecorationSet.create(state.doc, list);
	}

	function rangeOf(state: EditorState) {
		return { start: index.offsets[state.selection.from], end: index.offsets[state.selection.to] };
	}

	const view: EditorView = new EditorView(host, {
		state: EditorState.create({ doc }),
		editable: () => !options.locked(),
		attributes: { role: 'textbox', 'aria-multiline': 'true', 'data-testid': 'post-form-text' },
		decorations,
		nodeViews: {
			emoji(node) {
				const dom = preview(node.attrs.source);
				return { dom, destroy: () => release(dom), ignoreMutation: () => true };
			},
		},
		handleDOMEvents: {
			focus() { focused = true; view.updateState(view.state); },
			blur() { focused = false; view.updateState(view.state); },
			mousedown(_, event) {
				const target = (event.target as HTMLElement).closest('.mfm-example');
				if (!target?.classList.contains('ProseMirror-widget') || !target.nextElementSibling?.classList.contains('mfm-playing')) return false;
				event.preventDefault();
				const pos = view.posAtDOM(target.nextElementSibling, 0);
				view.focus();
				view.dispatch(view.state.tr.setSelection(TextSelection.create(view.state.doc, pos)));
				return true;
			},
		},
		handleKeyDown(_, event) {
			options.keydown(event);
			if (event.defaultPrevented || options.locked()) return true;
			if (!event.isComposing && (event.key === 'Backspace' || event.key === 'Delete')) {
				return deleteAtBoundary(view, event.key === 'Backspace');
			}
			if (event.key !== 'Enter' || event.isComposing || options.locked() || event.ctrlKey || event.metaKey) return false;
			options.enter();
			return true;
		},
		clipboardTextSerializer: slice => indexDocument(schema.node('doc', null, slice.content)).text,
		dispatchTransaction(tr) {
			const state = view.state.apply(tr);
			if (tr.docChanged) index = indexDocument(state.doc);
			view.updateState(state);
			if (tr.docChanged) options.change(index.text, rangeOf(state));
			else if (tr.selectionSet) options.select(rangeOf(state));
		},
	});
	const observer = new IntersectionObserver(([entry]) => {
		visible = entry.isIntersecting;
		view.updateState(view.state);
	});
	observer.observe(host);

	function refresh() {
		view.updateState(view.state);
	}

	window.document.addEventListener('visibilitychange', refresh);

	function sync(range: TextRange) {
		if (view.composing) return;
		const current = options.read();
		const next = documentFor(current.text, current.parts);
		const tr = view.state.tr;
		if (!next.eq(view.state.doc)) {
			// Reuse unchanged siblings so unrelated effects and DOM selections survive.
			const previous = view.state.doc;
			let left = 0;
			let right = 0;
			let start = 0;
			let tail = 0;
			const count = Math.min(previous.childCount, next.childCount);
			while (left < count && previous.child(left).eq(next.child(left))) {
				start += next.child(left++).nodeSize;
			}
			while (left + right < count && previous.child(previous.childCount - right - 1).eq(next.child(next.childCount - right - 1))) {
				tail += next.child(next.childCount - ++right).nodeSize;
			}
			tr.replaceWith(start, previous.content.size - tail, next.content.cut(start, next.content.size - tail));
			index = indexDocument(next);
		}
		tr.setSelection(TextSelection.create(tr.doc, index.position(range.start), index.position(range.end)));
		view.updateState(view.state.apply(tr));
		// Source offsets inside an atom or a hidden delimiter have no DOM caret.
		options.select(rangeOf(view.state));
	}

	return {
		view, sync,
		deleteAtBoundary: (backward: boolean) => deleteAtBoundary(view, backward),
		atBoundary() {
			const { $from, empty } = view.state.selection;
			return empty && ($from.nodeAfter?.type.name === 'span' || $from.nodeBefore?.type.name === 'span' || $from.nodeAfter?.type.name === 'image' || $from.nodeBefore?.type.name === 'image');
		},
		flush: () => options.change(index.text, rangeOf(view.state)),
		destroy() {
			observer.disconnect();
			effects.disconnect();
			window.document.removeEventListener('visibilitychange', refresh);
			view.destroy();
		},
	};
}
