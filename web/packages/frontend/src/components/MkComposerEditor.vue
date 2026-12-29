<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div ref="root" :class="[$style.editor, { [$style.longform]: longform, [$style.compact]: compact }]">
	<div :class="[$style.bar, $style.tools, expanded && $style.expanded]">
		<button v-for="(icon, key) in tools" :key="key" type="button" class="_button" :disabled="locked" :title="t[key]" :aria-label="t[key]" :aria-pressed="isActive(key)" @mousedown.prevent @click="command(key, $event.currentTarget)"><i :class="icon"></i></button>
		<button type="button" class="_button" :class="$style.more" :disabled="locked" :aria-expanded="expanded" :aria-label="t.more" @mousedown.prevent @click="expanded = !expanded"><i class="ti ti-dots"></i></button>
	</div>
	<div v-if="layers.length" :class="[$style.bar, $style.layers]">
		<button v-for="part in layers" :key="part.start" type="button" class="_button" :disabled="locked" @mousedown.prevent @click="panel = { kind: 'effects', part }"><i class="ti ti-chevron-right"></i>{{ part.tag }}</button>
		<button type="button" class="_button" :disabled="locked" @mousedown.prevent @click="panel = { kind: 'effects', wrap: layers[0] }"><i class="ti ti-plus"></i>{{ t.outer }}</button>
	</div>
	<div @keydown="!visual && keydown($event)" @keyup="emit('keyup', $event)" @paste.capture="paste" @compositionstart="startComposition" @compositionupdate="emit('compositionupdate', $event)" @compositionend="finishComposition">
		<div v-if="!visual" :class="$style.sourceWrap">
			<div v-if="textColoring" ref="sourceMirror" :class="$style.sourceMirror" aria-hidden="true"><span v-for="segment in coloredSegments" :key="segment.start" :class="segment.category ? novelTextColorClass(segment.category) : undefined">{{ segment.text }}</span><span aria-hidden="true">&#8203;</span></div>
			<textarea ref="source" :class="[$style.input, textColoring && $style.sourceColored]" :value="text" :placeholder="placeholder" :readonly="locked" :aria-invalid="invalid || undefined" data-testid="post-form-text" @scroll="syncSourceScroll" @input="sourceInput" @select="sourceSelection" @keyup="sourceSelection" @click="sourceSelection" @beforeinput.capture="beforeInput"></textarea>
		</div>
		<div v-else ref="host" :class="[$style.input, !text && $style.empty]" :data-placeholder="placeholder" @load.capture="revealCaret" @beforeinput.capture="beforeInput"></div>
	</div>
	<div v-if="maxLength != null" :class="$style.counter" role="status">
		<template v-if="rejectedLength != null">{{ i18n.tsx._dialog.charactersExceeded({ current: rejectedLength, max: maxLength }) }}</template>
		<template v-else>{{ textLength }} / {{ maxLength }}</template>
	</div>
	<MkComposerPanel v-if="panel" :kind="panel.kind" :part="panel.part" :content="selected(panel.part ?? panel.wrap)" @cancel="dismiss" @apply="applyPanel"/>
</div>
</template>

<script lang="ts" setup>
import { computed, defineAsyncComponent, getCurrentInstance, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, useTemplateRef, watch } from 'vue';
import getCaretCoordinates from 'textarea-caret';
import { getScrollContainer, getScrollPosition, getStickyBottom, getStickyTop } from '@@/js/scroll.js';
import { novelTextColorClass, segmentTextColoring } from '@@/js/novel-text-coloring.js';
import type { TextRange } from '@/composer/text.js';
import type { Part } from '@/composer/mfm-source.js';
import type { mountVisualEditor } from '@/composer/visual-editor.js';
import { ancestors, body, readParts } from '@/composer/mfm-source.js';
import { Autocomplete } from '@/utility/autocomplete.js';
import { miLocalStorage } from '@/local-storage.js';
import { i18n } from '@/i18n.js';
import { selectFile } from '@/utility/drive.js';
import { emojiPicker } from '@/utility/emoji-picker.js';

const MkComposerPanel = defineAsyncComponent(() => import('./MkComposerPanel.vue'));
type Mode = 'visual' | 'source';
const props = withDefaults(defineProps<{ modelValue: string; preview: boolean; mode: Mode; placeholder: string; locked: boolean; longform?: boolean; invalid?: boolean; textColoring?: boolean; compact?: boolean; maxLength?: number }>(), { longform: false, invalid: false, textColoring: false, compact: false });
const emit = defineEmits<{
	'update:modelValue': [value: string];
	'update:preview': [value: boolean];
	keydown: [event: KeyboardEvent];
	keyup: [event: KeyboardEvent];
	paste: [event: ClipboardEvent];
	compositionupdate: [event: CompositionEvent];
	compositionend: [event: CompositionEvent];
}>();
const t = i18n.ts._composerEditor;
const visual = computed(() => props.mode === 'visual');
const expanded = ref(false);
const source = useTemplateRef('source');
const sourceMirror = useTemplateRef('sourceMirror');
const host = useTemplateRef('host');
const root = useTemplateRef('root');
const context = getCurrentInstance()!.appContext;
let editor: ReturnType<typeof mountVisualEditor> | undefined;
let autocomplete: Autocomplete | undefined;
let composing = false;
let justComposed = false;
let needsFocus = false;
const text = ref(props.modelValue);
const rejectedLength = ref<number | null>(null);
const textLength = computed(() => Array.from(text.value).length);
const parts = computed(() => readParts(text.value));
const coloredSegments = computed(() => segmentTextColoring(text.value));
const caret = (n: number) => ({ start: n, end: n });
const range = shallowRef<TextRange>(caret(text.value.length));
const path = computed(() => ancestors(parts.value, range.value));
const layers = computed(() => path.value.filter(p => p.kind === 'fn'));
const panel = shallowRef<{ kind: 'effects' | 'link' | 'blockCode'; part?: Part; wrap?: Part }>();
const tools = {
	bold: 'ti ti-bold', italic: 'ti ti-italic', strike: 'ti ti-strikethrough', image: 'ti ti-photo', emoji: 'ti ti-mood-smile', effects: 'ti ti-palette', link: 'ti ti-link',
	inlineCode: 'ti ti-code', blockCode: 'ti ti-source-code', quote: 'ti ti-blockquote', center: 'ti ti-align-center',
};
type Tool = keyof typeof tools | 'clear' | 'undo' | 'redo';
const wrappers = {
	bold: ['**', '**'], italic: ['<i>', '</i>'], strike: ['~~', '~~'], inlineCode: ['`', '`'],
	quote: ['> ', ''], center: ['<center>', '</center>'],
};
type Snapshot = { text: string; range: TextRange; scrollTop?: number };
const past: Snapshot[] = [];
const future: Snapshot[] = [];
const pending = ref(new Set<keyof typeof wrappers>());
let lastTyped = 0;

function snapshot() {
	return { text: text.value, range: range.value, scrollTop: props.longform ? getScrollPosition(root.value) : undefined };
}

function focus() {
	if (editor) editor.view.focus();
	else if (source.value) source.value.focus();
	else needsFocus = true;
}

let revealFrame = 0;

function revealCaret() {
	if (!props.longform || revealFrame) return;
	revealFrame = window.requestAnimationFrame(() => {
		revealFrame = 0;
		const el = source.value ?? editor?.view.dom;
		if (!el || window.document.activeElement !== el || composing || !root.value) return;
		const container = getScrollContainer(root.value);
		const bounds = container?.getBoundingClientRect();
		const viewport = window.visualViewport;
		const top = Math.max(bounds?.top ?? 0, viewport?.offsetTop ?? 0) + getStickyTop(root.value, container)
			+ (root.value.firstElementChild?.clientHeight ?? 0) + 8;
		const bottom = Math.min(bounds?.bottom ?? window.innerHeight, viewport ? viewport.offsetTop + viewport.height : window.innerHeight)
			- getStickyBottom(root.value, container) - 12;
		let rect;
		if (source.value) {
			const point = getCaretCoordinates(source.value, source.value.selectionEnd);
			const y = source.value.getBoundingClientRect().top + point.top - source.value.scrollTop;
			rect = { top: y, bottom: y + point.height };
		} else if (editor) {
			rect = editor.view.coordsAtPos(editor.view.state.selection.head);
		}
		if (!rect || bottom <= top) return;
		const delta = rect.top < top ? rect.top - top : Math.max(0, rect.bottom - bottom);
		if (delta) (container ?? window).scrollBy(0, delta);
	});
}

function sync() {
	if (composing) return;
	if (source.value) {
		const el = source.value;
		if (el.value !== text.value) el.value = text.value;
		if (el.selectionStart !== range.value.start || el.selectionEnd !== range.value.end) {
			el.setSelectionRange(range.value.start, range.value.end);
		}
	}
	editor?.sync(range.value);
}

function select(r: TextRange) {
	if (r.start === range.value.start && r.end === range.value.end) return;
	range.value = r;
	lastTyped = 0;
	pending.value.clear();
}

function setSelection(r: TextRange) {
	select(r);
	sync();
}

function restore(s: Snapshot) {
	rejectedLength.value = null;
	text.value = s.text;
	range.value = s.range;
	emit('update:modelValue', s.text);
	sync();
}

function change(value: string, r: TextRange, typing = false) {
	if (composing) return;
	// Reject the edit as a unit. Truncating the whole document loses the
	// original suffix and can leave an incomplete image or MFM delimiter.
	if (props.maxLength != null) {
		const length = Array.from(value).length;
		if (length > props.maxLength && length >= textLength.value) {
			rejectedLength.value = length;
			sync();
			return;
		}
		rejectedLength.value = null;
	}
	if (typing && pending.value.size && value.length > text.value.length && r.start > range.value.start) {
		applyPending(value.slice(range.value.start, r.start));
		return;
	}
	if (value !== text.value) {
		const now = Date.now();
		if (!typing || now - lastTyped > 600) past.push(snapshot());
		if (past.length > 150) past.shift();
		lastTyped = typing ? now : 0;
		future.length = 0;
		restore({ text: value, range: r });
		if (typing) autocomplete?.onInput();
		if (window.visualViewport && window.visualViewport.height < window.innerHeight) revealCaret();
	} else setSelection(r);
}

function replaceRange(r: TextRange, value: string, after = caret(r.start + value.length)) {
	change(text.value.slice(0, r.start) + value + text.value.slice(r.end), after);
}

function insertText(value: string) {
	applyPending(value);
}

function syncSourceScroll() {
	if (sourceMirror.value && source.value) sourceMirror.value.style.transform = `translateY(${-source.value.scrollTop}px)`;
}

function sourceSelection() {
	const el = source.value;
	if (el && !composing && el === window.document.activeElement) select({ start: el.selectionStart, end: el.selectionEnd });
}

function sourceInput() {
	const el = source.value;
	if (el && !composing) change(el.value, { start: el.selectionStart, end: el.selectionEnd }, true);
}

function startComposition() {
	composing = true;
}

function finishComposition(event: CompositionEvent) {
	justComposed = true;
	window.setTimeout(() => { justComposed = false; }, 0);
	emit('compositionend', event);
	queueMicrotask(() => {
		composing = false;
		if (editor) editor.flush();
		else sourceInput();
		revealCaret();
	});
}

function beforeInput(event: InputEvent) {
	if (composing || event.isComposing || props.locked) return;
	if (event.inputType === 'historyUndo' || event.inputType === 'historyRedo') {
		event.preventDefault();
		command(event.inputType === 'historyUndo' ? 'undo' : 'redo');
	} else if (editor && (event.inputType === 'deleteContentBackward' || event.inputType === 'deleteContentForward')) {
		if (event.cancelable && editor.deleteAtBoundary(event.inputType === 'deleteContentBackward')) event.preventDefault();
	} else if ((pending.value.size || editor?.atBoundary()) && event.cancelable && event.data && event.inputType === 'insertText') {
		event.preventDefault();
		applyPending(event.data);
	}
}

function applyPending(value: string) {
	let prefix = '';
	let suffix = '';
	for (const key of pending.value) {
		prefix += wrappers[key][0];
		suffix = wrappers[key][1] + suffix;
	}
	if (pending.value.has('quote') || pending.value.has('center')) {
		if (range.value.start && text.value[range.value.start - 1] !== '\n') prefix = '\n' + prefix;
		if (range.value.end < text.value.length && text.value[range.value.end] !== '\n') suffix += '\n';
	}
	pending.value.clear();
	replaceRange(range.value, prefix + value + suffix, caret(range.value.start + prefix.length + value.length));
}

function paste(event: ClipboardEvent) {
	if (props.locked) {
		event.preventDefault();
		return;
	}
	emit('paste', event);
	if (!event.defaultPrevented && event.clipboardData) {
		event.preventDefault();
		const plain = event.clipboardData.getData('text/plain');
		if (plain) applyPending(plain.replaceAll('\r\n', '\n'));
	}
}

function keydown(event: KeyboardEvent) {
	if (event.defaultPrevented || event.isComposing || composing || event.keyCode === 229 || props.locked) return;
	if (justComposed) {
		if (event.key === 'Enter') event.preventDefault();
		return;
	}
	if ((event.ctrlKey || event.metaKey) && !event.altKey) {
		const keys: Partial<Record<string, Tool>> = event.shiftKey ? { x: 'strike', z: 'redo' } :
			{ b: 'bold', i: 'italic', k: 'link', e: 'inlineCode', z: 'undo', y: 'redo' };
		const key = keys[event.key.toLowerCase()];
		if (key) {
			event.preventDefault();
			command(key);
			return;
		}
	}
	emit('keydown', event);
}

function isActive(key: Tool) {
	return path.value.some(p => p.kind === (key === 'effects' ? 'fn' : key)) || pending.value.has(key as keyof typeof wrappers);
}

function selected(part?: Part) {
	const r = part ? body(part) : range.value;
	return text.value.slice(r.start, r.end);
}

function wrap(open: string, close: string, inner: string, r: TextRange) {
	const start = r.start + open.length;
	replaceRange(r, open + inner + close, { start, end: start + inner.length });
}

async function insertImage(anchor: EventTarget | null | undefined) {
	if (props.locked) return;
	autocomplete?.close();
	const r = range.value;
	const original = text.value;
	try {
		const file = await selectFile({ anchorElement: anchor ?? null, multiple: false, label: t.image });
		if (!file || props.locked || original !== text.value) return;
		const alt = file.name.replace(/\.[^.]+$/, '').replaceAll('[', ' ').replaceAll(']', ' ').replaceAll('\n', ' ').trim() || t.image;
		const url = file.url.replaceAll(' ', '%20').replaceAll('(', '%28').replaceAll(')', '%29');
		const markdown = `![${alt}](${url})`;
		const before = text.value.slice(0, r.start);
		const after = text.value.slice(r.end);
		const prefix = r.start === 0 || before.endsWith('\n\n') ? '' : before.endsWith('\n') ? '\n' : '\n\n';
		const suffix = after.startsWith('\n\n') ? '' : after.startsWith('\n') ? '\n' : '\n\n';
		focus();
		replaceRange(r, prefix + markdown + suffix, caret(r.start + prefix.length + markdown.length + 2));
		revealCaret();
	} catch {
		// canceled or upload failed (the upload helper reports errors)
	}
}

function openEmojiPicker(anchor: EventTarget | null | undefined) {
	if (props.locked || !(anchor instanceof HTMLElement)) return;
	autocomplete?.close();
	let pos = range.value.start;
	let posEnd = range.value.end;
	emojiPicker.show(anchor, emoji => {
		if (props.locked) return;
		replaceRange({ start: pos, end: posEnd }, emoji);
		pos = range.value.start;
		posEnd = pos;
	}, () => {
		void nextTick(focus);
	});
}

// Split only the selected format. Reopen nested markup on both sides
// when a selection boundary falls inside another formatted run.
function removeInlineFormat(part: Part, selection: TextRange) {
	const inner = body(part);
	const start = Math.max(inner.start, selection.start);
	const end = Math.min(inner.end, selection.end);
	if (start >= end) return;

	function splitAt(offset: number) {
		const nested = ancestors(part.children, caret(offset));
		return {
			opening: nested.map(child => child.open).join(''),
			closing: nested.reverse().map(child => child.close).join(''),
		};
	}

	const first = splitAt(start);
	const last = splitAt(end);
	const left = start > inner.start ? text.value.slice(part.start, start) + first.closing + part.close : '';
	const right = end < inner.end ? part.open + last.opening + text.value.slice(end, part.end) : '';
	const from = part.start + left.length + first.opening.length;
	replaceRange(part, left + first.opening + text.value.slice(start, end) + last.closing + right, { start: from, end: from + end - start });
}

function command(key: Tool, anchor?: EventTarget | null) {
	if (props.locked || composing) return;
	autocomplete?.close();
	if (key === 'emoji') {
		openEmojiPicker(anchor);
		return;
	}
	if (key === 'image') {
		void insertImage(anchor);
		return;
	}
	const part = path.value.findLast(p => p.kind === (key === 'effects' ? 'fn' : key));
	const r = range.value;
	if (key === 'link' || key === 'effects' || key === 'blockCode') {
		panel.value = { kind: key, part };
		return;
	}
	focus();
	if (key === 'undo' || key === 'redo') {
		const undo = key === 'undo';
		const item = (undo ? past : future).pop();
		if (!item) return;
		(undo ? future : past).push(snapshot());
		lastTyped = 0;
		pending.value.clear();
		restore(item);
		if (item.scrollTop != null) {
			(getScrollContainer(root.value) ?? window).scrollTo({ top: item.scrollTop, behavior: 'instant' });
		}
		revealCaret();
	} else if (key === 'clear') {
		pending.value.clear();
		const target = path.value.find(p => body(p).start === r.start && body(p).end === r.end) ?? (r.start === r.end ? path.value[0] : null) ?? r;
		let value = text.value.slice(target.start, target.end);
		const remove = (items: Part[]) => {
			for (const p of items.slice().reverse()) {
				if (p.start < target.start || p.end > target.end || p.kind === 'raw') continue;
				const start = p.start - target.start;
				const end = p.end - target.start;
				value = value.slice(0, end - p.close.length) + value.slice(end);
				remove(p.children);
				value = value.slice(0, start) + value.slice(start + p.open.length);
			}
		};
		remove(parts.value);
		replaceRange(target, value);
	} else if (part && r.start === r.end && part.close && visual.value) {
		const inner = body(part);
		if (r.start === inner.end || r.start === inner.start) {
			setSelection(caret(r.start === inner.end ? part.end : part.start));
		} else {
			replaceRange(r, part.close + part.open, caret(r.start + part.close.length));
		}
	} else if (part && r.start !== r.end && ['bold', 'italic', 'strike', 'inlineCode'].includes(part.kind)) {
		removeInlineFormat(part, r);
	} else if (part) {
		wrap('', '', selected(part), part);
	} else if (r.start === r.end && visual.value) {
		if (pending.value.has(key)) pending.value.delete(key);
		else pending.value.add(key);
	} else {
		const prefix = (key === 'quote' || key === 'center') && r.start && text.value[r.start - 1] !== '\n' ? '\n' : '';
		const suffix = (key === 'quote' || key === 'center') && r.end < text.value.length && text.value[r.end] !== '\n' ? '\n' : '';
		wrap(prefix + wrappers[key][0], wrappers[key][1] + suffix, key === 'quote' ? selected().replaceAll('\n', '\n> ') : selected(), r);
	}
}

function dismiss() {
	panel.value = undefined;
	nextTick(focus);
}

function applyPanel(open: string, close: string, content: string) {
	if (props.locked) return;
	const r = panel.value?.part ?? panel.value?.wrap ?? range.value;
	const block = open.startsWith('```');
	wrap(block && r.start && text.value[r.start - 1] !== '\n' ? '\n' + open : open,
		block && r.end < text.value.length && text.value[r.end] !== '\n' ? close + '\n' : close, content, r);
	if (visual.value && panel.value?.kind === 'effects' && open) setSelection(caret(r.start + open.length + content.length + close.length));
	dismiss();
}

function disconnect() {
	autocomplete?.detach();
	autocomplete = undefined;
	editor?.destroy();
	editor = undefined;
}

async function connect() {
	const adapter = {
		getSelection: () => range.value,
		setSelection, focus,
		getText: () => text.value,
		setText: (value: string) => change(value, range.value),
	};
	if (source.value) {
		autocomplete = new Autocomplete({ el: source.value, adapter }, text);
	} else {
		const el = host.value;
		const { mountVisualEditor: mount } = await import('@/composer/visual-editor.js');
		if (!el || el !== host.value) return;
		editor = mount(el, context, {
			read: () => ({ text: text.value, parts: parts.value }),
			select, keydown, editingPanel: () => !!panel.value, change: (value, r) => change(value, r, true), locked: () => props.locked, textColoring: () => props.textColoring,
			enter: () => insertText(path.value.at(-1)?.kind === 'quote' ? '\n> ' : '\n'),
		});
		const { view } = editor;
		view.dom.setAttribute('aria-label', props.placeholder);
		if (props.invalid) view.dom.setAttribute('aria-invalid', 'true');
		autocomplete = new Autocomplete({
			el: view.dom, coords: () => view.coordsAtPos(view.state.selection.head),
			adapter,
		}, text);
	}
	sync();
	if (needsFocus) focus();
	needsFocus = false;
}

async function applyMode(next: Mode) {
	if (composing) return;
	pending.value.clear();
	lastTyped = 0;
	const scrollTop = (source.value ?? host.value)?.scrollTop ?? 0;
	disconnect();
	if (!props.longform) miLocalStorage.setItem('composerMode', next);
	await nextTick();
	await connect();
	focus();
	const el = source.value ?? host.value;
	if (el) el.scrollTop = scrollTop;
	revealCaret();
}

watch(() => props.mode, next => { void applyMode(next); });
watch(() => props.modelValue, value => {
	if (value === text.value) return;
	rejectedLength.value = null;
	past.length = future.length = 0;
	pending.value.clear();
	text.value = value;
	range.value = caret(value.length);
	sync();
});
watch(() => props.placeholder, value => editor?.view.dom.setAttribute('aria-label', value));
watch(() => props.invalid, value => {
	if (!editor) return;
	if (value) editor.view.dom.setAttribute('aria-invalid', 'true');
	else editor.view.dom.removeAttribute('aria-invalid');
});
watch(() => props.locked, () => editor?.view.updateState(editor.view.state));
watch(() => props.textColoring, () => {
	editor?.view.updateState(editor.view.state);
	void nextTick(syncSourceScroll);
});
onMounted(() => {
	if (props.longform) window.visualViewport?.addEventListener('resize', revealCaret);
	void connect();
});
onBeforeUnmount(() => {
	window.visualViewport?.removeEventListener('resize', revealCaret);
	window.cancelAnimationFrame(revealFrame);
	disconnect();
});
defineExpose({ focus, getText: () => text.value, getSelection: () => range.value, setSelection, insertText, replaceRange,
															showEffects: () => command('effects'), element: () => source.value ?? host.value ?? root.value });
</script>

<style lang="scss" module>
.editor {
	container-type: inline-size;

	--pad: 24px;
}

.bar {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	padding: 4px calc(var(--pad) - 8px);
	gap: 2px;

	button {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		gap: 4px;
		min-height: 32px;
		min-width: 32px;
		padding: 4px 8px;
		border-radius: 6px;

		&:hover {
			background: var(--MI-overlay05);
		}

		&[aria-pressed=true] {
			color: var(--MI_THEME-accent);
		}

		&:disabled {
			opacity: .5;
		}
	}
}

.layers {
	padding-block: 0;
	font-size: .85em;

	button {
		min-width: 0;
		min-height: 28px;
		padding: 2px 8px;
	}
}

.tools {
	padding-top: 0;
}

.bar .more { display: none; }

@container (max-width: 500px) {
	.bar, .input { --pad: 16px; }
}

@container (max-width: 475px) {
	.tools:not(.expanded) button:nth-child(n+6):not(.more) { display: none; }
	.bar .more { display: inline-flex; }
	.bar button { min-height: 38px; }
	.tools button { min-width: 36px; }
}

@container (max-width: 475px) {
	.compact .bar, .compact .input { --pad: 10px; }
	.compact .bar button { min-height: 28px; min-width: 28px; }
}

.sourceWrap {
	position: relative;
	overflow: hidden;
}

.sourceMirror {
	position: absolute;
	inset: 0 0 auto 0;
	box-sizing: border-box;
	padding: 12px var(--pad);
	color: var(--MI_THEME-fg);
	font: inherit;
	font-size: 110%;
	white-space: pre-wrap;
	overflow-wrap: anywhere;
	pointer-events: none;
}

.sourceColored {
	position: relative;
	color: transparent !important;
	-webkit-text-fill-color: transparent;
	caret-color: var(--MI_THEME-accent);

	&::selection {
		background: color-mix(in srgb, var(--MI_THEME-accent) 25%, transparent);
	}

	&::placeholder {
		color: var(--MI_THEME-fg);
		-webkit-text-fill-color: var(--MI_THEME-fg);
		opacity: .55;
	}
}

.input {
	display: block;
	box-sizing: border-box;
	width: 100%;
	padding: 12px var(--pad);
	min-height: var(--composer-min-height, 110px);
	max-height: min(500px, 50dvh);
	overflow-y: auto;
	field-sizing: content;
	font: inherit;
	font-size: 110%;
	color: inherit;
	background: transparent;
	border: none;
	outline: none;
	overflow-wrap: anywhere;
	scroll-padding-block: 1em;

	:global(.ProseMirror) {
		min-height: 86px;
		white-space: pre-wrap;
		outline: none;

		img[data-source] {
			display: inline-block;
			vertical-align: bottom;
			max-width: 100%;
			height: auto;
			margin: 8px 0;
			border-radius: 6px;
		}
	}

	[data-format=bold] { font-weight: bold; }
	[data-format=italic] { font-style: italic; }
	[data-format=strike] { text-decoration: line-through; }
	[data-format=small] { font-size: .8em; }
	[data-format=link], [data-format=mention], [data-format=hashtag], [data-format=url] { color: var(--MI_THEME-accent); }
	[data-format=link] { text-decoration: underline; }
	[data-format=inlineCode], [data-format=blockCode], [data-format=raw] {
		font-family: var(--MI-font-monospace);
		background: var(--MI_THEME-bg);
		border-radius: 4px;
	}
	[data-format=raw] { outline: 1px dashed var(--MI_THEME-divider); }
	[data-format=center] { display: inline-block; width: 100%; text-align: center; }
	[data-format=quote] { border-inline-start: 3px solid var(--MI_THEME-divider); padding-inline-start: .5em; }
	:global(.mfm-example) { cursor: text; }
	:global(.mfm-offscreen) * { animation-play-state: paused !important; }
	@media (prefers-reduced-motion: reduce) {
		:global(.mfm-example) * { animation: none !important; }
	}
	:global(.mfm-example) * { pointer-events: none; }
	:global(.mfm-example + .mfm-playing) { display: none; }
	:global(.mfm-active) { outline: 1px solid var(--MI_THEME-accent); border-radius: 3px; }
}

.counter {
	padding: 0 var(--pad) 6px;
	font-size: .78em;
	text-align: end;
	opacity: .55;
}

.compact {
	--pad: 10px;

	.bar {
		padding: 2px;
	}

	.bar button {
		min-height: 28px;
		min-width: 28px;
	}

	.input {
		padding: 6px 10px;
		min-height: 40px;
		font-size: 100%;

		:global(.ProseMirror) {
			min-height: 24px;
		}
	}

	.sourceMirror {
		padding: 6px 10px;
		font-size: 100%;
	}
}

.empty::before {
	position: absolute;
	content: attr(data-placeholder);
	pointer-events: none;
	opacity: .55;
}

.longform {
	position: relative;

	.bar,
	.input,
	.sourceMirror {
		--pad: 8px;
	}

	.tools {
		position: sticky;
		top: var(--MI-stickyTop, 0px);
		z-index: 5;
		background: var(--MI-paper), var(--MI_THEME-bg);
		box-shadow: inset 0 -0.5px 0 var(--MI_THEME-divider);
	}

	.input,
	.sourceMirror {
		padding: 16px var(--pad);
		font-size: clamp(1.1rem, 2.8cqi, 1.3rem);
		line-height: 1.9;
		letter-spacing: 0.01em;
	}

	.input {
		field-sizing: content;
		min-height: clamp(340px, calc(100dvh - 380px), 680px);
		max-height: none;

		:global(.ProseMirror) {
			min-height: clamp(308px, calc(100dvh - 412px), 648px);
		}
	}
}

@container (max-width: 560px) {
	.longform .input {
		min-height: max(280px, calc(100dvh - 330px));

		:global(.ProseMirror) {
			min-height: max(248px, calc(100dvh - 362px));
		}
	}
}
</style>
