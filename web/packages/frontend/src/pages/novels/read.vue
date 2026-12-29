<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :actions="headerActions" :titleClick="context ? openChapterInfo : undefined">
	<template #leading>
		<MkA class="_button" :class="$style.backLink" to="/novels" :aria-label="t.name" :title="t.name">
			<i class="ti ti-chevron-left"></i>
		</MkA>
	</template>
	<Teleport v-if="context" to="head">
		<link
			v-for="sheet in fontStylesheets"
			:key="sheet.href"
			rel="stylesheet"
			:href="sheet.href"
			:integrity="sheet.integrity"
			crossorigin="anonymous"
			referrerpolicy="no-referrer"
			@error="retryFontStylesheet($event, sheet)"
		>
	</Teleport>
	<div :class="$style.surface">
		<div
			class="_spacer"
			:style="{ '--MI_SPACER-w': reader.width + 'px' }"
		>
			<MkLoading v-if="loading"/>
			<MkError v-else-if="failed" @retry="load"/>
			<template v-else-if="context">
				<div :class="$style.readerLayout">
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

						<div class="_gaps">
							<div
									ref="contentEl"
									:class="[$style.chapters, { [$style.horizontalPaged]: isHorizontalPaged, [$style.horizontalScroll]: isHorizontalScroll, [$style.verticalPaged]: isVerticalPaged }]"
									@click="onPagedContentClick"
									@wheel="onReaderWheel"
									@touchstart.passive="onReaderTouchStart"
									@touchend.passive="onReaderTouchEnd"
								>
								<div v-if="edgeErrors.previous" :class="$style.chapterTop">
									<MkButton small @click="extend('previous')">{{ i18n.ts.retry }}</MkButton>
								</div>
								<section
									v-for="item in chapters"
									:key="item.chapter.id"
									v-memo="[item, layoutPreferences, conversionRevision, paragraphCommentCounts[item.chapter.id], $i?.id]"
									:data-chapter-id="item.chapter.id"
									:class="[$style.chapter, { [$style.finalChapter]: !item.next }]"
								>
									<div v-if="isChapterOwner(item)" :class="$style.ownerActions">
										<MkButton
											small
											transparent
											iconOnly
											type="routerLink"
											:to="'/novels/' + item.chapter.id + '/edit'"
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
											:to="bookPath(item.book.id) + '/chapters/new'"
											:aria-label="t.addChapter"
											:title="t.addChapter"
										>
											<i class="ti ti-pencil-plus"></i>
										</MkButton>
									</div>

									<article
										class="_selectable"
										:data-chapter-article="item.chapter.id"
										:class="[$style.page, $style['layout_' + reader.layout]]"
										:style="fontStyle"
									>
										<header :class="$style.chapterHeader">
											<div v-if="item.chapter.draft" :class="$style.draft">{{ i18n.ts.draft }}</div>
											<h1>{{ convertChineseText(item.chapter.title, reader.chineseConversion) }}</h1>
										</header>
										<div
											:data-chapter-body="item.chapter.id"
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
											<template
												v-for="(paragraph, index) in chapterParagraphs(item.chapter.body)"
												:key="index"
											>
												<p
													:class="[$style.paragraph, { [$style.onInteraction]: reader.badges === 'interact' }]"
													:data-paragraph="index"
													:tabindex="showBadges && reader.badges === 'interact' && countsFor(item.chapter.id, index) ? -1 : undefined"
												>
													<NovelRichText
														:text="paragraph"
														:textColoring="reader.textColoring"
													/>
													<button
														v-if="showBadges && countsFor(item.chapter.id, index)"
														type="button"
														class="_button"
														:class="$style.paragraphCount"
														:data-count="countsFor(item.chapter.id, index)"
														:aria-label="t.paragraphComments + ' ' + countsFor(item.chapter.id, index)"
														@click.stop="openParagraphComments(item.chapter.id, index)"
													>
														<i class="ti ti-message" aria-hidden="true"></i>
													</button>
												</p>
											</template>
										</div>
									</article>
								</section>
							</div>

							<div :class="$style.chapterFooter" aria-live="polite">
								<MkButton v-if="edgeErrors.next" @click="extend('next')">{{ i18n.ts.retry }}</MkButton>
								<MkLoading v-else-if="extending.next"/>
								<span v-else-if="!chapters.at(-1)?.next" :class="$style.end">{{ t.readerEnd }}</span>
							</div>
						</div>
					</div>
				</div>
			</template>
		</div>
	</div>

	<Teleport to="body">
		<NovelParagraphComposer
			v-if="paragraphComposer"
			:chapterId="paragraphComposer.chapterId"
			:index="paragraphComposer.index"
			:quote="paragraphComposer.quote"
			@posted="onParagraphPosted"
			@closed="paragraphComposer = null"
		/>
		<div
			v-if="selectionMenu && !drawer"
			:class="$style.selectionMenu"
			:style="{ '--selection-x': selectionMenu.x + 'px', top: selectionMenu.y + 'px' }"
			@pointerdown.prevent
		>
			<button type="button" class="_button" @click="copySelection">
				<i class="ti ti-copy"></i> {{ i18n.ts.copy }}
			</button>
			<button v-if="selectionMenu.chapterId != null && selectionMenu.index != null" type="button" class="_button" @click="composeParagraphComment">
				<i class="ti ti-pencil"></i> {{ t.writeParagraphComment }}
			</button>
		</div>
		<NovelReaderSidebar
			v-if="context"
			v-model:drawer="drawer"
			v-model:reader="reader"
			v-model:tab="commentTab"
			v-model:selectedParagraph="selectedParagraph"
			:context="context"
			:chapterId="commentChapterId"
			:focusId="focusedComment"
			@refreshCounts="refreshParagraphCounts"
		/>
	</Teleport>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, onMounted, reactive, ref, watch } from 'vue';
import { getScrollContainer, getStickyTop } from '@@/js/scroll.js';
import NovelAuthorPopup from './NovelAuthorPopup.vue';
import NovelParagraphComposer from './NovelParagraphComposer.vue';
import NovelReaderSidebar from './NovelReaderSidebar.vue';
import { bookPath, fetchChapter, fetchParagraphCommentCounts } from './books.js';
import { conversionRevision, convertChineseText } from './chineseConversion.js';
import { novelBookKey, writeNovelReadProgress } from './series.js';
import {
	readReaderAnchor,
	saveReaderAnchor,
	readGuestChapterPosition,
	readReaderPreferences,
	writeGuestChapterPosition,
	writeReaderPreferences,
} from './reader.js';
import { readerFontFamily, readerFontStylesheets, retryFontStylesheet } from './readerFonts.js';
import NovelRichText from './NovelRichText.vue';
import type { PageHeaderItem } from '@/types/page-header.js';
import type { ChapterContext } from './books.js';
import type { ReaderAnchor } from './reader.js';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { prefer } from '@/preferences.js';
import * as os from '@/os.js';
import { copyToClipboard } from '@/utility/copy-to-clipboard.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { definePage } from '@/page.js';
import { useRouter } from '@/router.js';

const MAX_POSITION = 10000;
const SAVE_DEBOUNCE_MS = 600;
const CHAPTER_BUFFER = 2;

const props = defineProps<{
	novelId: string;
	discussion?: string;
	paragraph?: string;
	comment?: string;
}>();
const t = i18n.ts._novels;
const router = useRouter();
const context = ref<ChapterContext | null>(null);
const loading = ref(false);
const failed = ref(false);
const chapters = ref<ChapterContext[]>([]);
type Direction = 'previous' | 'next';
const extending = reactive({ previous: false, next: false });
const edgeErrors = reactive({ previous: false, next: false });
type ReaderDrawer = 'settings' | 'catalog' | 'comments';
const drawer = ref<ReaderDrawer | null>(null);
const discussionChapter = ref<string>();
const commentChapterId = computed(() => discussionChapter.value ?? context.value?.chapter.id ?? '');
const commentTab = ref<'chapter' | 'paragraph' | 'book'>('chapter');
const selectedParagraph = ref<number | null>(null);
const focusedComment = ref<string>();
const paragraphComposer = ref<{ chapterId: string; index: number; quote: string } | null>(null);
const selectionMenu = ref<{ chapterId: string | null; index: number | null; x: number; y: number } | null>(null);
const paragraphCommentCounts = ref<Record<string, Record<number, number>>>({});
let jumpToStart: string | null = null;
const readingPosition = ref(0);
const reader = reactive(readReaderPreferences());
const isHorizontalPaged = computed(() => reader.pageTurn === 'horizontal-paged');
const isHorizontalScroll = computed(() => reader.pageTurn === 'horizontal-scroll');
const isVerticalPaged = computed(() => reader.pageTurn === 'vertical-paged');
const isHorizontal = computed(() => isHorizontalPaged.value || isHorizontalScroll.value);
const horizontalTurning = ref(false);
const verticalTurning = ref(false);
let lastPagedWheel = 0;
let readerTouchStart: { x: number; y: number } | null = null;
const fontStyle = computed(() => ({ '--novel-reading-font': readerFontFamily(reader) }));
const fontStylesheets = computed(() => readerFontStylesheets(reader));
const layoutPreferences = computed(() => ({ ...reader }));
const contentEl = ref<HTMLElement | null>(null);
const showSearch = ref(false);
const searchQuery = ref('');
const searchInput = ref<HTMLInputElement | null>(null);
const searchMatchCount = ref(0);
const searchActiveIndex = ref(0);

const showBadges = computed(() => reader.badges !== 'hidden');
const bodyStyle = computed(() => ({
	fontSize: `${reader.fontSize}px`,
	lineHeight: String(reader.lineHeight),
	letterSpacing: `${reader.letterSpacing}em`,
	'--novel-paragraph-gap': `${reader.paragraphSpacing}em`,
}));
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
let syncingRouteChapterId: string | null = null;
let anchor: ReaderAnchor | null = null;
let resizeObserver: ResizeObserver | null = null;

function chapterParagraphs(body: string): string[] {
	if (body === '') return [];
	return body.split(/\r?\n\s*\r?\n/).map(paragraph => paragraph.trim()).filter(paragraph => paragraph !== '').map(paragraph => convertChineseText(paragraph, reader.chineseConversion));
}

function countsFor(chapterId: string, index: number): number {
	return paragraphCommentCounts.value[chapterId]?.[index] ?? 0;
}

function chapterLengthOf(item: ChapterContext): number {
	return Array.from(item.chapter.body).length;
}

function isChapterOwner(item: ChapterContext): boolean {
	return $i?.id === item.chapter.authorId;
}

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
		const article = currentSection()?.querySelector('[data-chapter-article]');
		if (article) {
			const heading = article.querySelector('h1');
			if (heading != null) roots.push(heading);
			const body = article.querySelector<HTMLElement>('[data-chapter-body]');
			if (body != null) roots.push(body);
		}
	}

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
	if (isHorizontal.value && contentEl.value != null) {
		const container = contentEl.value;
		const containerRect = container.getBoundingClientRect();
		const left = container.scrollLeft + rect.left - containerRect.left - container.clientWidth * 0.32;
		container.scrollTo({ left: Math.max(0, left), behavior });
		return;
	}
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
	if (selectionMenu.value) clearSelection();
	showSearch.value = true;
	drawer.value = null;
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

const tools = computed(() => [
	{
		icon: 'ti ti-search',
		text: t.searchChapter,
		highlighted: showSearch.value,
		handler: toggleSearch,
	},
	{
		icon: 'ti ti-message',
		text: t.comments,
		highlighted: drawer.value === 'comments',
		handler: () => toggleDrawer('comments'),
	},
	{
		icon: 'ti ti-list',
		text: t.readerContents,
		highlighted: drawer.value === 'catalog',
		handler: () => toggleDrawer('catalog'),
	},
	{
		icon: 'ti ti-adjustments',
		text: t.readerSettings,
		highlighted: drawer.value === 'settings',
		handler: () => toggleDrawer('settings'),
	},
]);

const headerActions = computed<PageHeaderItem[]>(() => context.value == null ? [] : tools.value);

function openChapterInfo(ev: MouseEvent): void {
	const current = context.value;
	if (current == null) return;
	const anchorElement = ev.currentTarget instanceof HTMLElement ? ev.currentTarget : null;
	const { dispose } = os.popup(NovelAuthorPopup, {
		book: current.book,
		chapterTitle: convertChineseText(current.chapter.title, reader.chineseConversion),
		length: chapterLengthOf(current),
		anchorElement,
	}, {
		closed: () => dispose(),
	});
}

const countsControllers = new Map<string, AbortController>();

async function loadParagraphCounts(chapterId: string): Promise<void> {
	countsControllers.get(chapterId)?.abort();
	if (!showBadges.value || chapterId === '') return;
	const current = new AbortController();
	countsControllers.set(chapterId, current);
	try {
		const items = await fetchParagraphCommentCounts(chapterId, current.signal);
		if (current.signal.aborted) return;
		const next: Record<number, number> = {};
		for (const item of items) {
			if (item.commentCount > 0) next[item.paragraphIndex] = item.commentCount;
		}
		paragraphCommentCounts.value = { ...paragraphCommentCounts.value, [chapterId]: next };
	} catch {
		// Counts are an optional badge; keep the reader usable when they fail.
	} finally {
		if (countsControllers.get(chapterId) === current) countsControllers.delete(chapterId);
	}
}

function resetParagraphCounts(): void {
	for (const controller of countsControllers.values()) controller.abort();
	countsControllers.clear();
	paragraphCommentCounts.value = {};
}

watch(showBadges, visible => {
	if (!visible) {
		resetParagraphCounts();
		return;
	}
	for (const item of chapters.value) void loadParagraphCounts(item.chapter.id);
});

function refreshParagraphCounts(chapterId = context.value?.chapter.id ?? ''): void {
	if (chapters.value.some(item => item.chapter.id === chapterId)) void loadParagraphCounts(chapterId);
}

function onParagraphPosted(): void {
	const chapterId = paragraphComposer.value?.chapterId ?? context.value?.chapter.id ?? '';
	if (chapters.value.some(item => item.chapter.id === chapterId)) void loadParagraphCounts(chapterId);
}

function updateSelectionMenu(): void {
	selectionMenu.value = null;
	const root = contentEl.value;
	const selection = window.getSelection();
	if (!root || drawer.value || paragraphComposer.value || !selection || selection.isCollapsed || selection.rangeCount !== 1) return;
	const range = selection.getRangeAt(0);
	if (!root.contains(range.commonAncestorContainer) || !selection.toString().trim()) return;
	const node = range.commonAncestorContainer;
	const paragraph = (node instanceof Element ? node : node.parentElement)?.closest<HTMLElement>('[data-paragraph]');
	const chapter = paragraph?.closest<HTMLElement>('[data-chapter-id]');
	const chapterId = chapter?.dataset.chapterId ?? null;
	const rawIndex = paragraph?.dataset.paragraph;
	const index = chapterId != null && rawIndex != null && /^\d+$/.test(rawIndex) ? Number(rawIndex) : null;
	const rect = range.getBoundingClientRect();
	if (!rect.width || rect.bottom < 0 || rect.top > window.innerHeight || rect.right < 0 || rect.left > window.innerWidth) return;
	const y = rect.bottom + 54 < window.innerHeight ? rect.bottom + 8 : Math.max(8, rect.top - 54);
	selectionMenu.value = { chapterId, index, x: rect.left + rect.width / 2, y };
}

function clearSelection(): void {
	selectionMenu.value = null;
	window.getSelection()?.removeAllRanges();
}

function copySelection(): void {
	copyToClipboard(window.getSelection()?.toString() ?? '');
	clearSelection();
}

function composeParagraphComment(): void {
	const menu = selectionMenu.value;
	const quote = window.getSelection()?.toString().trim();
	if (!quote || menu?.chapterId == null || menu.index == null) return;
	clearSelection();
	closeSearch();
	paragraphComposer.value = { chapterId: menu.chapterId, index: menu.index, quote };
}

function openParagraphComments(chapterId: string, index: number): void {
	discussionChapter.value = chapterId;
	clearSelection();
	selectedParagraph.value = index;
	commentTab.value = 'paragraph';
	closeSearch();
	drawer.value = 'comments';
}

function openDiscussionLink(): void {
	const target = props.discussion;
	if (!context.value || (target !== 'book' && target !== 'chapter' && target !== 'paragraph')) return;
	if (target === 'paragraph') {
		if (!props.paragraph || !/^\d+$/.test(props.paragraph)) return;
		const index = Number(props.paragraph);
		if (!Number.isInteger(index) || index < 0 || index >= chapterParagraphs(context.value.chapter.body).length) return;
		selectedParagraph.value = index;
	}
	commentTab.value = target;
	focusedComment.value = props.comment && /^[a-zA-Z0-9]{1,32}$/.test(props.comment) ? props.comment : undefined;
	drawer.value = 'comments';
}

watch(() => [props.discussion, props.paragraph, props.comment], () => {
	if (context.value?.chapter.id === props.novelId) openDiscussionLink();
});

watch(commentTab, tab => {
	if (tab !== props.discussion) focusedComment.value = undefined;
});

watch(drawer, value => {
	selectionMenu.value = null;
	if (value !== 'comments') {
		focusedComment.value = undefined;
		discussionChapter.value = undefined;
	}
});

function toggleDrawer(next: ReaderDrawer): void {
	drawer.value = drawer.value === next ? null : next;
	if (drawer.value != null) closeSearch();
}

function clampPosition(value: number): number {
	return Math.min(MAX_POSITION, Math.max(0, Math.round(value)));
}

function horizontalLayout(): { container: HTMLElement; gap: number; stride: number } | null {
	const container = contentEl.value;
	if (container == null || !isHorizontal.value) return null;
	const parsedGap = Number.parseFloat(window.getComputedStyle(container).columnGap);
	const gap = Number.isFinite(parsedGap) ? parsedGap : 0;
	return { container, gap, stride: Math.max(1, container.clientWidth + gap) };
}

function horizontalSectionPosition(section: HTMLElement, container: HTMLElement): number {
	const sectionRect = section.getBoundingClientRect();
	const containerRect = container.getBoundingClientRect();
	const distance = sectionRect.width - containerRect.width;
	if (distance <= 1) return context.value?.next ? 0 : MAX_POSITION;
	return clampPosition((containerRect.left - sectionRect.left) / distance * MAX_POSITION);
}

function restoreHorizontalPosition(position: number): void {
	const layout = horizontalLayout();
	if (layout == null) return;
	const section = currentSection();
	if (section == null) return;
	const containerRect = layout.container.getBoundingClientRect();
	const sectionRect = section.getBoundingClientRect();
	const sectionOffset = sectionRect.left - containerRect.left + layout.container.scrollLeft;
	const scrollable = Math.max(0, sectionRect.width - layout.container.clientWidth);
	const maxScroll = Math.max(0, layout.container.scrollWidth - layout.container.clientWidth);
	layout.container.scrollLeft = Math.max(0, Math.min(maxScroll, sectionOffset + scrollable * position / MAX_POSITION));
}

function handleHorizontalScroll(event?: Event): void {
	const layout = horizontalLayout();
	if (layout == null || context.value == null) return;
	const { container } = layout;
	if (event && event.target !== container) return;
	if (selectionMenu.value || window.getSelection()?.isCollapsed === false) updateSelectionMenu();
	const nodes = sections();
	if (nodes.length === 0) return;
	const containerRect = container.getBoundingClientRect();
	const viewportLeft = containerRect.left + 1;
	let index = nodes.findLastIndex(node => node.getBoundingClientRect().left <= viewportLeft);
	index = Math.max(0, index);
	const item = chapters.value[index];
	if (!item) return;
	const changed = item.chapter.id !== context.value.chapter.id;
	if (changed) {
		flushProgress();
		context.value = item;
		updateChapterUrl(item.chapter.id);
		recordLegacyProgress(item);
		if (showSearch.value) runSearch(false);
	}
	anchor = null;
	const position = horizontalSectionPosition(nodes[index], container);
	readingPosition.value = position;
	if (index < CHAPTER_BUFFER && !edgeErrors.previous) void extend('previous');
	const visibleRight = containerRect.left + container.clientWidth;
	const lastVisible = nodes.findLastIndex(node => node.getBoundingClientRect().left < visibleRight);
	if (nodes.length - 1 - lastVisible < CHAPTER_BUFFER && !edgeErrors.next) void extend('next');
	if (!changed && position === lastObservedPosition && item.chapter.id === lastObservedChapterId) return;
	lastObservedChapterId = item.chapter.id;
	lastObservedPosition = position;
	cancelScrollSaveTimer();
	scrollSaveTimer = window.setTimeout(() => {
		scrollSaveTimer = null;
		persistPosition(item.chapter.id, position);
	}, SAVE_DEBOUNCE_MS);
}

async function turnHorizontalPage(delta: number): Promise<void> {
	if (!isHorizontalPaged.value || horizontalTurning.value) return;
	const layout = horizontalLayout();
	if (layout == null) return;
	horizontalTurning.value = true;
	try {
		if (delta > 0) {
			const maxScroll = Math.max(0, layout.container.scrollWidth - layout.container.clientWidth);
			if (layout.container.scrollLeft >= maxScroll - 2 && edge('next')?.next) {
				await extend('next');
				await nextTick();
			}
		} else if (layout.container.scrollLeft <= 2 && edge('previous')?.previous) {
			await extend('previous');
			await nextTick();
		}
		const refreshed = horizontalLayout();
		if (refreshed == null) return;
		const current = Math.round(refreshed.container.scrollLeft / refreshed.stride);
		const maxPage = Math.max(0, Math.round((refreshed.container.scrollWidth - refreshed.container.clientWidth) / refreshed.stride));
		const target = Math.max(0, Math.min(maxPage, current + delta));
		refreshed.container.scrollTo({ left: target * refreshed.stride, behavior: prefer.s.animation ? 'smooth' : 'auto' });
	} finally {
		horizontalTurning.value = false;
	}
}

function isEditableTarget(target: EventTarget | null): boolean {
	return target instanceof Element && target.closest('input, textarea, select, [contenteditable="true"]') != null;
}

async function turnVerticalPage(delta: number): Promise<void> {
	if (!isVerticalPaged.value || verticalTurning.value) return;
	const container = contentEl.value;
	if (container == null) return;
	verticalTurning.value = true;
	try {
		const max = Math.max(0, container.scrollHeight - container.clientHeight);
		if (delta > 0 && container.scrollTop >= max - 2 && edge('next')?.next) {
			await extend('next');
			await nextTick();
		} else if (delta < 0 && container.scrollTop <= 2 && edge('previous')?.previous) {
			await extend('previous');
			await nextTick();
		}
		const refreshed = contentEl.value;
		if (refreshed == null || !isVerticalPaged.value) return;
		const pageHeight = Math.max(1, refreshed.clientHeight);
		const currentMax = Math.max(0, refreshed.scrollHeight - pageHeight);
		const currentPage = Math.round(refreshed.scrollTop / pageHeight);
		const maxPage = Math.ceil(currentMax / pageHeight);
		const targetPage = Math.max(0, Math.min(maxPage, currentPage + delta));
		const top = targetPage >= maxPage ? currentMax : targetPage * pageHeight;
		refreshed.scrollTo({ top, behavior: prefer.s.animation ? 'smooth' : 'auto' });
	} finally {
		verticalTurning.value = false;
	}
}

function scrollHorizontalBy(delta: number): void {
	const container = contentEl.value;
	if (container == null) return;
	container.scrollBy({ left: delta * container.clientWidth * 0.8, behavior: prefer.s.animation ? 'smooth' : 'auto' });
}

function onReaderWheel(event: WheelEvent): void {
	if (drawer.value != null) return;
	if (event.ctrlKey || event.metaKey || event.altKey) return;
	if (isHorizontalPaged.value) {
		const delta = Math.abs(event.deltaX) >= Math.abs(event.deltaY) ? event.deltaX : event.deltaY;
		if (Math.abs(delta) < 8) return;
		event.preventDefault();
		const now = performance.now();
		if (now - lastPagedWheel < 180) return;
		lastPagedWheel = now;
		void turnHorizontalPage(delta > 0 ? 1 : -1);
		return;
	}
	if (isVerticalPaged.value) {
		if (Math.abs(event.deltaY) <= Math.abs(event.deltaX) || Math.abs(event.deltaY) < 8) return;
		event.preventDefault();
		const now = performance.now();
		if (now - lastPagedWheel < 180) return;
		lastPagedWheel = now;
		void turnVerticalPage(event.deltaY > 0 ? 1 : -1);
		return;
	}
	if (isHorizontalScroll.value) {
		const delta = Math.abs(event.deltaX) > Math.abs(event.deltaY) ? event.deltaX : event.deltaY;
		if (Math.abs(delta) < 1) return;
		const container = contentEl.value;
		if (container == null) return;
		event.preventDefault();
		container.scrollLeft += delta;
	}
}

function onReaderTouchStart(event: TouchEvent): void {
	if (drawer.value != null || event.touches.length !== 1) return;
	readerTouchStart = { x: event.touches[0].clientX, y: event.touches[0].clientY };
}

function onReaderTouchEnd(event: TouchEvent): void {
	const start = readerTouchStart;
	readerTouchStart = null;
	const touch = event.changedTouches[0];
	if (start == null || touch == null || drawer.value != null) return;
	const dx = touch.clientX - start.x;
	const dy = touch.clientY - start.y;
	if (Math.max(Math.abs(dx), Math.abs(dy)) < 40) return;
	if (isVerticalPaged.value && Math.abs(dy) > Math.abs(dx)) {
		void turnVerticalPage(dy < 0 ? 1 : -1);
	} else if (isHorizontalPaged.value && Math.abs(dx) > Math.abs(dy)) {
		void turnHorizontalPage(dx < 0 ? 1 : -1);
	}
}

function onPagedContentClick(event: MouseEvent): void {
	if ((!isHorizontalPaged.value && !isVerticalPaged.value) || drawer.value != null) return;
	const target = event.target instanceof Element ? event.target : null;
	if (target?.closest('a, button, input, textarea, select, [contenteditable="true"]')) return;
	if (window.getSelection()?.isCollapsed === false) return;
	const container = contentEl.value;
	if (container == null) return;
	const rect = container.getBoundingClientRect();
	const x = event.clientX - rect.left;
	const y = event.clientY - rect.top;
	if (isHorizontalPaged.value) {
		if (x < rect.width * 0.25) void turnHorizontalPage(-1);
		else if (x > rect.width * 0.75) void turnHorizontalPage(1);
	} else if (y < rect.height * 0.25) {
		void turnVerticalPage(-1);
	} else if (y > rect.height * 0.75) {
		void turnVerticalPage(1);
	}
}

function scrollMetrics(): { container: HTMLElement | null; top: number; height: number; scrollTop: number; max: number } {
	const container = getScrollContainer(contentEl.value);
	if (container != null) {
		const rect = container.getBoundingClientRect();
		return {
			container,
			top: rect.top,
			height: container.clientHeight,
			scrollTop: container.scrollTop,
			max: Math.max(0, container.scrollHeight - container.clientHeight),
		};
	}
	return {
		container: null,
		top: 0,
		height: window.innerHeight,
		scrollTop: window.scrollY,
		max: Math.max(0, window.document.documentElement.scrollHeight - window.innerHeight),
	};
}

function sections(): HTMLElement[] {
	return Array.from(contentEl.value?.querySelectorAll<HTMLElement>('[data-chapter-id]') ?? []);
}

function currentSection(): HTMLElement | undefined {
	return sections().find(section => section.dataset.chapterId === context.value?.chapter.id);
}

function readingLine(metrics: ReturnType<typeof scrollMetrics>): number {
	return metrics.top + (contentEl.value ? getStickyTop(contentEl.value, metrics.container) : 0) + 16;
}

function currentScrollPosition(): number {
	if (isHorizontal.value) {
		const container = contentEl.value;
		const section = currentSection();
		if (container == null || section == null) return 0;
		return horizontalSectionPosition(section, container);
	}
	const rect = currentSection()?.getBoundingClientRect();
	if (!rect) return 0;
	const metrics = scrollMetrics();
	const line = readingLine(metrics);
	const distance = rect.height - (metrics.height + metrics.top - line);
	if (distance <= 1) return !context.value?.next && rect.bottom <= metrics.top + metrics.height ? MAX_POSITION : 0;
	return clampPosition((line - rect.top) / distance * MAX_POSITION);
}

// Locate the first visible paragraph without measuring the entire chapter.
function captureAnchor(section: HTMLElement, line: number): ReaderAnchor {
	const paragraphs = section.querySelector('[data-chapter-body]')?.children;
	let low = 0;
	let high = paragraphs?.length ?? 0;
	while (low < high && paragraphs) {
		const mid = Math.floor((low + high) / 2);
		if (paragraphs[mid].getBoundingClientRect().bottom < line) low = mid + 1;
		else high = mid;
	}
	const paragraph = low === 0 && paragraphs?.[0] && paragraphs[0].getBoundingClientRect().top > line ? null : paragraphs?.[low];
	const rect = (paragraph ?? section).getBoundingClientRect();
	return { paragraph: paragraph ? low : -1, offset: paragraph ? (line - rect.top) / Math.max(1, rect.height) : Math.max(0, line - rect.top) };
}

function restoreAnchor(position: number): void {
	const section = currentSection();
	if (!section) return;
	const metrics = scrollMetrics();
	const line = readingLine(metrics);
	const target = anchor?.paragraph === -1 ? section : section.querySelector('[data-chapter-body]')?.children[anchor?.paragraph ?? -1];
	const rect = (target ?? section).getBoundingClientRect();
	const offset = target && anchor ? anchor.offset * (target === section ? 1 : rect.height)
		: Math.max(0, rect.height - (metrics.height + metrics.top - line)) * position / MAX_POSITION;
	setScrollTop(metrics.scrollTop + rect.top + offset - line);
}

function setScrollTop(top: number): void {
	const container = getScrollContainer(contentEl.value);
	if (container != null) {
		container.scrollTop = Math.max(0, top);
	} else {
		window.scrollTo(window.scrollX, Math.max(0, top));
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
	if (anchor && context.value?.chapter.id === chapterId) saveReaderAnchor(activeAccountId, chapterId, position, anchor);
	if (activeAccountId == null) {
		writeGuestChapterPosition(chapterId, position);
		return;
	}
	queueServerSave(chapterId, position, force);
}

function observeReader(): void {
	resizeObserver?.disconnect();
	if (!contentEl.value) return;
	resizeObserver = new ResizeObserver(() => {
		if (!pageActive || restoring || !context.value) return;
		if (isHorizontal.value) {
			restoreHorizontalPosition(readingPosition.value);
			handleHorizontalScroll();
		} else {
			if (anchor) restoreAnchor(readingPosition.value);
			handleScroll();
		}
	});
	resizeObserver.observe(contentEl.value);
	const container = getScrollContainer(contentEl.value);
	if (container) resizeObserver.observe(container);
	handleScroll();
}

function edge(direction: Direction): ChapterContext | undefined {
	return direction === 'previous' ? chapters.value[0] : chapters.value.at(-1);
}

async function extend(direction: Direction): Promise<void> {
	const link = edge(direction)?.[direction];
	const request = controller;
	if (!link || !request || extending[direction] || chapters.value.some(item => item.chapter.id === link.id)) return;
	extending[direction] = true;
	edgeErrors[direction] = false;
	try {
		const item = await fetchChapter(link.id, request.signal);
		if (request.signal.aborted || !pageActive || edge(direction)?.[direction]?.id !== link.id) return;
		const list = chapters.value;
		const active = list.findIndex(entry => entry.chapter.id === context.value?.chapter.id);
		const nodes = sections();
		const metrics = scrollMetrics();
		const currentAnchor = isHorizontal.value ? currentSection() : null;
		const anchorLeft = currentAnchor?.getBoundingClientRect().left ?? 0;
		// Preserve every visible chapter plus a buffer on either side.
		const lastVisible = isHorizontal.value && contentEl.value != null
			? nodes.findLastIndex(node => node.getBoundingClientRect().left < contentEl.value!.getBoundingClientRect().left + contentEl.value!.clientWidth)
			: nodes.findLastIndex(node => node.getBoundingClientRect().top < metrics.top + metrics.height);
		if (direction === 'previous') {
			if (active >= CHAPTER_BUFFER) return;
			list.unshift(item);
		} else {
			if (list.length - 1 - lastVisible >= CHAPTER_BUFFER) return;
			list.push(item);
		}
		const removed = direction === 'previous'
			? list.splice(Math.max(active, lastVisible) + CHAPTER_BUFFER + 2)
			: list.splice(0, Math.max(0, active - CHAPTER_BUFFER));
		for (const old of removed) {
			countsControllers.get(old.chapter.id)?.abort();
			delete paragraphCommentCounts.value[old.chapter.id];
		}
		void loadParagraphCounts(item.chapter.id);
		await nextTick();
		if (request.signal.aborted || !pageActive || restoring) return;
		if (isHorizontal.value) {
			if (currentAnchor != null && contentEl.value != null) {
				contentEl.value.scrollLeft += currentAnchor.getBoundingClientRect().left - anchorLeft;
			}
		} else {
			restoreAnchor(readingPosition.value);
		}
	} catch {
		if (!request.signal.aborted) edgeErrors[direction] = true;
	} finally {
		if (!request.signal.aborted) extending[direction] = false;
	}
}

function handleScroll(event?: Event): void {
	if (!pageActive || restoring || context.value == null) return;
	if (isHorizontal.value) {
		handleHorizontalScroll(event);
		return;
	}
	const metrics = scrollMetrics();
	if (event && event.target !== (metrics.container ?? window.document)) return;
	if (selectionMenu.value || window.getSelection()?.isCollapsed === false) updateSelectionMenu();
	const nodes = sections();
	const line = readingLine(metrics);
	let index = nodes.findLastIndex(node => node.getBoundingClientRect().top <= line + 1);
	index = Math.max(0, index);
	if (metrics.max > 0 && metrics.scrollTop >= metrics.max - 1 && !edge('next')?.next) index = nodes.length - 1;
	const item = chapters.value[index];
	if (!item) return;
	const changed = item.chapter.id !== context.value.chapter.id;
	if (changed) {
		flushProgress();
		context.value = item;
		updateChapterUrl(item.chapter.id);
		recordLegacyProgress(item);
		if (showSearch.value) runSearch(false);
	}
	anchor = captureAnchor(nodes[index], line);
	const position = currentScrollPosition();
	readingPosition.value = position;
	if (index < CHAPTER_BUFFER && !edgeErrors.previous) void extend('previous');
	const lastVisible = nodes.findLastIndex(node => node.getBoundingClientRect().top < metrics.top + metrics.height);
	if (nodes.length - 1 - lastVisible < CHAPTER_BUFFER && !edgeErrors.next) void extend('next');
	if (!changed && position === lastObservedPosition && item.chapter.id === lastObservedChapterId) return;
	lastObservedChapterId = item.chapter.id;
	lastObservedPosition = position;
	cancelScrollSaveTimer();
	scrollSaveTimer = window.setTimeout(() => {
		scrollSaveTimer = null;
		persistPosition(item.chapter.id, position);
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

function updateChapterUrl(chapterId: string): void {
	const path = '/novels/' + encodeURIComponent(chapterId);
	if (window.location.pathname === path) return;
	syncingRouteChapterId = chapterId;
	const query = new URLSearchParams(window.location.search);
	for (const key of ['discussion', 'paragraph', 'comment']) query.delete(key);
	router.replaceByPath(path + (query.size ? '?' + query.toString() : '') + window.location.hash);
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
		if (isHorizontal.value) {
			anchor = null;
			jumpToStart = null;
			restoreHorizontalPosition(position);
			await nextTick();
		} else {
			anchor = jumpToStart === chapterId ? null : readReaderAnchor(activeAccountId, chapterId, position);
			jumpToStart = null;
			// A saved paragraph near the end needs the following chapter for scroll space.
			if (anchor && position === MAX_POSITION && context.value?.next) {
				await extend('next');
				if (run !== generation || !pageActive) return null;
			}
			restoreAnchor(position);
			await nextTick();
		}
	} finally {
		if (run === generation) restoring = false;
	}
	if (run !== generation || !pageActive) return null;
	const actualPosition = currentScrollPosition();
	readingPosition.value = actualPosition;
	lastObservedChapterId = chapterId;
	lastObservedPosition = actualPosition;
	observeReader();
	return actualPosition;
}

async function load(): Promise<void> {
	flushProgress();
	controller?.abort();
	resizeObserver?.disconnect();
	chapters.value = [];
	anchor = null;
	for (const direction of ['previous', 'next'] as const) {
		extending[direction] = false;
		edgeErrors[direction] = false;
	}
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
	resetParagraphCounts();
	paragraphComposer.value = null;
	selectionMenu.value = null;
	focusedComment.value = undefined;
	selectedParagraph.value = null;

	const accountId = $i?.id ?? null;
	const current = new AbortController();
	controller = current;
	try {
		const loaded = await fetchChapter(props.novelId, current.signal);
		if (run !== generation || current.signal.aborted) return;
		chapters.value = [loaded];
		context.value = loaded;
		openDiscussionLink();
		activeAccountId = accountId;
		loading.value = false;
		void loadParagraphCounts(loaded.chapter.id);
		const previousPosition = accountId == null
			? readGuestChapterPosition(loaded.chapter.id) ?? 0
			: loaded.progress?.position ?? 0;
		const savedPosition = jumpToStart === loaded.chapter.id ? 0 : previousPosition;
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
	window.document.addEventListener('selectionchange', updateSelectionMenu);
	window.addEventListener('resize', updateSelectionMenu);
	listening = true;
}

function stopPageListeners(): void {
	if (!listening) return;
	window.removeEventListener('scroll', handleScroll, { capture: true });
	window.removeEventListener('pagehide', onPageHide);
	window.document.removeEventListener('selectionchange', updateSelectionMenu);
	window.removeEventListener('resize', updateSelectionMenu);
	selectionMenu.value = null;
	listening = false;
}

watch(reader, () => {
	writeReaderPreferences(reader);
}, { flush: 'post' });

watch(() => reader.pageTurn, async () => {
	if (!pageActive || context.value == null) return;
	await nextTick();
	if (!pageActive || context.value == null) return;
	restoring = true;
	try {
		if (isHorizontal.value) {
			restoreHorizontalPosition(readingPosition.value);
		} else {
			restoreAnchor(readingPosition.value);
		}
		await nextTick();
	} finally {
		restoring = false;
	}
	handleScroll();
});

watch([() => props.novelId, () => $i?.id], () => {
	if (($i?.id ?? null) === activeAccountId && syncingRouteChapterId != null && props.novelId === syncingRouteChapterId && context.value?.chapter.id === syncingRouteChapterId) {
		syncingRouteChapterId = null;
		return;
	}
	syncingRouteChapterId = null;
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
		if (isHorizontal.value) {
			restoreHorizontalPosition(lastObservedPosition);
		} else {
			restoreAnchor(lastObservedPosition);
		}
		readingPosition.value = lastObservedPosition;
		observeReader();
		restoring = false;
	}
});

onDeactivated(() => {
	paragraphComposer.value = null;
	flushProgress();
	pageActive = false;
	resizeObserver?.disconnect();
	stopPageListeners();
	cancelScrollSaveTimer();
});

function onGlobalKeydown(ev: KeyboardEvent): void {
	if (!pageActive || paragraphComposer.value) return;
	if (context.value != null && drawer.value == null && !isEditableTarget(ev.target) && !ev.ctrlKey && !ev.metaKey && !ev.altKey) {
		if (isHorizontalPaged.value) {
			if (ev.key === 'ArrowLeft' || ev.key === 'PageUp') {
				ev.preventDefault();
				void turnHorizontalPage(-1);
				return;
			}
			if (ev.key === 'ArrowRight' || ev.key === 'PageDown' || ev.key === ' ') {
				ev.preventDefault();
				void turnHorizontalPage(ev.shiftKey ? -1 : 1);
				return;
			}
		} else if (isVerticalPaged.value) {
			const previous = ev.key === 'ArrowUp' || ev.key === 'PageUp' || (ev.key === ' ' && ev.shiftKey);
			const next = ev.key === 'ArrowDown' || ev.key === 'PageDown' || (ev.key === ' ' && !ev.shiftKey);
			if (previous || next) {
				ev.preventDefault();
				void turnVerticalPage(previous ? -1 : 1);
				return;
			}
		} else if (isHorizontalScroll.value) {
			const previous = ev.key === 'ArrowLeft' || ev.key === 'ArrowUp' || ev.key === 'PageUp' || (ev.key === ' ' && ev.shiftKey);
			const next = ev.key === 'ArrowRight' || ev.key === 'ArrowDown' || ev.key === 'PageDown' || (ev.key === ' ' && !ev.shiftKey);
			if (previous || next) {
				ev.preventDefault();
				scrollHorizontalBy(previous ? -1 : 1);
				return;
			}
		}
	}
	if (pageActive && context.value != null && (ev.ctrlKey || ev.metaKey) && !ev.altKey && !ev.shiftKey && ev.key.toLowerCase() === 'f') {
		ev.preventDefault();
		openSearch();
		return;
	}
	if (ev.key === 'Escape') {
		if (selectionMenu.value) clearSelection();
		drawer.value = null;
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
	resizeObserver?.disconnect();
	cancelScrollSaveTimer();
	generation++;
	controller?.abort();
	resetParagraphCounts();
	clearSearchHighlights();
	context.value = null;
});

definePage(() => {
	const current = context.value;
	if (current == null) return { title: t.name, icon: 'ti ti-book' };
	return {
		title: convertChineseText(current.chapter.title, reader.chineseConversion),
		icon: 'ti ti-book',
	};
});
</script>

<style lang="scss" module>
.surface {
	background: var(--MI_THEME-bg);
	color: var(--MI_THEME-fg);
	min-height: calc(100cqh - var(--MI-stickyTop, 0px));
	overflow-anchor: none;
}

.finalChapter {
	min-height: calc(100dvh - var(--MI-stickyTop, 0px) - 16px);
	box-sizing: border-box;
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
	justify-content: flex-end;
	gap: 2px;
	margin-bottom: 4px;
}

.selectionMenu {
	position: fixed;
	z-index: 1000;
	left: 0;
	transform: translateX(clamp(8px, calc(var(--selection-x) - 50%), calc(100vw - 100% - 8px)));
	display: flex;
	width: max-content;
	max-width: calc(100vw - 16px);
	padding: 4px;
	border: 1px solid var(--MI_THEME-divider);
	border-radius: 10px;
	background: var(--MI_THEME-panel);
	box-shadow: 0 4px 18px rgb(0 0 0 / 16%);
	user-select: none;

	button {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		gap: 6px;
		padding: 9px 12px;
		border-radius: 7px;
		font-size: 0.9em;

		&:hover, &:focus-visible {
			background: var(--MI_THEME-panelHighlight);
		}

		&:last-child:not(:only-child) {
			color: var(--MI_THEME-accent);
		}
	}
}

.readerLayout {
	min-width: 0;
}

.readerMain {
	min-width: 0;
	container-type: inline-size;
}

.page {
	min-width: 0;
	padding: clamp(8px, 2.5cqi, 20px) 0 clamp(24px, 6cqi, 56px);
	overflow-wrap: anywhere;
}

.chapterHeader {
	min-width: 0;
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

.body {
	margin-top: clamp(12px, 2.5cqi, 20px);
	max-width: 100%;
	min-width: 0;
	color: var(--MI_THEME-fg);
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
		cursor: text;
	}

	.onInteraction:not(:hover, :focus-within) .paragraphCount {
		opacity: 0;
		pointer-events: none;
	}

	.paragraphCount {
		display: inline-flex;
		align-items: center;
		gap: 0.25em;
		margin-inline-start: 0.5em;
		padding: 0.25em 0.5em;
		border-radius: 1em;
		background: color-mix(in srgb, var(--MI_THEME-accent) 10%, transparent);
		color: var(--MI_THEME-accent);
		font-size: 0.75em;
		line-height: 1.3;
		text-indent: 0;
		vertical-align: middle;
		user-select: none;

		&::after {
			content: attr(data-count);
		}

		&:hover, &:focus-visible {
			background: color-mix(in srgb, var(--MI_THEME-accent) 20%, transparent);
		}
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

.layout_kookit {
	.body > p {
		padding-block: 0.5em;
		hyphens: auto;
		hanging-punctuation: allow-end last;
		widows: 2;
		orphans: 2;
	}

	.chapterHeader h1 {
		line-height: 1.6;
		letter-spacing: 0;
		text-indent: 0;
	}
}

.layout_heti {
	.body > p {
		padding-block: 0.25em;
		hyphens: auto;
	}

	.chapterHeader h1 {
		font-weight: 600;
		line-height: 1.5;
		letter-spacing: 0.05em;
	}

	.body blockquote {
		margin-inline: 2em;
		padding: 0.75em 1em;
		border-radius: 4px;
		background: color-mix(in srgb, var(--MI_THEME-fg) 5%, transparent);
	}

	.body q {
		quotes: "「" "」" "『" "』";
	}
}

.layout_han {
	.body > p {
		hyphens: auto;
	}

	.chapterHeader h1 {
		letter-spacing: 0.05em;
	}

	.body em {
		font-style: normal;
		font-weight: 700;
		border-bottom: 2px dotted currentColor;
		padding-bottom: 0.05em;
	}
}

.layout_typo {
	.body > p {
	}

	.chapterHeader h1 {
		font-weight: 300;
		line-height: 1.35;
	}

	.body blockquote {
		position: relative;
		margin: 1em 0;
		padding-left: 1em;
		border-left: 1px solid var(--MI_THEME-accent);
		color: color-mix(in srgb, var(--MI_THEME-fg) 58%, transparent);
		font-weight: 400;
	}
}

.layout_tufte {
	.chapterHeader h1 {
		font-size: 2.8em;
		font-weight: 400;
		line-height: 1.05;
		letter-spacing: -0.02em;
	}

	.body {
		font-variant-numeric: oldstyle-nums;
	}

	.body > p {
		margin-top: var(--novel-paragraph-gap, 0.8em);
	}

	.body blockquote {
		margin-inline: 1.5em;
		padding-left: 1em;
		border-left: 1px solid var(--MI_THEME-divider);
		font-style: italic;
	}
}

.layout_typebase {
	.chapterHeader h1 {
		font-size: 2.35em;
		font-weight: 700;
		line-height: 1.1;
		letter-spacing: -0.02em;
	}

	.body > p {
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

.chapters {
	display: flex;
	flex-direction: column;
	min-width: 0;
}

.horizontalPaged,
.horizontalScroll {
	display: block;
	height: max(300px, calc(100dvh - var(--MI-stickyTop, 0px) - 156px));
	column-count: 1;
	column-gap: 32px;
	column-fill: auto;
	overflow-x: auto;
	overflow-y: hidden;
	overscroll-behavior-x: contain;
	scrollbar-width: none;

	&::-webkit-scrollbar {
		display: none;
	}

	> .chapter + .chapter {
		break-before: column;
	}
}

.horizontalPaged {
	touch-action: pan-y;
}

.horizontalScroll {
	touch-action: pan-x;
}

.verticalPaged {
	display: block;
	height: max(300px, calc(100dvh - var(--MI-stickyTop, 0px) - 156px));
	overflow-x: hidden;
	overflow-y: auto;
	overscroll-behavior-y: contain;
	scrollbar-width: none;
	touch-action: pan-x;

	&::-webkit-scrollbar {
		display: none;
	}
}

.chapter {
	min-width: 0;
}

.chapterTop {
	display: flex;
	align-items: center;
	justify-content: center;
	min-height: 32px;
	margin-bottom: 8px;
}

.chapterFooter {
	display: flex;
	align-items: center;
	justify-content: center;
	gap: 12px;
	min-height: 56px;
	padding: 8px 0 24px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 54%, transparent);
	font-size: 0.85em;
	text-align: center;
}

.chapterNavButton {
	display: inline-flex;
	align-items: center;
	gap: 4px;
	padding: 4px 8px;
	border-radius: 8px;
	color: inherit;
	font: inherit;
	cursor: pointer;

	&:hover:not(:disabled) {
		background: var(--MI_THEME-panelHighlight);
		color: var(--MI_THEME-fg);
	}

	&:disabled {
		opacity: 0.35;
		cursor: default;
	}
}

.chapterPosition {
	font-size: 0.95em;
	font-variant-numeric: tabular-nums;
	white-space: nowrap;
}

.end {
	display: inline-flex;
	align-items: center;
	gap: 12px;

	&::before,
	&::after {
		width: 32px;
		height: 0.5px;
		background: var(--MI_THEME-divider);
		content: '';
	}
}

@container (max-width: 560px) {
	.page {
		padding: 8px 0 28px;
	}
}

</style>
