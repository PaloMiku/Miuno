<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<section ref="rootEl" :class="$style.manuscript">
	<header :class="$style.workspaceHeader">
		<div :class="$style.headerControls">
			<div :class="$style.modeSwitch" role="group" :aria-label="editLabel">
				<button
					type="button"
					:class="[$style.modeButton, { [$style.modeActive]: mode === 'visual' }]"
					:aria-pressed="mode === 'visual'"
					@click="setMode('visual')"
				>
					<i class="ti ti-pencil"></i>
					{{ i18n.ts._composerEditor.visual }}
				</button>
				<button
					type="button"
					:class="[$style.modeButton, { [$style.modeActive]: mode === 'source' }]"
					:aria-pressed="mode === 'source'"
					@click="setMode('source')"
				>
					<i class="ti ti-code"></i>
					{{ i18n.ts._composerEditor.source }}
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
			<button
				type="button"
				:class="$style.actionButton"
				:disabled="disabled"
				:aria-label="t.importMarkdown"
				:title="t.importMarkdown"
				@click="chooseMarkdownFile"
			>
				<i class="ti ti-file-import"></i>
				<span :class="$style.actionLabel">{{ t.importMarkdown }}</span>
			</button>
			<input
				ref="importInput"
				type="file"
				accept=".md,.markdown,.mkd,.txt,text/markdown,text/plain"
				hidden
				@change="importMarkdownFile"
			>
			<button
				type="button"
				:class="[$style.actionButton, { [$style.modeActive]: reader.textColoring }]"
				:aria-label="t.readerTextColoring"
				:aria-pressed="reader.textColoring"
				:title="t.readerTextColoring"
				@click="toggleTextColoring"
			>
				<i class="ti ti-palette"></i>
				<span :class="$style.actionLabel">{{ t.readerTextColoring }}</span>
			</button>
		</div>
	</header>

	<div :class="$style.editorBody">
		<div v-show="mode !== 'preview'" :class="$style.editPane" @focusin="rememberFocus">
			<label :for="titleId" :class="$style.srOnly">{{ titleLabel }}</label>
			<input
				:id="titleId"
				ref="titleInput"
				v-model="titleModel"
				type="text"
				:class="[$style.titleInput, { [$style.invalid]: titleOver }]"
				:disabled="disabled"
				:placeholder="titleLabel"
				:aria-invalid="titleOver"
				:aria-describedby="titleOver ? titleFeedbackId : undefined"
				autocomplete="off"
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
					ref="seriesInput"
					v-model="seriesModel"
					type="text"
					:class="[$style.seriesInput, { [$style.invalid]: seriesOver }]"
					:disabled="disabled"
					:placeholder="seriesLabel"
					:aria-invalid="seriesOver"
					:aria-describedby="seriesOver ? seriesFeedbackId : undefined"
					autocomplete="off"
				>
			</div>
			<div
				v-if="seriesOver"
				:id="seriesFeedbackId"
				:class="$style.fieldFeedback"
			>
				{{ seriesLength.toLocaleString() }} / {{ seriesLimit.toLocaleString() }} {{ charactersLabel }}
			</div>

			<div ref="composerHost" :class="$style.bodyComposer">
				<MkComposerEditor
					ref="composer"
					v-model="bodyModel"
					:mode="composerMode"
					:preview="false"
					:placeholder="bodyLabel"
					:locked="disabled"
					:invalid="bodyInvalid"
					:textColoring="reader.textColoring"
					longform
				/>
			</div>
		</div>

		<div v-if="mode === 'preview'" :class="$style.previewPane" role="region" :aria-label="previewLabel">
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
					<template v-if="!bodyEmpty">
						<p v-for="(paragraph, index) in bodyParagraphs" :key="index">
							<NovelRichText :text="paragraph" :textColoring="reader.textColoring"/>
						</p>
					</template>
					<template v-else>{{ bodyLabel }}</template>
				</div>
			</article>
		</div>
	</div>
</section>
</template>

<script lang="ts" setup>
import { computed, nextTick, onActivated, reactive, ref, useTemplateRef } from 'vue';
import { getScrollContainer } from '@@/js/scroll.js';
import { markdownToManuscript } from './markdown-import.js';
import { splitNovelParagraphs } from './rich-text.js';
import NovelRichText from './NovelRichText.vue';
import { readReaderPreferences, writeReaderPreferences } from './reader.js';
import type { TextRange } from '@/composer/text.js';
import MkComposerEditor from '@/components/MkComposerEditor.vue';
import { i18n } from '@/i18n.js';
import * as os from '@/os.js';
import { genId } from '@/utility/id.js';

type EditMode = 'visual' | 'source';
type EditorMode = EditMode | 'preview';
type FocusField = 'title' | 'series' | 'composer';
type ComposerHandle = {
	focus: () => void;
	getText: () => string;
	getSelection: () => TextRange;
	setSelection: (range: TextRange) => void;
	replaceRange: (range: TextRange, value: string) => void;
};

const MAX_IMPORT_FILE_BYTES = 2 * 1024 * 1024;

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

const t = i18n.ts._novels;
const mode = ref<EditorMode>('visual');
const composerMode = ref<EditMode>('visual');
const reader = reactive(readReaderPreferences());
const titleId = genId();
const seriesId = genId();
const titleFeedbackId = genId();
const seriesFeedbackId = genId();
const rootEl = ref<HTMLElement | null>(null);
const titleInput = useTemplateRef<HTMLInputElement>('titleInput');
const seriesInput = useTemplateRef<HTMLInputElement>('seriesInput');
const importInput = useTemplateRef<HTMLInputElement>('importInput');
const composerHost = useTemplateRef<HTMLElement>('composerHost');
const composer = useTemplateRef<ComposerHandle>('composer');
let savedScrollTop = 0;
let savedField: FocusField | null = null;
let savedComposerRange: TextRange | null = null;
let savedInputSelection: { field: 'title' | 'series'; start: number; end: number } | null = null;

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
const bodyParagraphs = computed(() => splitNovelParagraphs(props.body));
const seriesHasValue = computed(() => props.series !== '');
const seriesPresent = computed(() => props.series.trim() !== '');
const titleLength = computed(() => Array.from(props.title).length);
const seriesLength = computed(() => Array.from(props.series).length);
const titleOver = computed(() => titleLength.value > props.titleLimit);
const seriesOver = computed(() => seriesLength.value > props.seriesLimit);

function refreshReaderPreferences(): void {
	Object.assign(reader, readReaderPreferences());
}

function toggleTextColoring(): void {
	reader.textColoring = !reader.textColoring;
	writeReaderPreferences(reader);
}

function chooseMarkdownFile(): void {
	if (props.disabled) return;
	importInput.value?.click();
}

async function importMarkdownFile(event: Event): Promise<void> {
	const input = event.currentTarget;
	if (!(input instanceof HTMLInputElement)) return;
	const file = input.files?.[0];
	input.value = '';
	if (!file || props.disabled) return;
	if (file.size > MAX_IMPORT_FILE_BYTES) {
		await os.alert({ type: 'error', text: t.importMarkdownTooLarge });
		return;
	}

	try {
		const imported = markdownToManuscript(await file.text());
		if (imported === '') return;
		if (props.body.trim() !== '') {
			const { canceled } = await os.confirm({ type: 'warning', text: t.importMarkdownConfirm });
			if (canceled) return;
		}
		const target = composer.value;
		if (target) {
			target.replaceRange({ start: 0, end: target.getText().length }, imported);
		} else {
			emit('update:body', imported);
		}
	} catch {
		await os.alert({ type: 'error', text: t.importMarkdownError });
	}
}

function rememberFocus(event: FocusEvent): void {
	const target = event.target;
	if (!(target instanceof HTMLElement)) return;
	if (target === titleInput.value) savedField = 'title';
	else if (target === seriesInput.value) savedField = 'series';
	else if (composerHost.value?.contains(target)) savedField = 'composer';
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

function captureEditState(): void {
	savedScrollTop = currentPageScrollTop();
	savedComposerRange = composer.value?.getSelection() ?? null;
	savedInputSelection = null;

	if (savedField === 'title' && titleInput.value != null) {
		savedInputSelection = {
			field: 'title',
			start: titleInput.value.selectionStart ?? 0,
			end: titleInput.value.selectionEnd ?? 0,
		};
	} else if (savedField === 'series' && seriesInput.value != null) {
		savedInputSelection = {
			field: 'series',
			start: seriesInput.value.selectionStart ?? 0,
			end: seriesInput.value.selectionEnd ?? 0,
		};
	}
}

function restoreEditState(): void {
	if (!props.disabled) {
		if (savedField === 'title' && titleInput.value != null) {
			titleInput.value.focus({ preventScroll: true });
			if (savedInputSelection?.field === 'title') {
				titleInput.value.setSelectionRange(savedInputSelection.start, savedInputSelection.end);
			}
		} else if (savedField === 'series' && seriesInput.value != null) {
			seriesInput.value.focus({ preventScroll: true });
			if (savedInputSelection?.field === 'series') {
				seriesInput.value.setSelectionRange(savedInputSelection.start, savedInputSelection.end);
			}
		} else {
			composer.value?.focus();
			if (savedComposerRange != null) composer.value?.setSelection(savedComposerRange);
		}
	}
	restorePageScrollTop(savedScrollTop);
	window.requestAnimationFrame(() => {
		if (mode.value !== 'preview') restorePageScrollTop(savedScrollTop);
	});
}

function setMode(nextMode: EditorMode): void {
	if (nextMode === mode.value) return;
	if (nextMode === 'preview') {
		captureEditState();
		refreshReaderPreferences();
		mode.value = 'preview';
		return;
	}
	const leavingPreview = mode.value === 'preview';
	mode.value = nextMode;
	composerMode.value = nextMode;
	if (!leavingPreview) return;
	void nextTick(() => {
		window.requestAnimationFrame(() => {
			if (mode.value !== nextMode) return;
			restoreEditState();
		});
	});
}

onActivated(() => {
	if (mode.value === 'preview') refreshReaderPreferences();
});
</script>

<style lang="scss" module>
@use './manuscript';
</style>
