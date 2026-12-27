<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :actions="headerActions">
	<template #leading>
		<MkA class="_button" :class="$style.backLink" to="/novels" :aria-label="t.name" :title="t.name">
			<i class="ti ti-chevron-left"></i>
		</MkA>
	</template>
	<div
		ref="pageEl"
		class="_spacer"
		:style="{ '--MI_SPACER-w': reader.width + 'px' }"
	>
		<MkLoading v-if="loading"/>
		<MkError v-else-if="failed" @retry="load"/>
		<template v-else-if="context">
			<div v-if="readingPosition > 0" :class="$style.progressRail" aria-hidden="true">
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

				<article ref="contentEl" class="_selectable" :class="[$style.page, $style['font_' + reader.fontFamily]]">
					<header :class="$style.chapterHeader">
						<div v-if="context.chapter.draft" :class="$style.draft">{{ i18n.ts.draft }}</div>
						<h1>{{ context.chapter.title }}</h1>
						<div :class="$style.byline">
							<NovelAuthor class="_link" :class="$style.author" :username="context.chapter.username"/>
							<span :class="$style.metaDivider" aria-hidden="true">·</span>
							<span :class="$style.wordCount">{{ chapterLength.toLocaleString() }} {{ t.characters }}</span>
						</div>
					</header>
					<div
						:class="[
							$style.body,
							$style['align_' + reader.textAlign],
							{ [$style.indented]: reader.paragraphIndent },
						]"
						:style="bodyStyle"
					>
						<p v-for="(paragraph, index) in paragraphs" :key="index">
							<MkMfm
								v-memo="[paragraph, prefer.s.advancedMfm, prefer.s.animatedMfm]"
								:text="paragraph"
							/>
						</p>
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

	<Teleport to="body">
		<Transition
			:enterActiveClass="prefer.s.animation ? $style.settingsDrawerEnterActive : ''"
			:leaveActiveClass="prefer.s.animation ? $style.settingsDrawerLeaveActive : ''"
			:enterFromClass="prefer.s.animation ? $style.settingsDrawerEnterFrom : ''"
			:leaveToClass="prefer.s.animation ? $style.settingsDrawerLeaveTo : ''"
		>
			<div v-if="showCatalog && context" :class="$style.settingsOverlay" @click.self="showCatalog = false">
				<aside :class="$style.settingsPanel" role="dialog" aria-modal="true" :aria-label="t.catalog">
					<header :class="$style.settingsHeader">
						<div :class="$style.catalogHeaderText">
							<strong><i class="ti ti-list"></i> {{ t.catalog }}</strong>
							<span :class="$style.catalogBookTitle">{{ context.book.title }}</span>
						</div>
						<button class="_button" :class="$style.settingsClose" :aria-label="i18n.ts.close" @click="showCatalog = false">
							<i class="ti ti-x"></i>
						</button>
					</header>

					<div :class="$style.catalogBody">
						<MkLoading v-if="catalogLoading && catalogChapters.length === 0"/>
						<MkResult v-else-if="catalogFailed && catalogChapters.length === 0" type="error" :text="t.loadError">
							<MkButton primary rounded @click="fetchCatalogPage(context.book.id)">
								<i class="ti ti-refresh"></i> {{ i18n.ts.retry }}
							</MkButton>
						</MkResult>
						<div v-else :class="$style.catalogList">
							<MkA
								v-for="chapter in catalogChapters"
								:key="chapter.id"
								:to="'/novels/' + chapter.id"
								class="_button"
								:class="[$style.catalogItem, { [$style.catalogItemActive]: chapter.id === context.chapter.id }]"
								:aria-current="chapter.id === context.chapter.id ? 'page' : undefined"
								@click="showCatalog = false"
							>
								<span :class="$style.catalogItemTitle">
									{{ chapter.title }}
									<small v-if="chapter.draft" :class="$style.catalogBadge">{{ i18n.ts.draft }}</small>
								</span>
								<small v-if="chapter.excerpt" :class="$style.catalogExcerpt">{{ chapter.excerpt }}</small>
								<small :class="$style.catalogMeta">{{ chapter.length.toLocaleString() }} {{ t.characters }}</small>
							</MkA>
							<MkLoading v-if="catalogLoading"/>
							<MkInfo v-else-if="catalogFailed" warn>
								<div :class="$style.catalogErrorRow">
									<span>{{ t.loadError }}</span>
									<MkButton small @click="fetchCatalogPage(context.book.id)">{{ i18n.ts.retry }}</MkButton>
								</div>
							</MkInfo>
							<MkButton v-else-if="catalogMore" full @click="fetchCatalogPage(context.book.id)">
								<i class="ti ti-chevron-down"></i> {{ i18n.ts.loadMore }}
							</MkButton>
						</div>
					</div>
				</aside>
			</div>
		</Transition>
	</Teleport>

	<Teleport to="body">
		<Transition
			:enterActiveClass="prefer.s.animation ? $style.settingsDrawerEnterActive : ''"
			:leaveActiveClass="prefer.s.animation ? $style.settingsDrawerLeaveActive : ''"
			:enterFromClass="prefer.s.animation ? $style.settingsDrawerEnterFrom : ''"
			:leaveToClass="prefer.s.animation ? $style.settingsDrawerLeaveTo : ''"
		>
			<div v-if="showSettings" :class="$style.settingsOverlay" @click.self="showSettings = false">
				<aside :class="$style.settingsPanel" role="dialog" aria-modal="true" :aria-label="t.readerSettings">
					<header :class="$style.settingsHeader">
						<strong><i class="ti ti-adjustments"></i> {{ t.readerSettings }}</strong>
						<button class="_button" :class="$style.settingsClose" :aria-label="i18n.ts.close" @click="showSettings = false">
							<i class="ti ti-x"></i>
						</button>
					</header>

					<div :class="$style.settingsBody">
						<section :class="$style.settingsSection">
							<div :class="$style.sectionTitle">{{ t.readerFont }}</div>
							<div :class="$style.optionRow">
								<button
									v-for="option in fontOptions"
									:key="option.value"
									class="_button"
									:class="[
										$style.optionButton,
										$style['font_' + option.value],
										{ [$style.optionActive]: reader.fontFamily === option.value },
									]"
									:aria-pressed="reader.fontFamily === option.value"
									@click="reader.fontFamily = option.value"
								>
									<span :class="$style.fontPreview">{{ option.label }}</span>
								</button>
							</div>
						</section>

						<section :class="$style.settingsSection">
							<div :class="$style.sectionTitle">{{ t.readerLayout }}</div>
							<div :class="$style.settingRows">
								<div :class="$style.settingRow">
									<span :class="$style.settingLabel">{{ t.fontSize }}</span>
									<div :class="$style.stepper">
										<button class="_button" :class="$style.stepperButton" :disabled="reader.fontSize <= 14" :aria-label="`- ${t.fontSize}`" @click="stepSetting('fontSize', -1, 14, 32)">
											<i class="ti ti-minus"></i>
										</button>
										<span :class="$style.stepperValue">{{ reader.fontSize }} px</span>
										<button class="_button" :class="$style.stepperButton" :disabled="reader.fontSize >= 32" :aria-label="`+ ${t.fontSize}`" @click="stepSetting('fontSize', 1, 14, 32)">
											<i class="ti ti-plus"></i>
										</button>
									</div>
								</div>
								<div :class="$style.settingRow">
									<span :class="$style.settingLabel">{{ t.lineHeight }}</span>
									<div :class="$style.stepper">
										<button class="_button" :class="$style.stepperButton" :disabled="reader.lineHeight <= 1.4" :aria-label="`- ${t.lineHeight}`" @click="stepSetting('lineHeight', -0.1, 1.4, 3)">
											<i class="ti ti-minus"></i>
										</button>
										<span :class="$style.stepperValue">{{ reader.lineHeight.toFixed(1) }}</span>
										<button class="_button" :class="$style.stepperButton" :disabled="reader.lineHeight >= 3" :aria-label="`+ ${t.lineHeight}`" @click="stepSetting('lineHeight', 0.1, 1.4, 3)">
											<i class="ti ti-plus"></i>
										</button>
									</div>
								</div>
								<div :class="$style.settingRow">
									<span :class="$style.settingLabel">{{ t.letterSpacing }}</span>
									<div :class="$style.stepper">
										<button class="_button" :class="$style.stepperButton" :disabled="reader.letterSpacing <= 0" :aria-label="`- ${t.letterSpacing}`" @click="stepSetting('letterSpacing', -0.01, 0, 0.15)">
											<i class="ti ti-minus"></i>
										</button>
										<span :class="$style.stepperValue">{{ reader.letterSpacing.toFixed(2) }} em</span>
										<button class="_button" :class="$style.stepperButton" :disabled="reader.letterSpacing >= 0.15" :aria-label="`+ ${t.letterSpacing}`" @click="stepSetting('letterSpacing', 0.01, 0, 0.15)">
											<i class="ti ti-plus"></i>
										</button>
									</div>
								</div>
								<div :class="$style.settingRow">
									<span :class="$style.settingLabel">{{ t.paragraphSpacing }}</span>
									<div :class="$style.stepper">
										<button class="_button" :class="$style.stepperButton" :disabled="reader.paragraphSpacing <= 0" :aria-label="`- ${t.paragraphSpacing}`" @click="stepSetting('paragraphSpacing', -0.1, 0, 1.5)">
											<i class="ti ti-minus"></i>
										</button>
										<span :class="$style.stepperValue">{{ reader.paragraphSpacing.toFixed(1) }} em</span>
										<button class="_button" :class="$style.stepperButton" :disabled="reader.paragraphSpacing >= 1.5" :aria-label="`+ ${t.paragraphSpacing}`" @click="stepSetting('paragraphSpacing', 0.1, 0, 1.5)">
											<i class="ti ti-plus"></i>
										</button>
									</div>
								</div>
								<div :class="$style.settingRow">
									<span :class="$style.settingLabel">{{ t.readingWidth }}</span>
									<div :class="$style.stepper">
										<button class="_button" :class="$style.stepperButton" :disabled="reader.width <= 560" :aria-label="`- ${t.readingWidth}`" @click="stepSetting('width', -60, 560, 1100)">
											<i class="ti ti-minus"></i>
										</button>
										<span :class="$style.stepperValue">{{ reader.width }} px</span>
										<button class="_button" :class="$style.stepperButton" :disabled="reader.width >= 1100" :aria-label="`+ ${t.readingWidth}`" @click="stepSetting('width', 60, 560, 1100)">
											<i class="ti ti-plus"></i>
										</button>
									</div>
								</div>
							</div>
						</section>

						<section :class="$style.settingsSection">
							<div :class="$style.sectionTitle">{{ t.readerParagraph }}</div>
							<div :class="$style.optionRow">
								<button
									v-for="option in alignOptions"
									:key="option.value"
									class="_button"
									:class="[$style.optionButton, { [$style.optionActive]: reader.textAlign === option.value }]"
									:aria-pressed="reader.textAlign === option.value"
									@click="reader.textAlign = option.value"
								>
									{{ option.label }}
								</button>
							</div>
							<div :class="$style.switchRow">
								<MkSwitch v-model="reader.paragraphIndent">
									<template #label>{{ t.paragraphIndent }}</template>
									<template #caption>{{ t.paragraphIndentDescription }}</template>
								</MkSwitch>
							</div>
						</section>
					</div>

					<footer :class="$style.settingsFooter">
						<MkButton full @click="resetReaderSettings">
							<i class="ti ti-refresh"></i> {{ t.resetSettings }}
						</MkButton>
					</footer>
				</aside>
			</div>
		</Transition>
	</Teleport>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, onMounted, reactive, ref, watch } from 'vue';
import { getScrollContainer } from '@@/js/scroll.js';
import type { PageHeaderItem } from '@/types/page-header.js';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkMfm from '@/components/global/MkMfm.js';
import MkResult from '@/components/global/MkResult.vue';
import MkSwitch from '@/components/MkSwitch.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { prefer } from '@/preferences.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { definePage } from '@/page.js';
import NovelAuthor from './NovelAuthor.vue';
import { BOOK_PAGE_SIZE, bookPath, fetchBookChapters, fetchChapter } from './books.js';
import type { BookChapter, ChapterContext } from './books.js';
import { novelBookKey, writeNovelReadProgress } from './series.js';
import {
	DEFAULT_READER_PREFERENCES,
	readGuestChapterPosition,
	readReaderPreferences,
	writeGuestChapterPosition,
	writeReaderPreferences,
} from './reader.js';
import type { ReaderFont, ReaderTextAlign } from './reader.js';

const MAX_POSITION = 10000;
const SAVE_DEBOUNCE_MS = 600;

const props = defineProps<{ novelId: string }>();
const t = i18n.ts._novels;
const context = ref<ChapterContext | null>(null);
const loading = ref(false);
const failed = ref(false);
const showSettings = ref(false);
const showCatalog = ref(false);
const catalogChapters = ref<BookChapter[]>([]);
const catalogLoading = ref(false);
const catalogFailed = ref(false);
const catalogMore = ref(false);
const readingPosition = ref(0);
const reader = reactive(readReaderPreferences());
const pageEl = ref<HTMLElement | null>(null);
const contentEl = ref<HTMLElement | null>(null);

const fontOptions = computed<{ value: ReaderFont; label: string }[]>(() => [
	{ value: 'serif', label: t.readerFontSerif },
	{ value: 'sans', label: t.readerFontSans },
	{ value: 'kai', label: t.readerFontKai },
	{ value: 'rounded', label: t.readerFontRounded },
]);
const alignOptions = computed<{ value: ReaderTextAlign; label: string }[]>(() => [
	{ value: 'start', label: t.textAlignStart },
	{ value: 'justify', label: t.textAlignJustify },
]);
const paragraphs = computed(() => {
	const body = context.value?.chapter.body;
	if (body == null || body === '') return [];
	return body.split(/\r?\n\s*\r?\n/).map(paragraph => paragraph.trim()).filter(paragraph => paragraph !== '');
});
const bodyStyle = computed(() => ({
	fontSize: `${reader.fontSize}px`,
	lineHeight: String(reader.lineHeight),
	letterSpacing: `${reader.letterSpacing}em`,
	'--novel-paragraph-gap': `${reader.paragraphSpacing}em`,
}));

type NumericReaderSetting = 'fontSize' | 'lineHeight' | 'letterSpacing' | 'paragraphSpacing' | 'width';

function stepSetting(key: NumericReaderSetting, delta: number, min: number, max: number): void {
	const next = Math.round((reader[key] + delta) * 100) / 100;
	reader[key] = Math.min(max, Math.max(min, next));
}

function resetReaderSettings(): void {
	Object.assign(reader, DEFAULT_READER_PREFERENCES);
}

let controller: AbortController | null = null;
let generation = 0;
let catalogController: AbortController | null = null;
let catalogGeneration = 0;
let catalogBookId = '';
let catalogCursor: string | undefined;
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

const headerActions = computed<PageHeaderItem[]>(() => context.value == null ? [] : [
	{
		icon: 'ti ti-list',
		text: t.catalog,
		highlighted: showCatalog.value,
		handler: toggleCatalog,
	},
	{
		icon: 'ti ti-adjustments',
		text: t.readerSettings,
		highlighted: showSettings.value,
		handler: () => {
			showSettings.value = !showSettings.value;
			if (showSettings.value) showCatalog.value = false;
		},
	},
]);

async function fetchCatalogPage(bookId: string): Promise<void> {
	if (catalogLoading.value) return;
	if (catalogBookId !== bookId) {
		catalogGeneration++;
		catalogController?.abort();
		catalogChapters.value = [];
		catalogCursor = undefined;
		catalogMore.value = false;
		catalogBookId = bookId;
	}
	const run = catalogGeneration;
	const current = new AbortController();
	catalogController = current;
	catalogLoading.value = true;
	catalogFailed.value = false;
	try {
		const batch = await fetchBookChapters(bookId, catalogCursor, current.signal);
		if (run !== catalogGeneration || current.signal.aborted) return;
		const known = new Set(catalogChapters.value.map(chapter => chapter.id));
		catalogChapters.value.push(...batch.filter(chapter => !known.has(chapter.id)));
		catalogCursor = batch.at(-1)?.id ?? catalogCursor;
		catalogMore.value = batch.length === BOOK_PAGE_SIZE;
	} catch {
		if (run === catalogGeneration && !current.signal.aborted) catalogFailed.value = true;
	} finally {
		if (run === catalogGeneration) catalogLoading.value = false;
	}
}

function toggleCatalog(): void {
	showCatalog.value = !showCatalog.value;
	if (!showCatalog.value) return;
	showSettings.value = false;
	const bookId = context.value?.book.id;
	if (bookId == null) return;
	if (catalogBookId !== bookId) {
		void fetchCatalogPage(bookId);
	} else if (catalogChapters.value.length === 0 && !catalogLoading.value) {
		void fetchCatalogPage(bookId);
	}
}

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

function onGlobalKeydown(ev: KeyboardEvent): void {
	if (ev.key !== 'Escape') return;
	if (showSettings.value) showSettings.value = false;
	if (showCatalog.value) showCatalog.value = false;
}

onMounted(() => {
	window.addEventListener('keydown', onGlobalKeydown);
});

onBeforeUnmount(() => {
	window.removeEventListener('keydown', onGlobalKeydown);
	stopPageListeners();
	flushProgress();
	pageActive = false;
	cancelScrollSaveTimer();
	generation++;
	controller?.abort();
	catalogGeneration++;
	catalogController?.abort();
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

.backLink {
	display: grid;
	flex-shrink: 0;
	place-items: center;
	width: calc(var(--height, 40px) - 8px);
	height: var(--height, 40px);
	border-radius: 8px;
	overflow: clip;
	color: inherit;

	&:hover {
		background: var(--MI_THEME-panelHighlight);
		text-decoration: none;
	}

	&:focus-visible {
		outline: none;
		box-shadow: inset 0 0 0 2px var(--MI_THEME-focus);
	}
}

.ownerActions {
	display: flex;
	flex-shrink: 0;
	gap: 2px;
}

.settingsOverlay {
	position: fixed;
	inset: 0;
	z-index: 1000;
	display: flex;
	justify-content: flex-end;
	background: var(--MI_THEME-modalBg);
}

.settingsPanel {
	display: flex;
	flex-direction: column;
	width: min(320px, 92vw);
	height: 100%;
	min-height: 0;
	background: var(--MI-paper), var(--MI_THEME-bg);
	color: var(--MI_THEME-fg);
	border-left: solid 0.5px var(--MI_THEME-divider);
	box-shadow: -12px 0 32px -20px rgb(0 0 0 / 0.5);
}

.settingsHeader {
	display: flex;
	flex-shrink: 0;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
	padding: 12px 14px 12px 18px;
	border-bottom: solid 0.5px var(--MI_THEME-divider);
	font-size: 0.95em;

	strong {
		display: inline-flex;
		align-items: center;
		gap: 6px;
	}
}

.settingsClose {
	display: grid;
	flex-shrink: 0;
	place-items: center;
	width: 32px;
	height: 32px;
	border-radius: 8px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 70%, transparent);

	&:hover {
		background: var(--MI_THEME-panelHighlight);
		color: var(--MI_THEME-fg);
	}
}

.settingsBody {
	flex: 1;
	min-height: 0;
	padding: 14px 16px;
	overflow: auto;
	overscroll-behavior: contain;
}

.settingsSection {
	& + & {
		margin-top: 16px;
		padding-top: 16px;
		border-top: solid 0.5px var(--MI_THEME-divider);
	}
}

.sectionTitle {
	margin-bottom: 8px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 58%, transparent);
	font-size: 0.78em;
	font-weight: 700;
	letter-spacing: 0.05em;
}

.optionRow {
	display: flex;
	flex-wrap: wrap;
	gap: 5px;
}

.optionButton {
	padding: 5px 11px;
	border: solid 1px var(--MI_THEME-divider);
	border-radius: 999px;
	color: inherit;
	font-size: 0.86em;
	line-height: 1.4;

	&:hover {
		background: var(--MI_THEME-panelHighlight);
	}
}

.optionActive {
	border-color: var(--MI_THEME-accent);
	color: var(--MI_THEME-accent);
	background: var(--MI_THEME-accentedBg);
	box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--MI_THEME-accent) 35%, transparent);
}

.fontPreview {
	display: inline-block;
	max-width: 4.5em;
	overflow: hidden;
	font-family: var(--novel-reading-font);
	text-overflow: ellipsis;
	white-space: nowrap;
}

.settingRows {
	display: flex;
	flex-direction: column;
	gap: 8px;
}

.settingRow {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 10px;
	min-height: 32px;
}

.settingLabel {
	font-size: 0.86em;
	color: color-mix(in srgb, var(--MI_THEME-fg) 78%, transparent);
}

.stepper {
	display: inline-flex;
	flex-shrink: 0;
	align-items: center;
	padding: 2px;
	border: solid 0.5px var(--MI_THEME-divider);
	border-radius: 8px;
	background: color-mix(in srgb, var(--MI_THEME-fg) 5%, transparent);
}

.stepperButton {
	display: grid;
	place-items: center;
	width: 26px;
	height: 26px;
	border-radius: 6px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 72%, transparent);
	font-size: 0.82em;

	&:hover:not(:disabled) {
		background: var(--MI_THEME-panelHighlight);
		color: var(--MI_THEME-fg);
	}

	&:disabled {
		opacity: 0.28;
		cursor: default;
	}
}

.stepperValue {
	min-width: 58px;
	padding: 0 2px;
	font-size: 0.82em;
	font-variant-numeric: tabular-nums;
	text-align: center;
	white-space: nowrap;
}

.switchRow {
	margin-top: 10px;
}

.settingsFooter {
	flex-shrink: 0;
	padding: 10px 16px calc(10px + env(safe-area-inset-bottom, 0px));
	border-top: solid 0.5px var(--MI_THEME-divider);
}

.catalogHeaderText {
	display: flex;
	flex-direction: column;
	gap: 2px;
	min-width: 0;
}

.catalogBookTitle {
	overflow: hidden;
	color: color-mix(in srgb, var(--MI_THEME-fg) 58%, transparent);
	font-size: 0.82em;
	text-overflow: ellipsis;
	white-space: nowrap;
}

.catalogBody {
	flex: 1;
	min-height: 0;
	padding: 8px 10px 14px;
	overflow: auto;
	overscroll-behavior: contain;
}

.catalogList {
	display: flex;
	flex-direction: column;
	gap: 2px;
}

.catalogItem {
	display: flex;
	flex-direction: column;
	gap: 3px;
	min-width: 0;
	padding: 10px 12px;
	border-radius: 9px;
	color: inherit;
	text-align: left;

	&:hover {
		background: var(--MI_THEME-panelHighlight);
		text-decoration: none;
	}
}

.catalogItemActive {
	background: var(--MI_THEME-accentedBg);
	color: var(--MI_THEME-accent);
	box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--MI_THEME-accent) 35%, transparent);
}

.catalogItemTitle {
	display: flex;
	align-items: baseline;
	flex-wrap: wrap;
	gap: 4px 6px;
	font-size: 0.94em;
	font-weight: 600;
	line-height: 1.45;
}

.catalogBadge {
	padding: 1px 6px;
	border-radius: 999px;
	background: var(--MI_THEME-accentedBg);
	color: var(--MI_THEME-accent);
	font-size: 0.72em;
	font-weight: 600;
}

.catalogExcerpt {
	display: -webkit-box;
	overflow: hidden;
	color: color-mix(in srgb, var(--MI_THEME-fg) 62%, transparent);
	font-size: 0.8em;
	line-height: 1.55;
	-webkit-box-orient: vertical;
	-webkit-line-clamp: 2;
}

.catalogMeta {
	color: color-mix(in srgb, var(--MI_THEME-fg) 50%, transparent);
	font-size: 0.75em;
	font-variant-numeric: tabular-nums;
}

.catalogErrorRow {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 10px;
}

.settingsDrawerEnterActive,
.settingsDrawerLeaveActive {
	transition: background 220ms ease-out;

	> .settingsPanel {
		transition: transform 220ms ease-out;
	}
}

.settingsDrawerEnterFrom,
.settingsDrawerLeaveTo {
	background: transparent;

	> .settingsPanel {
		transform: translateX(100%);
	}
}

.font_serif {
	--novel-reading-font: "Noto Serif CJK SC", "Source Han Serif SC", "Songti SC", "STSong", "SimSun", "Noto Serif CJK JP", "Hiragino Mincho ProN", "Yu Mincho", "Noto Serif CJK KR", Georgia, serif;
}

.font_sans {
	--novel-reading-font: "Noto Sans CJK SC", "Source Han Sans SC", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans CJK JP", system-ui, sans-serif;
}

.font_kai {
	--novel-reading-font: "Kaiti SC", "STKaiti", "KaiTi", "Noto Serif CJK SC", "Songti SC", serif;
}

.font_rounded {
	--novel-reading-font: "Hiragino Maru Gothic ProN", "YouYuan", "幼圆", "PingFang SC", "Noto Sans CJK SC", sans-serif;
}

.page {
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
	--novel-author-avatar: 18px;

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
	overflow-wrap: anywhere;

	> p {
		margin: 0 0 var(--novel-paragraph-gap, 0.8em);
	}

	> p:last-child {
		margin-bottom: 0;
	}

	:global(pre),
	:global(.mfm-math-block) {
		max-width: 100%;
		overflow-x: auto;
	}
}

.align_start {
	text-align: start;
}

.align_justify {
	text-align: justify;
	text-justify: inter-ideograph;
}

.indented > p {
	text-indent: 2em;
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

	.settingsDrawerEnterActive,
	.settingsDrawerLeaveActive {
		transition: none;

		> .settingsPanel {
			transition: none;
		}
	}
}
</style>
