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
		:style="{ '--MI_SPACER-w': (reader.width + (showComments ? 380 : 0)) + 'px' }"
	>
		<MkLoading v-if="loading"/>
		<MkError v-else-if="failed" @retry="load"/>
		<template v-else-if="context">
			<div :class="[$style.readerLayout, { [$style.readerLayoutWithSidebar]: showComments }]">
				<div :class="$style.readerMain">
					<div v-if="showSearch" :class="$style.searchBar" role="search">
						<div :class="$style.searchField">
							<i class="ti ti-search" :class="$style.searchIcon" aria-hidden="true"></i>
							<input
								ref="searchInput"
								v-model="searchQuery"
								type="search"
								:class="$style.searchInput"
								:placeholder="t.searchPlaceholder"
								:aria-label="t.searchPlaceholder"
								enterkeyhint="search"
								autocomplete="off"
								spellcheck="false"
								@keydown="onSearchKeydown"
							/>
							<span v-if="searchQuery.trim() !== ''" :class="$style.searchCount" role="status" aria-live="polite">
								{{ searchStatus }}
							</span>
							<button
								v-if="searchQuery !== ''"
								type="button"
								class="_button"
								:class="$style.searchIconButton"
								:aria-label="t.searchClear"
								:title="t.searchClear"
								@click="clearSearchQuery"
							>
								<i class="ti ti-x"></i>
							</button>
						</div>
						<button
							type="button"
							class="_button"
							:class="$style.searchNavButton"
							:disabled="searchMatchCount === 0"
							:aria-label="t.searchPrevious"
							:title="t.searchPrevious"
							@click="stepSearchMatch(-1)"
						>
							<i class="ti ti-chevron-up"></i>
						</button>
						<button
							type="button"
							class="_button"
							:class="$style.searchNavButton"
							:disabled="searchMatchCount === 0"
							:aria-label="t.searchNext"
							:title="t.searchNext"
							@click="stepSearchMatch(1)"
						>
							<i class="ti ti-chevron-down"></i>
						</button>
						<button
							type="button"
							class="_button"
							:class="$style.searchNavButton"
							:aria-label="i18n.ts.close"
							:title="i18n.ts.close"
							@click="closeSearch"
						>
							<i class="ti ti-x"></i>
						</button>
					</div>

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

						<article ref="contentEl" class="_selectable" :class="[$style.page, $style['defaultFont_' + reader.defaultFont], $style['cjkFont_' + reader.cjkFont]]">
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
								ref="bodyEl"
								:class="[
									$style.body,
									$style['align_' + reader.textAlign],
									{
										[$style.indented]: reader.paragraphIndent,
										[$style.boldText]: reader.bold,
										[$style.italicText]: reader.italic,
										[$style.underlineText]: reader.underline,
										[$style.textShadow]: reader.textShadow,
									},
								]"
								:style="bodyStyle"
							>
								<p
									v-for="(paragraph, index) in paragraphs"
									:key="index"
									v-memo="[paragraph, prefer.s.advancedMfm, prefer.s.animatedMfm, reader.textColoring, selectedParagraph === index, paragraphCommentCounts[index] ?? 0]"
									:class="[$style.paragraph, { [$style.paragraphSelected]: selectedParagraph === index }]"
									@click="onParagraphClick(index)"
								>
									<MkMfm
										:text="paragraph"
										:textColoring="reader.textColoring"
									/>
									<button
										type="button"
										class="_button"
										:class="$style.paragraphCommentButton"
										:data-count="paragraphCommentCounts[index] ? String(paragraphCommentCounts[index]) : undefined"
										:aria-label="t.commentAction + ' · ' + t.commentParagraph.replace('{n}', String(index + 1))"
										:title="t.commentAction"
										@click.stop="openParagraphComments(index)"
									>
										<i class="ti ti-message"></i>
									</button>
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
				</div>
				<div v-if="showComments" :class="$style.commentsColumn">
					<NovelCommentsPanel
						:key="context.chapter.id + ':' + ($i?.id ?? 'guest')"
						v-model:tab="commentTab"
						v-model:selectedParagraph="selectedParagraph"
						:bookId="context.book.id"
						:chapterId="context.chapter.id"
						@close="showComments = false"
						@refreshCounts="refreshParagraphCounts"
					/>
				</div>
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
							<section v-for="group in catalogGroups" :key="group.volumeId ?? 'ungrouped'" :class="$style.catalogGroup">
								<header v-if="group.volume" :class="$style.catalogGroupTitle">
									<strong>{{ group.volume.title }}</strong>
									<small>{{ group.volume.chapterCount }}</small>
								</header>
								<MkA
									v-for="chapter in group.chapters"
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
							</section>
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
							<div :class="$style.fontSelectors">
								<MkSelect v-model="reader.defaultFont" :items="defaultFontOptions" small>
									<template #label>{{ t.readerDefaultFont }}</template>
								</MkSelect>
								<MkSelect v-model="reader.cjkFont" :items="cjkFontOptions" small>
									<template #label>{{ t.readerCjkFont }}</template>
								</MkSelect>
							</div>
							<div :class="$style.fontSwitches">
								<div :class="$style.switchRow">
									<MkSwitch v-model="reader.bold">
										<template #label>{{ t.readerFontBold }}</template>
									</MkSwitch>
								</div>
								<div :class="$style.switchRow">
									<MkSwitch v-model="reader.italic">
										<template #label>{{ t.readerFontItalic }}</template>
									</MkSwitch>
								</div>
								<div :class="$style.switchRow">
									<MkSwitch v-model="reader.underline">
										<template #label>{{ t.readerFontUnderline }}</template>
									</MkSwitch>
								</div>
								<div :class="$style.switchRow">
									<MkSwitch v-model="reader.textShadow">
										<template #label>{{ t.readerFontShadow }}</template>
									</MkSwitch>
								</div>
								<div :class="$style.switchRow">
									<MkSwitch v-model="reader.textColoring">
										<template #label>{{ t.readerTextColoring }}</template>
									</MkSwitch>
								</div>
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
import NovelAuthor from './NovelAuthor.vue';
import NovelCommentsPanel from './NovelCommentsPanel.vue';
import { BOOK_PAGE_SIZE, bookPath, fetchBookChapters, fetchBookVolumes, fetchChapter, fetchParagraphCommentCounts } from './books.js';
import { novelBookKey, writeNovelReadProgress } from './series.js';
import {
	DEFAULT_READER_PREFERENCES,
	readGuestChapterPosition,
	readReaderPreferences,
	writeGuestChapterPosition,
	writeReaderPreferences,
} from './reader.js';
import type { PageHeaderItem } from '@/types/page-header.js';
import type { BookChapter, BookVolume, ChapterContext } from './books.js';
import type { ReaderCjkFont, ReaderDefaultFont, ReaderTextAlign } from './reader.js';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkMfm from '@/components/global/MkMfm.js';
import MkResult from '@/components/global/MkResult.vue';
import MkSelect from '@/components/MkSelect.vue';
import MkSwitch from '@/components/MkSwitch.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { prefer } from '@/preferences.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { definePage } from '@/page.js';

const MAX_POSITION = 10000;
const SAVE_DEBOUNCE_MS = 600;

const props = defineProps<{ novelId: string }>();
const t = i18n.ts._novels;
const context = ref<ChapterContext | null>(null);
const loading = ref(false);
const failed = ref(false);
const showSettings = ref(false);
const showCatalog = ref(false);
const showComments = ref(false);
const commentTab = ref<'chapter' | 'paragraph' | 'book'>('chapter');
const selectedParagraph = ref<number | null>(null);
const paragraphCommentCounts = ref<Record<number, number>>({});
const catalogChapters = ref<BookChapter[]>([]);
const catalogVolumes = ref<BookVolume[]>([]);
const catalogGroups = computed(() => {
	if (catalogVolumes.value.length === 0) {
		return [{ volumeId: null, volume: null, chapters: catalogChapters.value }];
	}
	const groups: { volumeId: string | null; volume: BookVolume | null; chapters: BookChapter[] }[] = [];
	for (const volume of catalogVolumes.value) {
		const items = catalogChapters.value.filter(chapter => chapter.volumeId === volume.id);
		if (items.length) groups.push({ volumeId: volume.id, volume, chapters: items });
	}
	const known = new Set(catalogVolumes.value.map(volume => volume.id));
	const ungrouped = catalogChapters.value.filter(chapter => chapter.volumeId == null || !known.has(chapter.volumeId));
	if (ungrouped.length) groups.push({ volumeId: null, volume: null, chapters: ungrouped });
	return groups;
});
const catalogLoading = ref(false);
const catalogFailed = ref(false);
const catalogMore = ref(false);
const readingPosition = ref(0);
const reader = reactive(readReaderPreferences());
const pageEl = ref<HTMLElement | null>(null);
const contentEl = ref<HTMLElement | null>(null);
const bodyEl = ref<HTMLElement | null>(null);
const showSearch = ref(false);
const searchQuery = ref('');
const searchInput = ref<HTMLInputElement | null>(null);
const searchMatchCount = ref(0);
const searchActiveIndex = ref(0);

const defaultFontOptions = computed<{ value: ReaderDefaultFont; label: string }[]>(() => [
	{ value: 'builtin', label: t.readerFontBuiltin },
	{ value: 'serif', label: t.readerDefaultFontSerif },
	{ value: 'sans', label: t.readerDefaultFontSans },
	{ value: 'mono', label: t.readerDefaultFontMono },
]);
const cjkFontOptions = computed<{ value: ReaderCjkFont; label: string }[]>(() => [
	{ value: 'builtin', label: t.readerFontBuiltin },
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
const searchStatus = computed(() => {
	if (searchQuery.value.trim() === '') return '';
	if (searchMatchCount.value === 0) return t.searchNoResults;
	return i18n.tsx._novels.searchResults({ current: searchActiveIndex.value + 1, total: searchMatchCount.value });
});

const SEARCH_ALL_HIGHLIGHT = 'miuno-novel-search';
const SEARCH_CURRENT_HIGHLIGHT = 'miuno-novel-search-current';
let searchRanges: Range[] = [];

type SearchSegment = { node: Text; start: number; end: number };

function supportsCustomHighlight(): boolean {
	return typeof CSS !== 'undefined' && 'highlights' in CSS && typeof Highlight !== 'undefined';
}

function clearSearchHighlights(): void {
	if (!supportsCustomHighlight()) return;
	CSS.highlights.delete(SEARCH_ALL_HIGHLIGHT);
	CSS.highlights.delete(SEARCH_CURRENT_HIGHLIGHT);
}

function clearSearchState(): void {
	searchRanges = [];
	searchMatchCount.value = 0;
	searchActiveIndex.value = 0;
	clearSearchHighlights();
}

function collectSearchText(): { text: string; segments: SearchSegment[] } {
	const roots: Node[] = [];
	if (contentEl.value != null) {
		const heading = contentEl.value.querySelector('h1');
		if (heading != null) roots.push(heading);
	}
	if (bodyEl.value != null) roots.push(bodyEl.value);

	let text = '';
	const segments: SearchSegment[] = [];
	for (const root of roots) {
		const walker = window.document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
		let node: Node | null;
		while ((node = walker.nextNode()) != null) {
			const data = node.textContent ?? '';
			if (data === '') continue;
			if (text !== '') text += '\n';
			const start = text.length;
			text += data;
			segments.push({ node: node as Text, start, end: text.length });
		}
	}
	return { text, segments };
}

function buildSearchRanges(needle: string, text: string, segments: SearchSegment[]): Range[] {
	if (needle === '' || text === '' || segments.length === 0) return [];
	let lowerText = '';
	const map: Array<{ start: number; end: number }> = [];
	let offset = 0;
	for (const char of text) {
		const end = offset + char.length;
		const lowered = char.toLocaleLowerCase();
		for (let i = 0; i < lowered.length; i++) map.push({ start: offset, end });
		lowerText += lowered;
		offset = end;
	}
	const lowerNeedle = needle.toLocaleLowerCase();
	const ranges: Range[] = [];
	let from = 0;
	while (from <= lowerText.length - lowerNeedle.length) {
		const index = lowerText.indexOf(lowerNeedle, from);
		if (index === -1) break;
		const mappedStart = map[index];
		const mappedEnd = map[index + lowerNeedle.length - 1];
		const first = segments.find(segment => mappedStart.start >= segment.start && mappedStart.start < segment.end);
		const last = segments.find(segment => mappedEnd.end > segment.start && mappedEnd.end <= segment.end);
		if (first != null && last != null) {
			const range = window.document.createRange();
			range.setStart(first.node, mappedStart.start - first.start);
			range.setEnd(last.node, mappedEnd.end - last.start);
			ranges.push(range);
		}
		from = index + lowerNeedle.length;
	}
	return ranges;
}

function updateSearchHighlights(): void {
	if (!supportsCustomHighlight()) return;
	if (searchRanges.length === 0) {
		clearSearchHighlights();
		return;
	}
	const all = new Highlight();
	for (const range of searchRanges) all.add(range);
	CSS.highlights.set(SEARCH_ALL_HIGHLIGHT, all);
	const currentRange = searchRanges[searchActiveIndex.value];
	if (currentRange != null) {
		CSS.highlights.set(SEARCH_CURRENT_HIGHLIGHT, new Highlight(currentRange));
	} else {
		CSS.highlights.delete(SEARCH_CURRENT_HIGHLIGHT);
	}
}

function scrollToSearchMatch(index: number, behavior: ScrollBehavior = prefer.s.animation ? 'smooth' : 'auto'): void {
	const range = searchRanges[index];
	if (range == null) return;
	const rect = range.getBoundingClientRect();
	const container = getScrollContainer(contentEl.value);
	if (container != null) {
		const containerRect = container.getBoundingClientRect();
		const top = container.scrollTop + rect.top - containerRect.top - container.clientHeight * 0.32;
		container.scrollTo({ top: Math.max(0, top), behavior });
	} else {
		const top = window.scrollY + rect.top - window.innerHeight * 0.32;
		window.scrollTo({ top: Math.max(0, top), behavior });
	}
}

function runSearch(scrollToMatch: boolean): void {
	clearSearchHighlights();
	searchRanges = [];
	searchMatchCount.value = 0;
	searchActiveIndex.value = 0;
	const query = searchQuery.value.trim();
	if (!showSearch.value || query === '' || context.value == null) return;
	const { text, segments } = collectSearchText();
	searchRanges = buildSearchRanges(query, text, segments);
	searchMatchCount.value = searchRanges.length;
	if (searchRanges.length === 0) return;
	updateSearchHighlights();
	if (scrollToMatch) scrollToSearchMatch(0, 'auto');
}

function openSearch(): void {
	showSearch.value = true;
	showCatalog.value = false;
	showSettings.value = false;
	void nextTick(() => {
		searchInput.value?.focus();
		searchInput.value?.select();
		if (searchQuery.value.trim() !== '') runSearch(false);
	});
}

function toggleSearch(): void {
	if (showSearch.value) {
		closeSearch();
	} else {
		openSearch();
	}
}

function closeSearch(): void {
	showSearch.value = false;
	searchQuery.value = '';
	clearSearchState();
}

function clearSearchQuery(): void {
	searchQuery.value = '';
	searchInput.value?.focus();
}

function stepSearchMatch(delta: number): void {
	if (searchRanges.length === 0) return;
	searchActiveIndex.value = (searchActiveIndex.value + delta + searchRanges.length) % searchRanges.length;
	updateSearchHighlights();
	scrollToSearchMatch(searchActiveIndex.value);
}

function onSearchKeydown(ev: KeyboardEvent): void {
	if (ev.isComposing || ev.keyCode === 229) return;
	if (ev.key === 'Enter') {
		ev.preventDefault();
		ev.stopPropagation();
		stepSearchMatch(ev.shiftKey ? -1 : 1);
	} else if (ev.key === 'Escape') {
		ev.preventDefault();
		ev.stopPropagation();
		closeSearch();
	}
}

watch(searchQuery, () => {
	runSearch(true);
});

const headerActions = computed<PageHeaderItem[]>(() => context.value == null ? [] : [
	{
		icon: 'ti ti-search',
		text: t.searchChapter,
		highlighted: showSearch.value,
		handler: toggleSearch,
	},
	{
		icon: 'ti ti-message',
		text: t.comments,
		highlighted: showComments.value,
		handler: toggleComments,
	},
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
			if (showSettings.value) {
				showCatalog.value = false;
				closeSearch();
			}
		},
	},
]);

let countsController: AbortController | null = null;
let countsChapterId = '';

async function loadParagraphCounts(chapterId: string): Promise<void> {
	countsController?.abort();
	if (chapterId === '') return;
	const current = new AbortController();
	countsController = current;
	countsChapterId = chapterId;
	try {
		const items = await fetchParagraphCommentCounts(chapterId, current.signal);
		if (current.signal.aborted || countsChapterId !== chapterId) return;
		const next: Record<number, number> = {};
		for (const item of items) {
			if (item.commentCount > 0) next[item.paragraphIndex] = item.commentCount;
		}
		paragraphCommentCounts.value = next;
	} catch {
		// Counts are an optional badge; keep the reader usable when they fail.
	}
}

function refreshParagraphCounts(): void {
	const chapterId = context.value?.chapter.id ?? '';
	if (chapterId !== '') void loadParagraphCounts(chapterId);
}

function toggleComments(): void {
	showComments.value = !showComments.value;
	if (showComments.value) {
		showCatalog.value = false;
		showSettings.value = false;
	}
}

function onParagraphClick(index: number): void {
	const selection = window.getSelection();
	if (selection != null && selection.toString().trim() !== '') return;
	selectedParagraph.value = index;
	commentTab.value = 'paragraph';
	showComments.value = true;
	showCatalog.value = false;
	showSettings.value = false;
}

function openParagraphComments(index: number): void {
	selectedParagraph.value = index;
	commentTab.value = 'paragraph';
	showComments.value = true;
	showCatalog.value = false;
	showSettings.value = false;
}

async function fetchCatalogPage(bookId: string): Promise<void> {
	if (catalogLoading.value) return;
	let isNewBook = false;
	if (catalogBookId !== bookId) {
		catalogGeneration++;
		catalogController?.abort();
		catalogChapters.value = [];
		catalogVolumes.value = [];
		catalogCursor = undefined;
		catalogMore.value = false;
		catalogBookId = bookId;
		isNewBook = true;
	}
	const run = catalogGeneration;
	const current = new AbortController();
	catalogController = current;
	catalogLoading.value = true;
	catalogFailed.value = false;
	try {
		const volumesPromise = isNewBook ? fetchBookVolumes(bookId, current.signal).catch(() => []) : null;
		const batch = await fetchBookChapters(bookId, catalogCursor, current.signal);
		const loadedVolumes = volumesPromise != null ? await volumesPromise : null;
		if (run !== catalogGeneration || current.signal.aborted) return;
		if (loadedVolumes != null) catalogVolumes.value = loadedVolumes;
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
	closeSearch();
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
	closeSearch();
	loading.value = true;
	failed.value = false;
	readingPosition.value = 0;
	countsController?.abort();
	countsChapterId = '';
	paragraphCommentCounts.value = {};
	selectedParagraph.value = null;

	const accountId = $i?.id ?? null;
	const current = new AbortController();
	controller = current;
	try {
		const loaded = await fetchChapter(props.novelId, current.signal);
		if (run !== generation || current.signal.aborted) return;
		context.value = loaded;
		activeAccountId = accountId;
		loading.value = false;
		void loadParagraphCounts(loaded.chapter.id);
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
	if (pageActive && context.value != null && (ev.ctrlKey || ev.metaKey) && !ev.altKey && !ev.shiftKey && ev.key.toLowerCase() === 'f') {
		ev.preventDefault();
		openSearch();
		return;
	}
	if (ev.key === 'Escape') {
		if (showComments.value) showComments.value = false;
		if (showSettings.value) showSettings.value = false;
		if (showCatalog.value) showCatalog.value = false;
		if (showSearch.value) closeSearch();
		return;
	}
	if ((ev.key === 'F3' || (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey))) && showSearch.value && searchRanges.length > 0) {
		ev.preventDefault();
		stepSearchMatch(ev.shiftKey ? -1 : 1);
	}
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
	countsController?.abort();
	countsChapterId = '';
	clearSearchHighlights();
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

.searchBar {
	position: sticky;
	top: calc(var(--MI-stickyTop, 0px) + 8px);
	z-index: 5;
	display: flex;
	align-items: center;
	gap: 4px;
	margin-bottom: 16px;
	padding: 6px;
	border: solid 0.5px var(--MI_THEME-divider);
	border-radius: 12px;
	background: var(--MI-paper), var(--MI_THEME-bg);
	box-shadow: 0 10px 28px -22px rgb(0 0 0 / 0.55);
}

.searchField {
	display: flex;
	flex: 1;
	align-items: center;
	gap: 6px;
	min-width: 0;
	height: 34px;
	padding: 0 4px 0 10px;
	border-radius: 8px;
	background: color-mix(in srgb, var(--MI_THEME-fg) 5%, transparent);

	&:focus-within {
		box-shadow: inset 0 0 0 1.5px var(--MI_THEME-accent);
	}
}

.searchIcon {
	flex-shrink: 0;
	color: color-mix(in srgb, var(--MI_THEME-fg) 48%, transparent);
	font-size: 0.9em;
}

.searchInput {
	flex: 1;
	min-width: 0;
	height: 100%;
	padding: 0;
	border: none;
	outline: none;
	background: transparent;
	color: var(--MI_THEME-fg);
	font: inherit;
	font-size: 0.92em;

	&::placeholder {
		color: color-mix(in srgb, var(--MI_THEME-fg) 42%, transparent);
	}

	&::-webkit-search-cancel-button {
		display: none;
	}
}

.searchCount {
	flex-shrink: 0;
	color: color-mix(in srgb, var(--MI_THEME-fg) 55%, transparent);
	font-size: 0.76em;
	font-variant-numeric: tabular-nums;
	white-space: nowrap;
}

.searchIconButton,
.searchNavButton {
	display: grid;
	flex-shrink: 0;
	place-items: center;
	width: 30px;
	height: 30px;
	border-radius: 7px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 68%, transparent);
	font-size: 0.86em;

	&:hover:not(:disabled) {
		background: var(--MI_THEME-panelHighlight);
		color: var(--MI_THEME-fg);
	}

	&:disabled {
		opacity: 0.28;
		cursor: default;
	}
}

.searchIconButton {
	width: 24px;
	height: 24px;
}

:global(::highlight(miuno-novel-search)) {
	background-color: color-mix(in srgb, #facc15 48%, transparent);
}

:global(::highlight(miuno-novel-search-current)) {
	background-color: #f59e0b;
	color: #1a1a1a;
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

.fontSelectors {
	display: flex;
	flex-direction: column;
	gap: 8px;
}

.fontSwitches {
	display: flex;
	flex-direction: column;
	gap: 4px;
	margin-top: 10px;

	.switchRow {
		margin-top: 0;
	}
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
	gap: 10px;
}

.catalogGroup {
	display: flex;
	flex-direction: column;
	gap: 2px;
}

.catalogGroupTitle {
	display: flex;
	align-items: baseline;
	justify-content: space-between;
	gap: 8px;
	padding: 4px 8px;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.78);
	font-size: 0.86em;

	strong {
		overflow-wrap: anywhere;
	}

	small {
		flex-shrink: 0;
		color: color(from var(--MI_THEME-fg) srgb r g b / 0.55);
	}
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

.defaultFont_builtin {
	--novel-default-font: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
}

.defaultFont_serif {
	--novel-default-font: Georgia, "Times New Roman", "Noto Serif", serif;
}

.defaultFont_sans {
	--novel-default-font: "Helvetica Neue", Helvetica, Arial, sans-serif;
}

.defaultFont_mono {
	--novel-default-font: var(--MI-font-monospace, ui-monospace, SFMono-Regular, Menlo, Consolas, monospace);
}

.cjkFont_builtin {
	--novel-cjk-font: system-ui, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans CJK SC", sans-serif;
}

.cjkFont_serif {
	--novel-cjk-font: "Noto Serif CJK SC", "Source Han Serif SC", "Songti SC", "STSong", "SimSun", "Noto Serif CJK JP", "Hiragino Mincho ProN", "Yu Mincho", "Noto Serif CJK KR", serif;
}

.cjkFont_sans {
	--novel-cjk-font: "Noto Sans CJK SC", "Source Han Sans SC", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans CJK JP", sans-serif;
}

.cjkFont_kai {
	--novel-cjk-font: "Kaiti SC", "STKaiti", "KaiTi", "Noto Serif CJK SC", "Songti SC", serif;
}

.cjkFont_rounded {
	--novel-cjk-font: "Hiragino Maru Gothic ProN", "YouYuan", "幼圆", "PingFang SC", "Noto Sans CJK SC", sans-serif;
}

.readerLayout {
	min-width: 0;
}

.readerMain {
	min-width: 0;
	container-type: inline-size;
}

.readerLayoutWithSidebar {
	display: grid;
	grid-template-columns: minmax(0, 1fr) 356px;
	gap: 24px;
	align-items: start;
}

.commentsColumn {
	position: sticky;
	top: calc(var(--MI-stickyTop, 0px) + 16px);
	height: min(760px, calc(100vh - var(--MI-stickyTop, 0px) - 32px));
	min-height: 360px;
	min-width: 0;
}

.page {
	--novel-reading-font: var(--novel-default-font), var(--novel-cjk-font);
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

	.paragraph {
		padding: 0.12em 0.35em;
		margin-right: -0.35em;
		margin-left: -0.35em;
		border-radius: 6px;
		cursor: pointer;
		transition: background 0.15s ease, box-shadow 0.15s ease;
	}

	.paragraph:hover {
		background: color-mix(in srgb, var(--MI_THEME-fg) 4%, transparent);
	}

	.paragraphSelected {
		background: color-mix(in srgb, var(--MI_THEME-accent) 9%, transparent);
		box-shadow: inset 2px 0 0 var(--MI_THEME-accent);
	}

	.paragraphCommentButton {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		gap: 0.22em;
		margin-left: 0.55em;
		padding: 0.16em 0.42em;
		vertical-align: middle;
		border-radius: 999px;
		color: color-mix(in srgb, var(--MI_THEME-fg) 42%, transparent);
		font-family: var(--MI-THEME-font, sans-serif);
		font-size: 0.62em;
		line-height: 1.2;
		text-indent: 0;
		opacity: 0.58;
		transition: opacity 0.15s ease, color 0.15s ease, background 0.15s ease;

		&:hover,
		&:focus-visible {
			background: color-mix(in srgb, var(--MI_THEME-accent) 12%, transparent);
			color: var(--MI_THEME-accent);
			opacity: 1;
		}

		&[data-count]:not([data-count='']) {
			background: color-mix(in srgb, var(--MI_THEME-accent) 10%, transparent);
			color: var(--MI_THEME-accent);
			opacity: 1;

			&::after {
				content: attr(data-count);
				font-variant-numeric: tabular-nums;
			}
		}
	}

	.paragraph:hover .paragraphCommentButton,
	.paragraphSelected .paragraphCommentButton {
		opacity: 1;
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

.boldText {
	font-weight: 700;
}

.italicText {
	font-style: italic;
}

.underlineText {
	text-decoration: underline;
	text-decoration-thickness: 0.06em;
	text-underline-offset: 0.16em;
}

.textShadow {
	text-shadow: 0 1px 2px rgb(0 0 0 / 35%);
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

@media (max-width: 900px) {
	.readerLayoutWithSidebar {
		display: block;
	}

	.commentsColumn {
		position: fixed;
		right: 0;
		bottom: 0;
		left: 0;
		top: auto;
		z-index: 120;
		height: min(72vh, 640px);
		min-height: 0;
		max-height: none;
		padding: 0 8px 8px;
	}

	.commentsColumn > * {
		box-shadow: 0 -8px 28px rgb(0 0 0 / 22%);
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
