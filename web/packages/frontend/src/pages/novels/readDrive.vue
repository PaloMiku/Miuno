<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :actions="headerActions">
	<template #leading>
		<MkA class="_button" :class="$style.backLink" to="/novels?tab=shelf" :aria-label="t.shelf" :title="t.shelf">
			<i class="ti ti-chevron-left"></i>
		</MkA>
	</template>
	<Teleport v-if="book" to="head">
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
		<div class="_spacer" :style="{ '--MI_SPACER-w': reader.width + 'px' }">
			<MkLoading v-if="loading"/>
			<MkError v-else-if="failed" @retry="load"/>
			<template v-else-if="book && chapter">
				<div :class="$style.readerLayout">
					<div :class="$style.readerMain">
						<div ref="contentEl" class="_gaps">
							<article
								ref="pageEl"
								class="_selectable"
								:class="[$style.page, $style['layout_' + reader.layout], { [$style.horizontalPaged]: isHorizontalPaged, [$style.horizontalScroll]: isHorizontalScroll, [$style.verticalPaged]: isVerticalPaged }]"
								:style="fontStyle"
								@scroll.passive="onContentScroll"
								@click="onContentClick"
								@wheel="onContentWheel"
								@touchstart.passive="onContentTouchStart"
								@touchend.passive="onContentTouchEnd"
							>
								<header :class="$style.chapterHeader">
									<h1>{{ chapterTitle }}</h1>
								</header>
								<div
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
									<p v-for="(paragraph, index) in paragraphList" :key="index" :class="$style.paragraph">
										<NovelRichText :text="paragraph" :textColoring="reader.textColoring"/>
									</p>
								</div>
							</article>
						</div>
					</div>
				</div>
			</template>
		</div>
	</div>

	<Teleport to="body">
		<Transition
			:enterActiveClass="prefer.s.animation ? $style.drawerEnterActive : ''"
			:leaveActiveClass="prefer.s.animation ? $style.drawerLeaveActive : ''"
			:enterFromClass="prefer.s.animation ? $style.drawerEnterFrom : ''"
			:leaveToClass="prefer.s.animation ? $style.drawerLeaveTo : ''"
		>
			<div v-if="drawer != null" :class="$style.settingsOverlay" @click.self="drawer = null">
				<aside :class="$style.settingsPanel" role="dialog" aria-modal="true" :aria-label="drawer === 'settings' ? t.readerSettings : t.readerContents">
					<header :class="$style.settingsHeader">
						<strong v-if="drawer === 'catalog'"><i class="ti ti-list"></i> {{ t.readerContents }}</strong>
						<strong v-else><i class="ti ti-adjustments"></i> {{ t.readerSettings }}</strong>
						<button class="_button" :class="$style.settingsClose" :aria-label="i18n.ts.close" @click="drawer = null">
							<i class="ti ti-x"></i>
						</button>
					</header>
					<NovelReaderSettings v-if="drawer === 'settings'" :reader="reader"/>
					<div v-else :class="$style.catalogBody">
						<section v-for="group in catalogGroups" :key="group.key" :class="$style.catalogGroup">
							<button
								v-if="group.title"
								type="button"
								class="_button"
								:class="$style.catalogGroupTitle"
								:aria-expanded="!isCatalogGroupCollapsed(group.key)"
								@click="toggleCatalogGroup(group.key)"
							>
								<span :class="$style.catalogGroupTitleText">
									<i
										class="ti ti-chevron-down"
										:class="[$style.catalogGroupChevron, { [$style.collapsed]: isCatalogGroupCollapsed(group.key) }]"
									></i>
									<strong>{{ convertChineseText(group.title, reader.chineseConversion) }}</strong>
								</span>
								<small>{{ group.items.length }}</small>
							</button>
							<template v-if="!group.title || !isCatalogGroupCollapsed(group.key)">
								<button
									v-for="entry in group.items"
									:key="entry.chapter.id"
									type="button"
									class="_button"
									:class="[$style.catalogItem, { [$style.catalogItemActive]: entry.index === currentIndex }]"
									:aria-current="entry.index === currentIndex ? 'page' : undefined"
									@click="selectChapter(entry.index)"
								>
									<span :class="$style.catalogIndex">{{ entry.index + 1 }}</span>
									<span :class="$style.catalogItemTitle">{{ convertChineseText(entry.chapter.title || t.chapterTitle + ' ' + (entry.index + 1), reader.chineseConversion) }}</span>
								</button>
							</template>
						</section>
					</div>
				</aside>
			</div>
		</Transition>
	</Teleport>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { getScrollContainer } from '@@/js/scroll.js';
import NovelReaderSettings from './NovelReaderSettings.vue';
import NovelRichText from './NovelRichText.vue';
import { convertChineseText } from './chineseConversion.js';
import { parseLocalBook } from './localBooks.js';
import { readReaderPreferences, writeReaderPreferences } from './reader.js';
import { readerFontFamily, readerFontStylesheets, retryFontStylesheet } from './readerFonts.js';
import type { LocalBook, LocalBookChapter } from './localBooks.js';
import type { PageHeaderItem } from '@/types/page-header.js';
import MkError from '@/components/global/MkError.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { prefer } from '@/preferences.js';
import { misskeyApi } from '@/utility/misskey-api.js';
import { definePage } from '@/page.js';

const props = defineProps<{
	fileId: string;
}>();

const t = i18n.ts._novels;
const book = ref<LocalBook | null>(null);
const currentIndex = ref(0);
const loading = ref(false);
const failed = ref(false);
const drawer = ref<'settings' | 'catalog' | null>(null);
const contentEl = ref<HTMLElement | null>(null);
const pageEl = ref<HTMLElement | null>(null);
const reader = reactive(readReaderPreferences());
const isHorizontalPaged = computed(() => reader.pageTurn === 'horizontal-paged');
const isHorizontalScroll = computed(() => reader.pageTurn === 'horizontal-scroll');
const isVerticalPaged = computed(() => reader.pageTurn === 'vertical-paged');
const isHorizontal = computed(() => isHorizontalPaged.value || isHorizontalScroll.value);
const horizontalPage = ref(1);
const horizontalPageCount = ref(1);
const verticalPage = ref(1);
const verticalPageCount = ref(1);
const horizontalTurning = ref(false);
const verticalTurning = ref(false);
let lastPagedWheel = 0;
let touchStart: { x: number; y: number } | null = null;
const fontStylesheets = computed(() => readerFontStylesheets(reader));
const fontStyle = computed(() => ({ '--novel-reading-font': readerFontFamily(reader) }));
const bodyStyle = computed(() => ({
	fontSize: `${reader.fontSize}px`,
	lineHeight: String(reader.lineHeight),
	letterSpacing: `${reader.letterSpacing}em`,
	'--novel-paragraph-gap': `${reader.paragraphSpacing}em`,
}));

let generation = 0;
let controller: AbortController | null = null;
let resizeObserver: ResizeObserver | null = null;
let pendingEdge: 'start' | 'end' = 'start';

type DriveCatalogGroup = {
	key: string;
	title: string | null;
	items: Array<{ chapter: LocalBookChapter; index: number }>;
};

const collapsedCatalogGroups = ref<Set<string>>(new Set());
const catalogGroups = computed<DriveCatalogGroup[]>(() => {
	const groups: DriveCatalogGroup[] = [];
	const items = book.value?.chapters ?? [];
	for (let index = 0; index < items.length; index++) {
		const item = items[index];
		const title = item.volume;
		const last = groups.at(-1);
		if (last != null && last.title === title) {
			last.items.push({ chapter: item, index });
		} else {
			groups.push({ key: index + ':' + (title ?? ''), title, items: [{ chapter: item, index }] });
		}
	}
	return groups;
});

function isCatalogGroupCollapsed(key: string): boolean {
	return collapsedCatalogGroups.value.has(key);
}

function collapseInactiveCatalogGroups(): Set<string> {
	const collapsed = new Set<string>();
	for (const group of catalogGroups.value) {
		if (!group.items.some(entry => entry.index === currentIndex.value)) collapsed.add(group.key);
	}
	return collapsed;
}

function revealCatalogGroup(index: number): void {
	const group = catalogGroups.value.find(item => item.items.some(entry => entry.index === index));
	if (group == null || !collapsedCatalogGroups.value.has(group.key)) return;
	const next = new Set(collapsedCatalogGroups.value);
	next.delete(group.key);
	collapsedCatalogGroups.value = next;
}

function toggleCatalogGroup(key: string): void {
	const next = new Set(collapsedCatalogGroups.value);
	if (next.has(key)) next.delete(key);
	else next.add(key);
	collapsedCatalogGroups.value = next;
}

const chapter = computed(() => book.value?.chapters[currentIndex.value] ?? null);
const chapterTitle = computed(() => {
	const item = chapter.value;
	if (item == null) return '';
	return convertChineseText(item.title || `${t.chapterTitle} ${currentIndex.value + 1}`, reader.chineseConversion);
});
const paragraphList = computed(() => {
	const item = chapter.value;
	if (item == null) return [];
	return item.paragraphs.map(paragraph => convertChineseText(paragraph, reader.chineseConversion));
});
const headerActions = computed<PageHeaderItem[]>(() => book.value == null ? [] : [
	{
		icon: 'ti ti-list',
		text: t.readerContents,
		highlighted: drawer.value === 'catalog',
		handler: () => {
			drawer.value = drawer.value === 'catalog' ? null : 'catalog';
		},
	},
	{
		icon: 'ti ti-adjustments',
		text: t.readerSettings,
		highlighted: drawer.value === 'settings',
		handler: () => {
			drawer.value = drawer.value === 'settings' ? null : 'settings';
		},
	},
]);

function progressKey(): string {
	return `miux:novels:drive:progress:${$i?.id ?? 'guest'}:${props.fileId}`;
}

function saveProgress(): void {
	const item = chapter.value;
	if (item == null) return;
	try {
		localStorage.setItem(progressKey(), JSON.stringify({ chapterId: item.id, index: currentIndex.value }));
	} catch {
		// Storage may be unavailable.
	}
}

function restoreChapter(parsed: LocalBook): number {
	try {
		const raw = localStorage.getItem(progressKey());
		if (raw == null) return 0;
		const saved = JSON.parse(raw) as { chapterId?: unknown; index?: unknown };
		if (typeof saved.chapterId === 'string') {
			const byId = parsed.chapters.findIndex(item => item.id === saved.chapterId);
			if (byId >= 0) return byId;
		}
		if (typeof saved.index === 'number' && Number.isInteger(saved.index) && saved.index >= 0 && saved.index < parsed.chapters.length) {
			return saved.index;
		}
	} catch {
		// Ignore malformed progress.
	}
	return 0;
}

async function load(): Promise<void> {
	const run = ++generation;
	controller?.abort();
	const current = new AbortController();
	controller = current;
	loading.value = true;
	failed.value = false;
	book.value = null;
	currentIndex.value = 0;
	try {
		const driveFile = await misskeyApi('drive/files/show', { fileId: props.fileId }, undefined, current.signal);
		if (driveFile.url == null) throw new Error('The file has no download URL.');
		const response = await window.fetch(driveFile.url, { signal: current.signal });
		if (!response.ok) throw new Error(`Failed to download file: ${response.status}`);
		const blob = await response.blob();
		const localFile = new File([blob], driveFile.name, { type: driveFile.type || blob.type || 'application/octet-stream' });
		const parsed = await parseLocalBook(localFile);
		if (run !== generation || current.signal.aborted) return;
		book.value = parsed;
		currentIndex.value = restoreChapter(parsed);
		collapsedCatalogGroups.value = collapseInactiveCatalogGroups();
		saveProgress();
	} catch {
		if (run === generation && !current.signal.aborted) failed.value = true;
	} finally {
		if (run === generation) loading.value = false;
	}
}

function horizontalMetrics(container: HTMLElement): { gap: number; stride: number } {
	const parsedGap = Number.parseFloat(window.getComputedStyle(container).columnGap);
	const gap = Number.isFinite(parsedGap) ? parsedGap : 0;
	return { gap, stride: Math.max(1, container.clientWidth + gap) };
}

function updateHorizontalPagingMetrics(): void {
	const container = pageEl.value;
	if (container == null || !isHorizontalPaged.value) return;
	const { gap, stride } = horizontalMetrics(container);
	const pages = Math.max(1, Math.round((container.scrollWidth + gap) / stride));
	const page = Math.max(1, Math.min(pages, Math.round(container.scrollLeft / stride) + 1));
	horizontalPage.value = page;
	horizontalPageCount.value = pages;
}

function scrollToHorizontalPage(page: number, behavior: ScrollBehavior = prefer.s.animation ? 'smooth' : 'auto'): void {
	const container = pageEl.value;
	if (container == null || !isHorizontalPaged.value) return;
	const { stride } = horizontalMetrics(container);
	const target = Math.max(1, Math.min(horizontalPageCount.value, page));
	container.scrollTo({ left: (target - 1) * stride, behavior });
}

function updateVerticalPagingMetrics(): void {
	const container = pageEl.value;
	if (container == null || !isVerticalPaged.value) return;
	const pageHeight = Math.max(1, container.clientHeight);
	const maxScroll = Math.max(0, container.scrollHeight - pageHeight);
	const pages = Math.max(1, Math.ceil(maxScroll / pageHeight) + 1);
	verticalPageCount.value = pages;
	verticalPage.value = Math.max(1, Math.min(pages, Math.round(container.scrollTop / pageHeight) + 1));
}

function scrollToVerticalPage(page: number, behavior: ScrollBehavior = prefer.s.animation ? 'smooth' : 'auto'): void {
	const container = pageEl.value;
	if (container == null || !isVerticalPaged.value) return;
	const pageHeight = Math.max(1, container.clientHeight);
	const maxScroll = Math.max(0, container.scrollHeight - pageHeight);
	const maxPage = Math.ceil(maxScroll / pageHeight);
	const target = Math.max(1, Math.min(maxPage + 1, page));
	container.scrollTo({ top: target >= maxPage + 1 ? maxScroll : (target - 1) * pageHeight, behavior });
}

function onContentScroll(event: Event): void {
	if (event.target !== pageEl.value) return;
	if (isHorizontalPaged.value) updateHorizontalPagingMetrics();
	else if (isVerticalPaged.value) updateVerticalPagingMetrics();
}

function turnHorizontalPage(delta: number): void {
	if (horizontalTurning.value) return;
	const total = book.value?.chapters.length ?? 1;
	horizontalTurning.value = true;
	try {
		if (delta > 0) {
			if (horizontalPage.value < horizontalPageCount.value) scrollToHorizontalPage(horizontalPage.value + 1);
			else if (currentIndex.value < total - 1) goChapter(1, 'start');
		} else {
			if (horizontalPage.value > 1) scrollToHorizontalPage(horizontalPage.value - 1);
			else if (currentIndex.value > 0) goChapter(-1, 'end');
		}
	} finally {
		horizontalTurning.value = false;
	}
}

function turnVerticalPage(delta: number): void {
	if (verticalTurning.value) return;
	const total = book.value?.chapters.length ?? 1;
	const container = pageEl.value;
	if (container == null || !isVerticalPaged.value) return;
	verticalTurning.value = true;
	try {
		const maxScroll = Math.max(0, container.scrollHeight - container.clientHeight);
		const page = Math.round(container.scrollTop / Math.max(1, container.clientHeight)) + 1;
		if (delta > 0) {
			if (container.scrollTop >= maxScroll - 2) {
				if (currentIndex.value < total - 1) goChapter(1, 'start');
			} else {
				scrollToVerticalPage(Math.min(verticalPageCount.value, page + 1));
			}
		} else if (container.scrollTop <= 2) {
			if (currentIndex.value > 0) goChapter(-1, 'end');
		} else {
			scrollToVerticalPage(Math.max(1, page - 1));
		}
	} finally {
		verticalTurning.value = false;
	}
}

function isEditableTarget(target: EventTarget | null): boolean {
	return target instanceof Element && target.closest('input, textarea, select, [contenteditable="true"]') != null;
}

function verticalScrollContainer(): HTMLElement | null {
	const page = pageEl.value;
	return page == null ? null : getScrollContainer(page);
}

function verticalScrollTop(): number {
	const container = verticalScrollContainer();
	return container == null ? window.scrollY : container.scrollTop;
}

function verticalScrollMax(): number {
	const container = verticalScrollContainer();
	return container == null
		? Math.max(0, window.document.documentElement.scrollHeight - window.innerHeight)
		: Math.max(0, container.scrollHeight - container.clientHeight);
}

function setVerticalScrollTop(top: number, behavior: ScrollBehavior = 'auto'): void {
	const container = verticalScrollContainer();
	if (container == null) window.scrollTo({ top, behavior });
	else container.scrollTo({ top, behavior });
}

function onContentWheel(event: WheelEvent): void {
	if (drawer.value != null) return;
	if (event.ctrlKey || event.metaKey || event.altKey) return;
	const total = book.value?.chapters.length ?? 1;
	if (isHorizontalPaged.value) {
		const delta = Math.abs(event.deltaX) >= Math.abs(event.deltaY) ? event.deltaX : event.deltaY;
		if (Math.abs(delta) < 8) return;
		event.preventDefault();
		const now = performance.now();
		if (now - lastPagedWheel < 180) return;
		lastPagedWheel = now;
		turnHorizontalPage(delta > 0 ? 1 : -1);
		return;
	}
	if (isVerticalPaged.value) {
		if (Math.abs(event.deltaY) <= Math.abs(event.deltaX) || Math.abs(event.deltaY) < 8) return;
		event.preventDefault();
		const now = performance.now();
		if (now - lastPagedWheel < 180) return;
		lastPagedWheel = now;
		turnVerticalPage(event.deltaY > 0 ? 1 : -1);
		return;
	}
	if (isHorizontalScroll.value) {
		const delta = Math.abs(event.deltaX) > Math.abs(event.deltaY) ? event.deltaX : event.deltaY;
		if (Math.abs(delta) < 1) return;
		const container = pageEl.value;
		if (container == null) return;
		event.preventDefault();
		const maxScroll = Math.max(0, container.scrollWidth - container.clientWidth);
		if (delta > 0 && container.scrollLeft >= maxScroll - 2) {
			const now = performance.now();
			if (now - lastPagedWheel < 360) return;
			lastPagedWheel = now;
			if (currentIndex.value < total - 1) goChapter(1, 'start');
		} else if (delta < 0 && container.scrollLeft <= 2) {
			const now = performance.now();
			if (now - lastPagedWheel < 360) return;
			lastPagedWheel = now;
			if (currentIndex.value > 0) goChapter(-1, 'end');
		} else {
			container.scrollLeft += delta;
		}
		return;
	}
	if (reader.pageTurn === 'vertical-scroll') {
		if (Math.abs(event.deltaY) <= Math.abs(event.deltaX) || Math.abs(event.deltaY) < 8) return;
		const currentTop = verticalScrollTop();
		const atBottom = currentTop >= verticalScrollMax() - 2;
		const atTop = currentTop <= 1;
		if ((event.deltaY > 0 && atBottom) || (event.deltaY < 0 && atTop)) {
			const now = performance.now();
			if (now - lastPagedWheel < 360) return;
			lastPagedWheel = now;
			if (event.deltaY > 0 && currentIndex.value < total - 1) {
				event.preventDefault();
				goChapter(1, 'start');
			} else if (event.deltaY < 0 && currentIndex.value > 0) {
				event.preventDefault();
				goChapter(-1, 'end');
			}
		}
	}
}

function onContentClick(event: MouseEvent): void {
	if ((!isHorizontalPaged.value && !isVerticalPaged.value) || drawer.value != null) return;
	const target = event.target instanceof Element ? event.target : null;
	if (target?.closest('a, button, input, textarea, select, [contenteditable="true"]')) return;
	if (window.getSelection()?.isCollapsed === false) return;
	const container = pageEl.value;
	if (container == null) return;
	const rect = container.getBoundingClientRect();
	const x = event.clientX - rect.left;
	const y = event.clientY - rect.top;
	if (isHorizontalPaged.value) {
		if (x < rect.width * 0.25) turnHorizontalPage(-1);
		else if (x > rect.width * 0.75) turnHorizontalPage(1);
	} else if (y < rect.height * 0.25) {
		turnVerticalPage(-1);
	} else if (y > rect.height * 0.75) {
		turnVerticalPage(1);
	}
}

function onContentTouchStart(event: TouchEvent): void {
	if (drawer.value != null || event.touches.length !== 1) return;
	touchStart = { x: event.touches[0].clientX, y: event.touches[0].clientY };
}

function onContentTouchEnd(event: TouchEvent): void {
	const start = touchStart;
	touchStart = null;
	const touch = event.changedTouches[0];
	if (start == null || touch == null || drawer.value != null) return;
	const dx = touch.clientX - start.x;
	const dy = touch.clientY - start.y;
	if (Math.max(Math.abs(dx), Math.abs(dy)) < 40) return;
	const total = book.value?.chapters.length ?? 1;
	if (isVerticalPaged.value && Math.abs(dy) > Math.abs(dx)) {
		turnVerticalPage(dy < 0 ? 1 : -1);
		return;
	}
	if (isHorizontalPaged.value && Math.abs(dx) > Math.abs(dy)) {
		turnHorizontalPage(dx < 0 ? 1 : -1);
		return;
	}
	if (isHorizontalScroll.value && Math.abs(dx) > Math.abs(dy)) {
		const container = pageEl.value;
		if (container == null) return;
		const maxScroll = Math.max(0, container.scrollWidth - container.clientWidth);
		if (dx < 0 && container.scrollLeft >= maxScroll - 2 && currentIndex.value < total - 1) goChapter(1, 'start');
		else if (dx > 0 && container.scrollLeft <= 2 && currentIndex.value > 0) goChapter(-1, 'end');
		return;
	}
	if (reader.pageTurn === 'vertical-scroll' && Math.abs(dy) > Math.abs(dx)) {
		const currentTop = verticalScrollTop();
		const atBottom = currentTop >= verticalScrollMax() - 2;
		const atTop = currentTop <= 1;
		if (dy < 0 && atBottom && currentIndex.value < total - 1) goChapter(1, 'start');
		else if (dy > 0 && atTop && currentIndex.value > 0) goChapter(-1, 'end');
	}
}

function onGlobalKeydown(event: KeyboardEvent): void {
	if (book.value == null || drawer.value != null || isEditableTarget(event.target)) return;
	if (event.ctrlKey || event.metaKey || event.altKey) return;
	const total = book.value.chapters.length;
	if (isHorizontalPaged.value) {
		if (event.key === 'ArrowLeft' || event.key === 'PageUp') {
			event.preventDefault();
			turnHorizontalPage(-1);
		} else if (event.key === 'ArrowRight' || event.key === 'PageDown' || event.key === ' ') {
			event.preventDefault();
			turnHorizontalPage(event.shiftKey ? -1 : 1);
		}
		return;
	}
	if (isVerticalPaged.value) {
		const previous = event.key === 'ArrowUp' || event.key === 'PageUp' || (event.key === ' ' && event.shiftKey);
		const next = event.key === 'ArrowDown' || event.key === 'PageDown' || (event.key === ' ' && !event.shiftKey);
		if (previous || next) {
			event.preventDefault();
			turnVerticalPage(previous ? -1 : 1);
		}
		return;
	}
	if (isHorizontalScroll.value) {
		const previous = event.key === 'ArrowLeft' || event.key === 'ArrowUp' || event.key === 'PageUp' || (event.key === ' ' && event.shiftKey);
		const next = event.key === 'ArrowRight' || event.key === 'ArrowDown' || event.key === 'PageDown' || (event.key === ' ' && !event.shiftKey);
		if (!previous && !next) return;
		event.preventDefault();
		const container = pageEl.value;
		if (container == null) return;
		const maxScroll = Math.max(0, container.scrollWidth - container.clientWidth);
		if (next && container.scrollLeft >= maxScroll - 2) {
			if (currentIndex.value < total - 1) goChapter(1, 'start');
		} else if (previous && container.scrollLeft <= 2) {
			if (currentIndex.value > 0) goChapter(-1, 'end');
		} else {
			container.scrollBy({ left: (next ? 1 : -1) * container.clientWidth * 0.8, behavior: prefer.s.animation ? 'smooth' : 'auto' });
		}
		return;
	}
	if (reader.pageTurn === 'vertical-scroll') {
		const next = event.key === 'ArrowDown' || event.key === 'PageDown' || (event.key === ' ' && !event.shiftKey);
		const previous = event.key === 'ArrowUp' || event.key === 'PageUp' || (event.key === ' ' && event.shiftKey);
		if (!previous && !next) return;
		const currentTop = verticalScrollTop();
		const atBottom = currentTop >= verticalScrollMax() - 2;
		const atTop = currentTop <= 1;
		if (next && atBottom) {
			event.preventDefault();
			if (currentIndex.value < total - 1) goChapter(1, 'start');
		} else if (previous && atTop) {
			event.preventDefault();
			if (currentIndex.value > 0) goChapter(-1, 'end');
		}
	}
}

function goChapter(delta: number, edge: 'start' | 'end' = 'start'): void {
	const target = book.value;
	if (target == null) return;
	const next = Math.min(target.chapters.length - 1, Math.max(0, currentIndex.value + delta));
	if (next === currentIndex.value) return;
	pendingEdge = edge;
	currentIndex.value = next;
	revealCatalogGroup(next);
	saveProgress();
}

function selectChapter(index: number): void {
	const next = Math.min((book.value?.chapters.length ?? 1) - 1, Math.max(0, index));
	if (next === currentIndex.value) {
		drawer.value = null;
		return;
	}
	pendingEdge = 'start';
	currentIndex.value = next;
	revealCatalogGroup(next);
	saveProgress();
	drawer.value = null;
}

watch(chapter, () => {
	void nextTick(() => {
		const container = pageEl.value;
		if (isHorizontalPaged.value && container != null) {
			updateHorizontalPagingMetrics();
			scrollToHorizontalPage(pendingEdge === 'end' ? horizontalPageCount.value : 1, 'auto');
			updateHorizontalPagingMetrics();
			window.scrollTo(0, 0);
		} else if (isHorizontalScroll.value && container != null) {
			container.scrollLeft = pendingEdge === 'end' ? container.scrollWidth : 0;
			window.scrollTo(0, 0);
		} else if (isVerticalPaged.value && container != null) {
			updateVerticalPagingMetrics();
			scrollToVerticalPage(pendingEdge === 'end' ? verticalPageCount.value : 1, 'auto');
			updateVerticalPagingMetrics();
			window.scrollTo(0, 0);
		} else if (pendingEdge === 'end') {
			setVerticalScrollTop(verticalScrollMax());
		} else {
			window.scrollTo(0, 0);
			setVerticalScrollTop(0);
		}
	});
}, { flush: 'post' });

let appliedPageTurn = reader.pageTurn;

watch(() => reader.pageTurn, async () => {
	await nextTick();
	pendingEdge = 'start';
	const container = pageEl.value;
	if (container == null) return;
	if (isHorizontalPaged.value) {
		window.scrollTo(0, 0);
		updateHorizontalPagingMetrics();
		scrollToHorizontalPage(1, 'auto');
	} else if (isHorizontalScroll.value) {
		window.scrollTo(0, 0);
		container.scrollLeft = 0;
	} else if (isVerticalPaged.value) {
		window.scrollTo(0, 0);
		updateVerticalPagingMetrics();
		scrollToVerticalPage(1, 'auto');
	} else {
		window.scrollTo(0, 0);
		setVerticalScrollTop(0);
	}
});

watch(reader, async () => {
	writeReaderPreferences(reader);
	const turnChanged = appliedPageTurn !== reader.pageTurn;
	appliedPageTurn = reader.pageTurn;
	await nextTick();
	if (turnChanged) return;
	const container = pageEl.value;
	if (container == null) return;
	if (isHorizontalPaged.value) {
		const current = horizontalPage.value;
		updateHorizontalPagingMetrics();
		scrollToHorizontalPage(Math.min(current, horizontalPageCount.value), 'auto');
	} else if (isVerticalPaged.value) {
		const current = verticalPage.value;
		updateVerticalPagingMetrics();
		scrollToVerticalPage(Math.min(current, verticalPageCount.value), 'auto');
	}
}, { flush: 'post' });

watch(pageEl, (el) => {
	resizeObserver?.disconnect();
	resizeObserver = null;
	if (el == null) return;
	resizeObserver = new ResizeObserver(() => {
		if (pageEl.value !== el) return;
		if (isHorizontalPaged.value) {
			const ratio = horizontalPageCount.value > 1 ? (horizontalPage.value - 1) / (horizontalPageCount.value - 1) : 0;
			updateHorizontalPagingMetrics();
			const target = Math.round(ratio * Math.max(0, horizontalPageCount.value - 1)) + 1;
			scrollToHorizontalPage(target, 'auto');
		} else if (isVerticalPaged.value) {
			const ratio = verticalPageCount.value > 1 ? (verticalPage.value - 1) / (verticalPageCount.value - 1) : 0;
			updateVerticalPagingMetrics();
			const target = Math.round(ratio * Math.max(0, verticalPageCount.value - 1)) + 1;
			scrollToVerticalPage(target, 'auto');
		}
	});
	resizeObserver.observe(el);
}, { flush: 'post' });

watch([() => props.fileId, () => $i?.id], () => {
	void load();
}, { immediate: true });

onMounted(() => {
	window.addEventListener('keydown', onGlobalKeydown);
});

onBeforeUnmount(() => {
	generation++;
	controller?.abort();
	resizeObserver?.disconnect();
	resizeObserver = null;
	window.removeEventListener('keydown', onGlobalKeydown);
});

definePage(() => {
	const title = book.value?.title;
	const author = book.value?.author;
	return {
		title: title != null && title !== '' ? title : t.name,
		subtitle: author != null && author !== '' ? author : undefined,
		icon: 'ti ti-book',
	};
});
</script>

<style lang="scss" module>
.surface {
	background: var(--MI_THEME-bg);
	color: var(--MI_THEME-fg);
	min-height: calc(100cqh - var(--MI-stickyTop, 0px));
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
}

.readerLayout {
	display: flex;
	justify-content: center;
	min-width: 0;
}

.readerMain {
	min-width: 0;
	width: 100%;
	container-type: inline-size;
}

.page {
	min-width: 0;
	padding: clamp(8px, 2.5cqi, 20px) 0 clamp(20px, 5cqi, 44px);
	overflow-wrap: anywhere;
}

.horizontalPaged,
.horizontalScroll {
	display: block;
	height: max(300px, calc(100dvh - var(--MI-stickyTop, 0px) - 48px));
	padding-block: 8px 16px;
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
}

.horizontalPaged {
	touch-action: pan-y;
}

.horizontalScroll {
	touch-action: pan-x;
}

.verticalPaged {
	display: block;
	height: max(300px, calc(100dvh - var(--MI-stickyTop, 0px) - 48px));
	padding-block: 8px 16px;
	overflow-x: hidden;
	overflow-y: auto;
	overscroll-behavior-y: contain;
	scrollbar-width: none;
	touch-action: pan-x;

	&::-webkit-scrollbar {
		display: none;
	}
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

	> p:last-child {
		margin-bottom: 0;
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
}

.layout_han {
	.body > p {
		hyphens: auto;
	}

	.chapterHeader h1 {
		letter-spacing: 0.05em;
	}
}

.layout_typo {
	.chapterHeader h1 {
		font-weight: 300;
		line-height: 1.35;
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
}

.layout_typebase {
	.chapterHeader h1 {
		font-size: 2.35em;
		font-weight: 700;
		line-height: 1.1;
		letter-spacing: -0.02em;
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
	padding: 8px 14px 8px 18px;
	font-size: 0.95em;

	strong {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		min-width: 0;
	}
}

.settingsClose {
	display: grid;
	flex-shrink: 0;
	place-items: center;
	width: 32px;
	height: 32px;
	border-radius: 8px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 60%, transparent);

	&:hover {
		background: var(--MI_THEME-panelHighlight);
		color: var(--MI_THEME-fg);
	}
}

.catalogBody {
	flex: 1;
	min-height: 0;
	padding: 8px 12px 14px;
	overflow: auto;
	overscroll-behavior: contain;
}

.catalogGroup {
	display: flex;
	flex-direction: column;
	gap: 2px;

	& + & {
		margin-top: 10px;
	}
}

.catalogGroupTitle {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 8px;
	width: 100%;
	padding: 6px 8px;
	border-radius: 7px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 78%, transparent);
	font-size: 0.86em;
	text-align: left;

	&:hover {
		background: var(--MI_THEME-panelHighlight);
	}

	strong {
		overflow-wrap: anywhere;
	}

	small {
		flex-shrink: 0;
		color: color-mix(in srgb, var(--MI_THEME-fg) 55%, transparent);
	}
}

.catalogGroupTitleText {
	display: inline-flex;
	align-items: center;
	gap: 4px;
	min-width: 0;
}

.catalogGroupChevron {
	flex-shrink: 0;
	font-size: 0.9em;
	transition: transform 0.15s ease;

	&.collapsed {
		transform: rotate(-90deg);
	}
}

.catalogItem {
	display: flex;
	align-items: center;
	gap: 10px;
	width: 100%;
	min-width: 0;
	padding: 9px 8px;
	border-radius: 8px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 76%, transparent);
	text-align: left;
	overflow-wrap: anywhere;

	&:hover {
		background: var(--MI_THEME-panelHighlight);
		color: var(--MI_THEME-fg);
	}
}

.catalogItemActive {
	background: var(--MI-softAccentBg);
	color: var(--MI_THEME-accent);
}

.catalogIndex {
	flex-shrink: 0;
	min-width: 22px;
	font-size: 0.76em;
	font-variant-numeric: tabular-nums;
	opacity: 0.65;
}

.catalogItemTitle {
	min-width: 0;
	font-size: 0.88em;
	line-height: 1.45;
}

.drawerEnterActive,
.drawerLeaveActive {
	transition: opacity 180ms ease;
}

.drawerEnterFrom,
.drawerLeaveTo {
	opacity: 0;
}
</style>
