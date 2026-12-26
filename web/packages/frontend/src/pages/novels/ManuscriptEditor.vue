<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<section ref="rootEl" :class="$style.manuscript">
	<header :class="$style.workspaceHeader">
		<div :class="$style.leading">
			<slot name="back"></slot>
		</div>
		<div :class="$style.modeSwitch" role="group" :aria-label="previewLabel">
			<button
				type="button"
				:class="[$style.modeButton, { [$style.modeActive]: mode === 'edit' }]"
				:aria-pressed="mode === 'edit'"
				@click="setMode('edit')"
			>
				<i class="ti ti-pencil"></i>
				{{ editLabel }}
			</button>
			<button
				type="button"
				:class="[$style.modeButton, { [$style.modeActive]: mode === 'preview' }]"
				:aria-pressed="mode === 'preview'"
				@click="setMode('preview')"
			>
				<i class="ti ti-eye"></i>
				{{ previewLabel }}
			</button>
		</div>
	</header>

	<div :class="$style.editorBody">
		<div v-show="mode === 'edit'" :class="$style.editPane">
			<label :for="titleId" :class="$style.srOnly">{{ titleLabel }}</label>
			<input
				:id="titleId"
				v-model="titleModel"
				type="text"
				:class="[$style.titleInput, { [$style.invalid]: titleOver }]"
				:disabled="disabled"
				:placeholder="titleLabel"
				:aria-invalid="titleOver"
				:aria-describedby="titleOver ? titleFeedbackId : undefined"
				autocomplete="off"
				@focus="rememberField"
			>
			<div
				v-if="titleOver"
				:id="titleFeedbackId"
				:class="$style.fieldFeedback"
			>
				{{ titleLength.toLocaleString() }} / {{ titleLimit.toLocaleString() }} {{ charactersLabel }}
			</div>

			<div v-if="seriesLabel" :class="$style.seriesField">
				<label
					:for="seriesId"
					:class="seriesHasValue ? $style.seriesLabel : $style.srOnly"
				>{{ seriesLabel }}</label>
				<input
					:id="seriesId"
					v-model="seriesModel"
					type="text"
					:class="[$style.seriesInput, { [$style.invalid]: seriesOver }]"
					:disabled="disabled"
					:placeholder="seriesLabel"
					:aria-invalid="seriesOver"
					:aria-describedby="seriesOver ? seriesFeedbackId : undefined"
					autocomplete="off"
					@focus="rememberField"
				>
			</div>
			<div
				v-if="seriesOver"
				:id="seriesFeedbackId"
				:class="$style.fieldFeedback"
			>
				{{ seriesLength.toLocaleString() }} / {{ seriesLimit.toLocaleString() }} {{ charactersLabel }}
			</div>

			<label :for="bodyId" :class="$style.srOnly">{{ bodyLabel }}</label>
			<textarea
				:id="bodyId"
				v-model="bodyModel"
				rows="1"
				:class="$style.bodyInput"
				:disabled="disabled"
				:placeholder="bodyLabel"
				:aria-invalid="bodyInvalid"
				@focus="rememberField"
			></textarea>
		</div>

		<div v-show="mode === 'preview'" :class="$style.previewPane" role="region" :aria-label="previewLabel">
			<article
				:class="$style.previewDocument"
				:style="{
					maxWidth: `${reader.width}px`,
					fontSize: `${reader.fontSize}px`,
					lineHeight: reader.lineHeight,
				}"
			>
				<div v-if="seriesPresent" :class="$style.previewSeries">{{ series }}</div>
				<h1 :class="[$style.previewTitle, { [$style.placeholder]: titleEmpty }]">
					{{ titleEmpty ? titleLabel : title }}
				</h1>
				<div v-if="author" :class="$style.previewByline">@{{ author }}</div>
				<div :class="[$style.previewBody, { [$style.placeholder]: bodyEmpty }]">
					{{ bodyEmpty ? bodyLabel : body }}
				</div>
			</article>
		</div>
	</div>
</section>
</template>

<script lang="ts" setup>
import { computed, nextTick, onActivated, reactive, ref } from 'vue';
import { getScrollContainer } from '@@/js/scroll.js';
import { genId } from '@/utility/id.js';
import { readReaderPreferences } from './reader.js';

type EditorMode = 'edit' | 'preview';

const props = withDefaults(defineProps<{
	title: string;
	body: string;
	series?: string;
	titleLabel: string;
	bodyLabel: string;
	editLabel: string;
	previewLabel: string;
	seriesLabel?: string;
	author?: string;
	titleLimit: number;
	seriesLimit?: number;
	charactersLabel: string;
	disabled?: boolean;
	bodyInvalid?: boolean;
}>(), {
	series: '',
	author: '',
	seriesLimit: 100,
	disabled: false,
	bodyInvalid: false,
});

const emit = defineEmits<{
	(ev: 'update:title', value: string): void;
	(ev: 'update:body', value: string): void;
	(ev: 'update:series', value: string): void;
}>();

const mode = ref<EditorMode>('edit');
const reader = reactive(readReaderPreferences());
const titleId = genId();
const seriesId = genId();
const bodyId = genId();
const titleFeedbackId = genId();
const seriesFeedbackId = genId();
const rootEl = ref<HTMLElement | null>(null);
let lastFocusedElement: HTMLInputElement | HTMLTextAreaElement | null = null;
let savedScrollTop = 0;
let savedSelectionStart: number | null = null;
let savedSelectionEnd: number | null = null;

const titleModel = computed({
	get: () => props.title,
	set: (value: string) => emit('update:title', value),
});
const bodyModel = computed({
	get: () => props.body,
	set: (value: string) => emit('update:body', value),
});
const seriesModel = computed({
	get: () => props.series,
	set: (value: string) => emit('update:series', value),
});

const titleEmpty = computed(() => props.title.trim() === '');
const bodyEmpty = computed(() => props.body.trim() === '');
const seriesHasValue = computed(() => props.series !== '');
const seriesPresent = computed(() => props.series.trim() !== '');
const titleLength = computed(() => Array.from(props.title).length);
const seriesLength = computed(() => Array.from(props.series).length);
const titleOver = computed(() => titleLength.value > props.titleLimit);
const seriesOver = computed(() => seriesLength.value > props.seriesLimit);

function refreshReaderPreferences(): void {
	Object.assign(reader, readReaderPreferences());
}

function rememberField(event: FocusEvent): void {
	const target = event.target;
	if (target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement) {
		lastFocusedElement = target;
	}
}

function currentPageScrollTop(): number {
	const container = getScrollContainer(rootEl.value);
	return container != null ? container.scrollTop : window.scrollY;
}

function restorePageScrollTop(top: number): void {
	const container = getScrollContainer(rootEl.value);
	if (container != null) {
		container.scrollTop = top;
	} else {
		window.scrollTo(window.scrollX, top);
	}
}

function restoreEditState(): void {
	const element = lastFocusedElement;
	if (element != null && !element.disabled) {
		element.focus({ preventScroll: true });
		if (
			savedSelectionStart != null
			&& savedSelectionEnd != null
			&& (element.selectionStart !== savedSelectionStart || element.selectionEnd !== savedSelectionEnd)
		) {
			element.setSelectionRange(
				savedSelectionStart,
				savedSelectionEnd,
			);
		}
	}
	restorePageScrollTop(savedScrollTop);
	window.requestAnimationFrame(() => {
		if (mode.value === 'edit') restorePageScrollTop(savedScrollTop);
	});
}

function setMode(nextMode: EditorMode): void {
	if (nextMode === mode.value) return;
	if (nextMode === 'preview') {
		savedScrollTop = currentPageScrollTop();
		savedSelectionStart = lastFocusedElement?.selectionStart ?? null;
		savedSelectionEnd = lastFocusedElement?.selectionEnd ?? null;
		refreshReaderPreferences();
		mode.value = 'preview';
		return;
	}
	mode.value = 'edit';
	void nextTick(restoreEditState);
}

onActivated(() => {
	if (mode.value === 'preview') refreshReaderPreferences();
});
</script>

<style lang="scss" module>
@use './manuscript';
</style>
