<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :actions="headerActions">
	<div
		ref="pageEl"
		class="_spacer"
		:style="{ '--MI_SPACER-w': reader.width + 'px' }"
	>
		<MkLoading v-if="loading"/>
		<MkError v-else-if="failed" @retry="load"/>
		<template v-else-if="context">
			<div :class="$style.progressRail" aria-hidden="true">
				<span
					:class="$style.progressTrack"
				>
					<span
						:class="$style.progressBar"
						:style="{ transform: `scaleX(${readingProgress})` }"
					></span>
				</span>
			</div>

			<div class="_gaps">
				<nav :class="$style.topNav" :aria-label="t.catalog">
					<div :class="$style.topNavPrimary">
						<MkA class="_link" :class="$style.backLink" to="/novels">
							<i class="ti ti-chevron-left"></i>
							<span>{{ t.name }}</span>
						</MkA>
						<span :class="$style.navDivider" aria-hidden="true"></span>
						<MkA
							class="_link"
							:class="$style.catalogLink"
							:to="bookPath(context.book.id)"
							:title="t.catalog"
						>
							<i class="ti ti-list"></i>
							<span>{{ t.catalog }}</span>
						</MkA>
					</div>
					<div v-if="isOwner" :class="$style.ownerActions">
						<MkButton
							small
							transparent
							iconOnly
							type="routerLink"
							:to="'/novels/' + context.chapter.id + '/edit'"
							:aria-label="t.editChapter"
							:title="t.editChapter"
						>
							<i class="ti ti-pencil"></i>
						</MkButton>
						<MkButton
							small
							transparent
							iconOnly
							type="routerLink"
							:to="bookPath(context.book.id) + '/chapters/new'"
							:aria-label="t.addChapter"
							:title="t.addChapter"
						>
							<i class="ti ti-pencil-plus"></i>
						</MkButton>
					</div>
				</nav>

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

				<article ref="contentEl" class="_selectable" :class="$style.page">
					<header :class="$style.chapterHeader">
						<div v-if="context.chapter.draft" :class="$style.draft">{{ i18n.ts.draft }}</div>
						<h1>{{ context.chapter.title }}</h1>
						<div :class="$style.byline">
							<MkA class="_link" :class="$style.author" :to="'/@' + context.chapter.username">
								<i class="ti ti-user"></i>
								<span>@{{ context.chapter.username }}</span>
							</MkA>
							<span :class="$style.metaDivider" aria-hidden="true">·</span>
							<span :class="$style.wordCount">{{ chapterLength.toLocaleString() }} {{ t.characters }}</span>
						</div>
					</header>
					<div
						:class="$style.body"
						:style="{ fontSize: reader.fontSize + 'px', lineHeight: reader.lineHeight }"
					>
						<MkMfm
							v-if="context.chapter.body !== ''"
							v-memo="[context.chapter.body, prefer.s.advancedMfm, prefer.s.animatedMfm]"
							:text="context.chapter.body"
						/>
					</div>
				</article>

				<nav v-if="context.previous || context.next" :class="$style.navigation" :aria-label="t.catalog">
					<div :class="$style.navGrid">
						<MkA
							v-if="context.previous"
							:to="'/novels/' + context.previous.id"
							:class="$style.navCard"
						>
							<span :class="$style.navDirection"><i class="ti ti-chevron-left"></i> {{ t.previous }}</span>
							<strong>{{ context.previous.title }}</strong>
						</MkA>
						<MkA
							v-if="context.next"
							:to="'/novels/' + context.next.id"
							:class="[$style.navCard, $style.navNext, { [$style.navNextSolo]: !context.previous }]"
						>
							<span :class="$style.navDirection">{{ t.next }} <i class="ti ti-chevron-right"></i></span>
							<strong>{{ context.next.title }}</strong>
						</MkA>
					</div>
				</nav>
			</div>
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
import MkMfm from '@/components/global/MkMfm.js';
import MkRange from '@/components/MkRange.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { prefer } from '@/preferences.js';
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
const readingPosition = ref(0);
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
const chapterLength = computed(() => context.value == null ? 0 : Array.from(context.value.chapter.body).length);
const readingProgress = computed(() => clampPosition(readingPosition.value) / MAX_POSITION);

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
	readingPosition.value = position;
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
	readingPosition.value = actualPosition;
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
	readingPosition.value = 0;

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
		readingPosition.value = lastObservedPosition;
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
		icon: 'ti ti-book',
	};
});
</script>

<style lang="scss" module>
.progressRail {
	position: sticky;
	top: calc(var(--MI-stickyTop, 0px) + 4px);
	z-index: 4;
	height: 0;
	pointer-events: none;
}

.progressTrack {
	display: block;
	height: 2px;
	background: color-mix(in srgb, var(--MI_THEME-accent) 12%, transparent);
	transform: translateY(-4px);
}

.progressBar {
	display: block;
	height: 100%;
	background: var(--MI_THEME-accent);
	box-shadow: 0 0 6px color-mix(in srgb, var(--MI_THEME-accent) 35%, transparent);
	transform-origin: left center;
	transition: transform 80ms linear;
}

.topNav {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 10px;
	min-width: 0;
	padding: 0 2px;
}

.topNavPrimary {
	display: flex;
	flex: 1;
	align-items: center;
	gap: 8px;
	min-width: 0;
}

.topNav .backLink,
.topNav .catalogLink {
	color: color-mix(in srgb, var(--MI_THEME-fg) 70%, transparent);

	&:hover {
		color: var(--MI_THEME-accent);
		text-decoration: none;
	}
}

.backLink {
	display: inline-flex;
	flex: 0 0 auto;
	align-items: center;
	gap: 2px;
	font-size: 0.9em;
	white-space: nowrap;
}

.navDivider {
	flex-shrink: 0;
	width: 1px;
	height: 16px;
	background: var(--MI_THEME-divider);
}

.catalogLink {
	display: inline-flex;
	align-items: center;
	gap: 6px;
	min-width: 0;
	font-size: 0.9em;
	font-weight: 600;

	> i {
		flex-shrink: 0;
	}

	> span {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
}

.ownerActions {
	display: flex;
	flex-shrink: 0;
	gap: 2px;
}

.settings {
	overflow: clip;
}

.settingsHeader {
	padding: 12px 16px;
	border-bottom: solid 0.5px var(--MI_THEME-divider);
	font-size: 0.95em;

	strong {
		display: inline-flex;
		align-items: center;
		gap: 6px;
	}
}

.settingsGrid {
	display: grid;
	grid-template-columns: repeat(3, minmax(0, 1fr));
	gap: 18px;
	padding: 16px;
}

.page {
	--novel-reading-font: "Noto Serif CJK SC", "Source Han Serif SC", "Songti SC", "STSong", "SimSun", "Noto Serif CJK JP", "Hiragino Mincho ProN", "Yu Mincho", "Noto Serif CJK KR", Georgia, serif;

	min-width: 0;
	padding: clamp(8px, 2.5cqi, 20px) 0 clamp(24px, 6cqi, 56px);
	overflow-wrap: anywhere;
}

.chapterHeader {
	min-width: 0;
}

.draft {
	display: inline-flex;
	align-items: center;
	margin-bottom: 12px;
	padding: 2px 8px;
	border-radius: 999px;
	color: var(--MI_THEME-accent);
	background: var(--MI_THEME-accentedBg);
	font-size: 0.78em;
	font-weight: 600;
}

.page h1 {
	margin: 0;
	color: var(--MI_THEME-fg);
	font-family: var(--novel-reading-font);
	font-size: clamp(1.65em, 5.8cqi, 2.45em);
	font-weight: 700;
	line-height: 1.32;
	letter-spacing: -0.015em;
	text-wrap: balance;
}

.byline {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 6px 9px;
	margin-top: 14px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 64%, transparent);
	font-size: 0.86em;
}

.author {
	display: inline-flex;
	align-items: center;
	gap: 4px;
	min-width: 0;
	color: color-mix(in srgb, var(--MI_THEME-fg) 72%, transparent);
	overflow-wrap: anywhere;

	&:hover {
		color: var(--MI_THEME-accent);
	}
}

.metaDivider {
	color: color-mix(in srgb, var(--MI_THEME-fg) 34%, transparent);
}

.wordCount {
	font-variant-numeric: tabular-nums;
}

.body {
	margin-top: clamp(28px, 6cqi, 48px);
	max-width: 100%;
	min-width: 0;
	color: color-mix(in srgb, var(--MI_THEME-fg) 92%, transparent);
	font-family: var(--novel-reading-font);
	font-weight: 400;
	letter-spacing: 0.01em;
	overflow-wrap: anywhere;

	:global(pre),
	:global(.mfm-math-block) {
		max-width: 100%;
		overflow-x: auto;
	}
}

.navigation {
	display: flex;
	flex-direction: column;
	gap: 12px;
	padding-top: 4px;
	border-top: solid 0.5px var(--MI_THEME-divider);
}

.navGrid {
	display: grid;
	grid-template-columns: repeat(2, minmax(0, 1fr));
	gap: 16px;
}

.navCard {
	display: flex;
	flex-direction: column;
	gap: 6px;
	min-width: 0;
	min-height: 56px;
	padding: 10px 0;
	color: inherit;
	overflow-wrap: anywhere;

	&:hover {
		text-decoration: none;
		color: var(--MI_THEME-accent);
	}

	strong {
		font-size: 0.94em;
		font-weight: 600;
		line-height: 1.45;
	}
}

.navDirection {
	display: inline-flex;
	align-items: center;
	gap: 4px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 62%, transparent);
	font-size: 0.8em;
}

.navNext {
	align-items: flex-end;
	text-align: right;
}

.navNextSolo {
	grid-column: 2;
}

@container (max-width: 560px) {
	.settingsGrid {
		grid-template-columns: 1fr;
		gap: 14px;
		padding: 14px 16px;
	}

	.navGrid {
		grid-template-columns: 1fr;
		gap: 0;
	}

	.navNextSolo {
		grid-column: auto;
	}

	.navCard + .navCard {
		margin-top: 4px;
		padding-top: 16px;
		border-top: solid 0.5px var(--MI_THEME-divider);
	}

	.page {
		padding: 8px 0 28px;
	}
}

@media (prefers-reduced-motion: reduce) {
	.progressBar {
		transition: none;
	}
}
</style>
