<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :actions="headerActions">
	<div
		ref="pageEl"
		class="_spacer _gaps"
		:style="{ '--MI_SPACER-w': reader.width + 'px' }"
	>
		<MkLoading v-if="loading"/>
		<MkError v-else-if="failed" @retry="load"/>
		<template v-else-if="context">
			<div :class="$style.crumb">
				<MkA class="_link" to="/novels"><i class="ti ti-chevron-left"></i> {{ t.name }}</MkA>
				<i class="ti ti-chevron-right"></i>
				<MkA class="_link" :to="bookPath(context.book.id)">{{ context.book.title }}</MkA>
			</div>

			<section v-if="showSettings" class="_panel" :class="$style.settings">
				<header :class="$style.settingsHeader">
					<strong><i class="ti ti-adjustments"></i> {{ t.readerSettings }}</strong>
				</header>
				<div :class="$style.settingsGrid">
					<MkRange
						v-model="reader.fontSize"
						:min="14"
						:max="28"
						:step="1"
						:textConverter="(v) => `${Math.round(v)}px`"
					>
						<template #label>{{ t.fontSize }}</template>
						<template #caption>{{ reader.fontSize }} px</template>
					</MkRange>
					<MkRange
						v-model="reader.lineHeight"
						:min="1.4"
						:max="2.8"
						:step="0.1"
						:textConverter="(v) => v.toFixed(1)"
					>
						<template #label>{{ t.lineHeight }}</template>
						<template #caption>{{ reader.lineHeight.toFixed(1) }}</template>
					</MkRange>
					<MkRange
						v-model="reader.width"
						:min="560"
						:max="1100"
						:step="20"
						:textConverter="(v) => `${Math.round(v)}px`"
					>
						<template #label>{{ t.readingWidth }}</template>
						<template #caption>{{ reader.width }} px</template>
					</MkRange>
				</div>
			</section>

			<article ref="contentEl" class="_panel _selectable" :class="$style.page">
				<div :class="$style.bookBar">
					<MkA :to="bookPath(context.book.id)" :class="$style.bookLink">
						<i class="ti ti-book"></i>
						<span>{{ context.book.title }}</span>
					</MkA>
					<div :class="$style.bookActions">
						<MkButton small type="routerLink" :to="bookPath(context.book.id)">
							<i class="ti ti-list"></i> {{ t.catalog }}
						</MkButton>
						<MkButton
							v-if="isOwner"
							small
							type="routerLink"
							:to="'/novels/' + context.chapter.id + '/edit'"
						>
							<i class="ti ti-pencil"></i> {{ t.editChapter }}
						</MkButton>
						<MkButton
							v-if="isOwner"
							small
							type="routerLink"
							:to="bookPath(context.book.id) + '/chapters/new'"
						>
							<i class="ti ti-pencil-plus"></i> {{ t.addChapter }}
						</MkButton>
					</div>
				</div>
				<div v-if="context.chapter.draft" :class="$style.draft">{{ i18n.ts.draft }}</div>
				<h1>{{ context.chapter.title }}</h1>
				<div :class="$style.byline">
					<MkA class="_link" :to="'/@' + context.chapter.username">@{{ context.chapter.username }}</MkA>
				</div>
				<p v-if="context.book.description" :class="$style.bookDescription">{{ context.book.description }}</p>
				<div
					:class="$style.body"
					:style="{ fontSize: reader.fontSize + 'px', lineHeight: reader.lineHeight }"
				>{{ context.chapter.body }}</div>
			</article>

			<nav :class="$style.navigation" :aria-label="t.catalog">
				<div v-if="context.previous || context.next" :class="$style.navGrid">
					<MkA
						v-if="context.previous"
						:to="'/novels/' + context.previous.id"
						class="_panel"
						:class="$style.navCard"
					>
						<small><i class="ti ti-chevron-left"></i> {{ t.previous }}</small>
						<strong>{{ context.previous.title }}</strong>
					</MkA>
					<span v-else></span>
					<MkA
						v-if="context.next"
						:to="'/novels/' + context.next.id"
						class="_panel"
						:class="$style.navCard"
					>
						<small>{{ t.next }} <i class="ti ti-chevron-right"></i></small>
						<strong>{{ context.next.title }}</strong>
					</MkA>
					<span v-else></span>
				</div>
				<MkButton type="routerLink" :class="$style.catalogButton" :to="bookPath(context.book.id)">
					<i class="ti ti-list"></i> {{ t.catalog }}
				</MkButton>
			</nav>
		</template>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, reactive, ref, watch } from 'vue';
import { getScrollContainer } from '@@/js/scroll.js';
import type { PageHeaderItem } from '@/types/page-header.js';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkRange from '@/components/MkRange.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { definePage } from '@/page.js';
import { bookPath, fetchChapter } from './books.js';
import type { ChapterContext } from './books.js';
import { novelBookKey, writeNovelReadProgress } from './series.js';
import {
	readGuestChapterPosition,
	readReaderPreferences,
	writeGuestChapterPosition,
	writeReaderPreferences,
} from './reader.js';

const MAX_POSITION = 10000;
const SAVE_DEBOUNCE_MS = 600;

const props = defineProps<{ novelId: string }>();
const t = i18n.ts._novels;
const context = ref<ChapterContext | null>(null);
const loading = ref(false);
const failed = ref(false);
const showSettings = ref(false);
const reader = reactive(readReaderPreferences());
const pageEl = ref<HTMLElement | null>(null);
const contentEl = ref<HTMLElement | null>(null);

let controller: AbortController | null = null;
let generation = 0;
let activeAccountId: string | null = null;
let restoring = false;
let pageActive = true;
let listening = false;
let scrollSaveTimer: number | null = null;
const pendingSaves: Array<{ chapterId: string; position: number }> = [];
let pendingRestore: { chapterId: string; position: number; run: number } | null = null;
let savingPosition = false;
let lastSavedChapterId = '';
let lastSavedPosition = -1;
let lastObservedChapterId = '';
let lastObservedPosition = -1;

const isOwner = computed(() => context.value != null && $i?.id === context.value.chapter.authorId);

const headerActions = computed<PageHeaderItem[]>(() => context.value == null ? [] : [{
	icon: 'ti ti-adjustments',
	text: t.readerSettings,
	highlighted: showSettings.value,
	handler: () => {
		showSettings.value = !showSettings.value;
	},
}]);

function clampPosition(value: number): number {
	return Math.min(MAX_POSITION, Math.max(0, Math.round(value)));
}

function currentScrollPosition(): number {
	const container = getScrollContainer(contentEl.value);
	if (container != null) {
		const max = container.scrollHeight - container.clientHeight;
		if (max <= 0) return 0;
		return clampPosition((container.scrollTop / max) * MAX_POSITION);
	}
	const max = window.document.documentElement.scrollHeight - window.innerHeight;
	if (max <= 0) return 0;
	return clampPosition((window.scrollY / max) * MAX_POSITION);
}

function setScrollPosition(position: number): void {
	const ratio = clampPosition(position) / MAX_POSITION;
	const container = getScrollContainer(contentEl.value);
	if (container != null) {
		container.scrollTop = Math.max(0, container.scrollHeight - container.clientHeight) * ratio;
	} else {
		const max = Math.max(0, window.document.documentElement.scrollHeight - window.innerHeight);
		window.scrollTo(window.scrollX, max * ratio);
	}
}

function cancelScrollSaveTimer(): void {
	if (scrollSaveTimer != null) {
		window.clearTimeout(scrollSaveTimer);
		scrollSaveTimer = null;
	}
}

async function drainSaveQueue(): Promise<void> {
	if (savingPosition) return;
	savingPosition = true;
	try {
		while (pendingSaves.length > 0) {
			const next = pendingSaves.shift()!;
			try {
				await miunoApi('miuno/books/progress/save', next);
			} catch {
				if (lastSavedChapterId === next.chapterId && lastSavedPosition === next.position) {
					lastSavedChapterId = '';
					lastSavedPosition = -1;
				}
			}
		}
	} finally {
		savingPosition = false;
	}
}

function queueServerSave(chapterId: string, position: number, force = false): void {
	if (!force && chapterId === lastSavedChapterId && position === lastSavedPosition) return;
	lastSavedChapterId = chapterId;
	lastSavedPosition = position;
	pendingSaves.push({ chapterId, position });
	void drainSaveQueue();
}

function persistPosition(chapterId: string, position: number, force = false): void {
	if (activeAccountId == null) {
		writeGuestChapterPosition(chapterId, position);
		return;
	}
	queueServerSave(chapterId, position, force);
}

function handleScroll(): void {
	if (!pageActive || restoring || context.value == null) return;
	const chapterId = context.value.chapter.id;
	const position = currentScrollPosition();
	if (chapterId === lastObservedChapterId && position === lastObservedPosition) return;
	lastObservedChapterId = chapterId;
	lastObservedPosition = position;
	cancelScrollSaveTimer();
	scrollSaveTimer = window.setTimeout(() => {
		scrollSaveTimer = null;
		persistPosition(chapterId, position);
	}, SAVE_DEBOUNCE_MS);
}

function flushProgress(): void {
	cancelScrollSaveTimer();
	if (!pageActive || restoring || context.value == null) return;
	if (($i?.id ?? null) !== activeAccountId) return;
	const chapterId = context.value.chapter.id;
	const position = chapterId === lastObservedChapterId && lastObservedPosition >= 0
		? lastObservedPosition
		: currentScrollPosition();
	lastObservedChapterId = chapterId;
	lastObservedPosition = position;
	persistPosition(chapterId, position);
}

function recordLegacyProgress(item: ChapterContext): void {
	if (activeAccountId == null || item.chapter.draft) return;
	writeNovelReadProgress(
		activeAccountId,
		novelBookKey(item.book.authorId, item.chapter.series, item.chapter.id),
		item.chapter.id,
		item.chapter.title,
	);
}

function recordOpenedChapter(item: ChapterContext, position: number): void {
	recordLegacyProgress(item);
	lastObservedChapterId = item.chapter.id;
	lastObservedPosition = position;
	persistPosition(item.chapter.id, position, true);
}

async function restoreScrollPosition(position: number, chapterId: string, run: number): Promise<number | null> {
	await nextTick();
	if (run !== generation || context.value?.chapter.id !== chapterId) return null;
	if (!pageActive) {
		if (run === generation) restoring = false;
		return null;
	}
	await new Promise<void>(resolve => window.requestAnimationFrame(() => resolve()));
	if (run !== generation || context.value?.chapter.id !== chapterId) return null;
	if (!pageActive) {
		if (run === generation) restoring = false;
		return null;
	}

	restoring = true;
	try {
		setScrollPosition(position);
		await nextTick();
	} finally {
		if (run === generation) restoring = false;
	}
	if (run !== generation || !pageActive) return null;
	const actualPosition = currentScrollPosition();
	lastObservedChapterId = chapterId;
	lastObservedPosition = actualPosition;
	return actualPosition;
}

async function load(): Promise<void> {
	flushProgress();
	controller?.abort();
	const run = ++generation;
	controller = null;
	cancelScrollSaveTimer();
	pendingRestore = null;
	restoring = true;
	context.value = null;
	loading.value = true;
	failed.value = false;

	const accountId = $i?.id ?? null;
	const current = new AbortController();
	controller = current;
	try {
		const loaded = await fetchChapter(props.novelId, current.signal);
		if (run !== generation || current.signal.aborted) return;
		context.value = loaded;
		activeAccountId = accountId;
		loading.value = false;
		const savedPosition = accountId == null
			? readGuestChapterPosition(loaded.chapter.id) ?? 0
			: loaded.progress?.position ?? 0;
		pendingRestore = {
			chapterId: loaded.chapter.id,
			position: savedPosition,
			run,
		};
		const restoredPosition = await restoreScrollPosition(savedPosition, loaded.chapter.id, run);
		if (run !== generation || context.value?.chapter.id !== loaded.chapter.id) return;
		if (restoredPosition == null) return;
		pendingRestore = null;
		recordOpenedChapter(loaded, restoredPosition);
	} catch {
		if (run !== generation || current.signal.aborted) return;
		restoring = false;
		loading.value = false;
		failed.value = true;
	} finally {
		if (run === generation && loading.value) {
			restoring = false;
			loading.value = false;
		}
	}
}

function onPageHide(): void {
	flushProgress();
}

function startPageListeners(): void {
	if (!pageActive || listening) return;
	window.addEventListener('scroll', handleScroll, { passive: true, capture: true });
	window.addEventListener('pagehide', onPageHide);
	listening = true;
}

function stopPageListeners(): void {
	if (!listening) return;
	window.removeEventListener('scroll', handleScroll, { capture: true });
	window.removeEventListener('pagehide', onPageHide);
	listening = false;
}

watch(reader, () => {
	writeReaderPreferences(reader);
});

watch([() => props.novelId, () => $i?.id], () => {
	void load();
}, { immediate: true });

startPageListeners();

onActivated(() => {
	pageActive = true;
	startPageListeners();
	const accountId = $i?.id ?? null;
	if (context.value != null && activeAccountId !== accountId) {
		void load();
		return;
	}
	const pending = pendingRestore;
	if (pending != null && context.value?.chapter.id === pending.chapterId) {
		void (async () => {
			const restoredPosition = await restoreScrollPosition(pending.position, pending.chapterId, pending.run);
			if (pendingRestore !== pending || restoredPosition == null) return;
			const current = context.value;
			if (current == null || current.chapter.id !== pending.chapterId || pending.run !== generation) return;
			pendingRestore = null;
			recordOpenedChapter(current, restoredPosition);
		})();
	} else if (context.value != null && lastObservedChapterId === context.value.chapter.id && lastObservedPosition >= 0) {
		restoring = true;
		setScrollPosition(lastObservedPosition);
		restoring = false;
	}
});

onDeactivated(() => {
	flushProgress();
	pageActive = false;
	stopPageListeners();
	cancelScrollSaveTimer();
});

onBeforeUnmount(() => {
	stopPageListeners();
	flushProgress();
	pageActive = false;
	cancelScrollSaveTimer();
	generation++;
	controller?.abort();
	context.value = null;
});

definePage(() => {
	const current = context.value;
	if (current == null) return { title: t.name, icon: 'ti ti-book' };
	return {
		title: current.book.title,
		subpageTitle: current.chapter.title,
		icon: 'ti ti-book',
	};
});
</script>

<style lang="scss" module>
.crumb {
	display: flex;
	align-items: center;
	flex-wrap: wrap;
	gap: 4px 8px;
	font-size: 0.9em;

	> i {
		color: color(from var(--MI_THEME-fg) srgb r g b / 0.4);
	}
}

.settings {
	display: flex;
	flex-direction: column;
	gap: 14px;
	padding: 16px 20px 20px;
	box-shadow: inset 0 0 0 0.5px var(--MI_THEME-divider);
}

.settingsHeader strong {
	font-size: 0.95em;
}

.settingsGrid {
	display: grid;
	grid-template-columns: repeat(3, minmax(0, 1fr));
	gap: 18px;
}

.page {
	padding: clamp(22px, 5cqi, 52px);
	overflow-wrap: anywhere;
	box-shadow: inset 0 0 0 0.5px var(--MI_THEME-divider);
}

.bookBar {
	display: flex;
	align-items: center;
	justify-content: space-between;
	flex-wrap: wrap;
	gap: 10px 14px;
	margin-bottom: 20px;
	padding-bottom: 14px;
	border-bottom: solid 0.5px var(--MI_THEME-divider);
}

.bookLink {
	display: inline-flex;
	align-items: center;
	gap: 7px;
	min-width: 0;
	color: var(--MI_THEME-accent);
	font-weight: bold;
	overflow-wrap: anywhere;

	&:hover {
		text-decoration: none;
	}
}

.bookActions {
	display: flex;
	flex-wrap: wrap;
	gap: 8px;
}

.draft {
	display: inline-block;
	margin-bottom: 8px;
	padding: 2px 8px;
	border-radius: 999px;
	color: var(--MI_THEME-accent);
	background: var(--MI_THEME-accentedBg);
	font-size: 0.78em;
}

.page h1 {
	margin: 0 0 12px;
	font-size: clamp(1.55em, 5cqi, 2.1em);
	line-height: 1.4;
}

.byline {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.68);
	font-size: 0.9em;
}

.bookDescription {
	margin: 16px 0 0;
	padding: 10px 12px;
	border-left: 2px solid var(--MI_THEME-divider);
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.68);
	font-size: 0.86em;
	line-height: 1.7;
	white-space: pre-wrap;
}

.body {
	margin-top: clamp(28px, 6cqi, 48px);
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.92);
	font-family: serif;
	overflow-wrap: anywhere;
	white-space: pre-wrap;
}

.navigation {
	display: flex;
	flex-direction: column;
	gap: 12px;
}

.navGrid {
	display: grid;
	grid-template-columns: repeat(2, minmax(0, 1fr));
	gap: 10px;
}

.navCard {
	display: flex;
	flex-direction: column;
	gap: 4px;
	min-width: 0;
	padding: 14px 16px;
	color: inherit;
	overflow-wrap: anywhere;

	&:hover {
		text-decoration: none;
		background: var(--MI_THEME-panelHighlight);
	}

	small {
		color: color(from var(--MI_THEME-fg) srgb r g b / 0.62);
	}

	strong {
		line-height: 1.45;
	}
}

.catalogButton {
	margin: 0 auto;
}

@container (max-width: 560px) {
	.settingsGrid {
		grid-template-columns: 1fr;
	}

	.navGrid {
		grid-template-columns: 1fr;
	}
}
</style>
