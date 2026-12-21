<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="[$style.root, { [$style.focused]: focused }]" @click="focusInput">
	<span v-for="tag in tags" :key="tag" :class="$style.chip">
		<span :class="$style.chipText">#{{ tag }}</span>
		<button type="button" class="_button" :class="$style.chipRemove" :aria-label="tag" @click.stop="removeTag(tag)">
			<i class="ti ti-x"></i>
		</button>
	</span>
	<input
		ref="inputEl"
		v-model="query"
		type="text"
		:class="$style.input"
		:placeholder="tags.length === 0 ? placeholder : ''"
		:disabled="hasReachedLimit"
		@focus="onFocus"
		@blur="onBlur"
		@keydown="onKeydown"
	>
	<div v-if="showSuggestions" :class="$style.suggestions">
		<button v-for="tag in suggestions" :key="tag" type="button" class="_button" :class="$style.suggestion" @mousedown.prevent="pickSuggestion(tag)">
			<i class="ti ti-hash"></i>
			<span :class="$style.suggestionText">{{ tag }}</span>
		</button>
	</div>
</div>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue';
import { misskeyApi } from '@/utility/misskey-api.js';
import { MAX_NOTE_HASHTAGS, normalizeHashtag, parseHashtags, readRecentHashtags } from '@/composer/hashtags.js';

const props = withDefaults(defineProps<{
	modelValue?: string;
	placeholder?: string;
}>(), {
	modelValue: '',
	placeholder: '',
});

const emit = defineEmits<{
	(ev: 'update:modelValue', value: string): void;
}>();

const inputEl = useTemplateRef('inputEl');
const tags = ref<string[]>([]);
const query = ref('');
const focused = ref(false);
const suggestions = ref<string[]>([]);

const hasReachedLimit = computed(() => tags.value.length >= MAX_NOTE_HASHTAGS);
const showSuggestions = computed(() => focused.value && !hasReachedLimit.value && suggestions.value.length > 0);

let searchTimer: number | null = null;
let searchAbort: AbortController | null = null;
let searchSeq = 0;

watch(() => props.modelValue, value => {
	const parsed = parseHashtags(value);
	if (parsed.join(' ') !== tags.value.join(' ')) {
		tags.value = parsed;
	}
}, { immediate: true });

watch(query, () => {
	if (focused.value) updateSuggestions();
});

function updateModel() {
	emit('update:modelValue', tags.value.join(' '));
}

function addTags(raw: string): void {
	const parsed = parseHashtags(raw);
	let changed = false;
	for (const tag of parsed) {
		if (tags.value.length >= MAX_NOTE_HASHTAGS) break;
		if (tags.value.some(t => t.toLowerCase() === tag.toLowerCase())) continue;
		tags.value = [...tags.value, tag];
		changed = true;
	}
	if (changed) updateModel();
}

function removeTag(tag: string): void {
	tags.value = tags.value.filter(t => t !== tag);
	updateModel();
	updateSuggestions();
}

function commitQuery(): void {
	if (query.value.trim() === '') {
		query.value = '';
		return;
	}
	addTags(query.value);
	query.value = '';
	updateSuggestions();
}

function onKeydown(ev: KeyboardEvent): void {
	if (ev.isComposing || ev.keyCode === 229) return;
	if (ev.key === 'Enter' || ev.key === ' ' || ev.key === '　' || ev.key === ',' || ev.key === '，' || ev.key === '、' || ev.key === ';' || ev.key === '；') {
		ev.preventDefault();
		commitQuery();
		return;
	}
	if (ev.key === 'Backspace' && query.value === '' && tags.value.length > 0) {
		ev.preventDefault();
		removeTag(tags.value[tags.value.length - 1]);
	}
}

function onFocus(): void {
	focused.value = true;
	updateSuggestions();
}

function onBlur(): void {
	focused.value = false;
	commitQuery();
	suggestions.value = [];
}

function focusInput(): void {
	inputEl.value?.focus();
}

function updateSuggestions(): void {
	const q = normalizeHashtag(query.value).toLowerCase();
	const available = (tag: string) => !tags.value.some(t => t.toLowerCase() === tag.toLowerCase());
	const recent = readRecentHashtags().map(normalizeHashtag).filter(tag => tag !== '' && available(tag) && (q === '' || tag.toLowerCase().includes(q)));
	suggestions.value = recent.slice(0, 10);

	if (q === '') {
		if (searchTimer != null) window.clearTimeout(searchTimer);
		searchAbort?.abort();
		searchSeq++;
		return;
	}

	searchRemote(q, available);
}

function searchRemote(q: string, available: (tag: string) => boolean): void {
	if (searchTimer != null) window.clearTimeout(searchTimer);
	searchAbort?.abort();
	const seq = ++searchSeq;
	searchTimer = window.setTimeout(() => {
		const controller = new AbortController();
		searchAbort = controller;
		misskeyApi('hashtags/search', { query: q, limit: 10 }, undefined, controller.signal)
			.then(result => {
				if (seq !== searchSeq) return;
				const merged: string[] = [];
				const seen = new Set<string>();
				for (const raw of [...readRecentHashtags().filter(tag => normalizeHashtag(tag).toLowerCase().includes(q)), ...result]) {
					const tag = normalizeHashtag(raw);
					if (tag === '' || !available(tag)) continue;
					const key = tag.toLowerCase();
					if (seen.has(key)) continue;
					seen.add(key);
					merged.push(tag);
					if (merged.length >= 10) break;
				}
				suggestions.value = merged;
			})
			.catch(error => {
				if (!controller.signal.aborted) console.error(error);
			});
	}, 200);
}

function pickSuggestion(tag: string): void {
	addTags(tag);
	query.value = '';
	updateSuggestions();
	inputEl.value?.focus();
}

onBeforeUnmount(() => {
	if (searchTimer != null) window.clearTimeout(searchTimer);
	searchAbort?.abort();
});
</script>

<style lang="scss" module>
.root {
	position: relative;
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 6px;
	min-height: 1.6em;
	cursor: text;
}

.input {
	flex: 1;
	min-width: 8em;
	padding: 0;
	margin: 0;
	border: none;
	background: transparent;
	color: var(--MI_THEME-fg);
	font-family: inherit;
	font-size: 1em;
	outline: none;

	&:disabled {
		opacity: 0.5;
	}
}

.chip {
	display: inline-flex;
	align-items: center;
	gap: 2px;
	max-width: 100%;
	padding: 2px 4px 2px 8px;
	border-radius: 9999px;
	background: var(--MI_THEME-buttonBg);
	font-size: 0.9em;
	line-height: 1.4;
}

.chipText {
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
}

.chipRemove {
	display: inline-flex;
	align-items: center;
	justify-content: center;
	width: 1.5em;
	height: 1.5em;
	padding: 0;
	border-radius: 9999px;
	font-size: 0.8em;
	opacity: 0.7;

	&:hover {
		opacity: 1;
		background: var(--MI_THEME-buttonHoverBg);
	}
}

.suggestions {
	position: absolute;
	top: calc(100% + 4px);
	left: 0;
	right: 0;
	z-index: 10;
	display: flex;
	flex-direction: column;
	max-height: 240px;
	overflow-y: auto;
	padding: 4px;
	border-radius: 8px;
	background: var(--MI_THEME-panel);
	box-shadow: var(--MI_THEME-shadow);
}

.suggestion {
	display: flex;
	align-items: center;
	gap: 6px;
	padding: 6px 8px;
	border-radius: 6px;
	font-size: 0.95em;
	text-align: left;

	&:hover {
		background: var(--MI_THEME-buttonBg);
	}
}

.suggestionText {
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
}
</style>
