<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
	<Transition
		:enterActiveClass="prefer.s.animation ? $style.settingsDrawerEnterActive : ''"
		:leaveActiveClass="prefer.s.animation ? $style.settingsDrawerLeaveActive : ''"
		:enterFromClass="prefer.s.animation ? $style.settingsDrawerEnterFrom : ''"
		:leaveToClass="prefer.s.animation ? $style.settingsDrawerLeaveTo : ''"
	>
		<div v-if="drawer != null" :class="$style.settingsOverlay" @click.self="closeDrawer">
			<aside :class="$style.settingsPanel" role="dialog" aria-modal="true" :aria-label="drawerTitles[drawer]">
				<header :class="$style.settingsHeader">
					<strong v-if="drawer === 'catalog'"><i class="ti ti-list"></i> {{ t.readerContents }}</strong>
					<strong v-else-if="drawer === 'comments'"><i class="ti ti-message"></i> {{ t.commentSidebar }}</strong>
					<strong v-else><i class="ti ti-adjustments"></i> {{ t.readerSettings }}</strong>
					<button class="_button" :class="$style.settingsClose" :aria-label="i18n.ts.close" @click="closeDrawer">
						<i class="ti ti-x"></i>
					</button>
				</header>

				<NovelCommentsPanel
					v-if="drawer === 'comments' && bookId"
					:key="chapterId + ':' + ($i?.id ?? 'guest')"
					v-model:tab="tab"
					v-model:selectedParagraph="selectedParagraph"
					:bookId="bookId"
					:focusId="focusId"
					:chapterId="chapterId"
					@refreshCounts="refreshCounts"
				/>
				<div v-else-if="drawer === 'catalog'" :class="$style.catalogBody">
					<div v-if="catalogChapterCount > 1" :class="$style.catalogToolbar">
						<MkButton small rounded @click="toggleCatalogOrder">
							<i class="ti ti-arrows-sort"></i> {{ catalogOrderLabel }}
						</MkButton>
					</div>
					<MkLoading v-if="catalogLoading && catalogChapters.length === 0"/>
					<MkResult v-else-if="catalogFailed && catalogChapters.length === 0" type="error" :text="t.loadError">
						<MkButton primary rounded @click="fetchCatalogPage(bookId)">
							<i class="ti ti-refresh"></i> {{ i18n.ts.retry }}
						</MkButton>
					</MkResult>
					<div v-else :class="$style.catalogList">
						<section v-for="(group, index) in catalogGroups" :key="catalogGroupKey(group)" :class="$style.catalogGroup">
							<button
								v-if="group.volume || catalogVolumes.length"
								type="button"
								class="_button"
								:class="$style.catalogGroupTitle"
								:aria-expanded="!isCatalogGroupCollapsed(group, index)"
								@click="toggleCatalogGroup(group, index)"
							>
								<span :class="$style.catalogGroupTitleText">
									<i
										class="ti ti-chevron-down"
										:class="[$style.catalogGroupChevron, { [$style.collapsed]: isCatalogGroupCollapsed(group, index) }]"
									></i>
									<strong>{{ group.volume ? convertChineseText(group.volume.title, reader.chineseConversion) : t.noVolume }}</strong>
								</span>
								<small>{{ group.volume ? group.volume.chapterCount : group.chapters.length }}</small>
							</button>
							<template v-if="!isCatalogGroupCollapsed(group, index)">
								<component
									:is="bookId ? MkA : 'button'"
									v-bind="bookId ? { to: '/novels/' + chapter.id } : { type: 'button' }"
									v-for="chapter in group.chapters"
									:key="chapter.id"
									class="_button"
									:class="[$style.catalogItem, { [$style.catalogItemActive]: chapter.id === currentId }]"
									:aria-current="chapter.id === currentId ? 'page' : undefined"
									@click="selectChapter(chapter.id)"
								>
									<span :class="$style.catalogItemTitle">
										<span v-if="chapter.number">{{ chapter.number }} · </span>{{ convertChineseText(chapter.title, reader.chineseConversion) }}
										<small v-if="chapter.draft" :class="$style.catalogBadge">{{ i18n.ts.draft }}</small>
									</span>
									<small v-if="chapter.excerpt" :class="$style.catalogExcerpt">{{ convertChineseText(chapter.excerpt, reader.chineseConversion) }}</small>
									<small v-if="chapter.length != null" :class="$style.catalogMeta">{{ chapter.length.toLocaleString() }} {{ t.characters }}</small>
								</component>
							</template>
						</section>
						<MkLoading v-if="catalogLoading"/>
						<MkInfo v-else-if="catalogFailed" warn>
							<div :class="$style.catalogErrorRow">
								<span>{{ t.loadError }}</span>
								<MkButton small @click="fetchCatalogPage(bookId)">{{ i18n.ts.retry }}</MkButton>
							</div>
						</MkInfo>
						<MkButton v-else-if="catalogMore" full @click="fetchCatalogPage(bookId)">
							<i class="ti ti-chevron-down"></i> {{ i18n.ts.loadMore }}
						</MkButton>
					</div>
				</div>
				<NovelReaderSettings v-else-if="drawer === 'settings'" :reader="reader" :comments="bookId != null"/>
			</aside>
		</div>
	</Transition>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import NovelCommentsPanel from './NovelCommentsPanel.vue';
import NovelReaderSettings from './NovelReaderSettings.vue';
import { BOOK_PAGE_SIZE, fetchBookChapters, fetchBookVolumes } from './books.js';
import { convertChineseText } from './chineseConversion.js';
import type { BookChapter, BookVolume } from './books.js';
import { groupLocalChapters } from './localBooks.js';
import type { LocalBookChapter } from './localBooks.js';
import type { ReaderPreferences } from './reader.js';
import MkButton from '@/components/MkButton.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkA from '@/components/global/MkA.vue';
import MkResult from '@/components/global/MkResult.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { prefer } from '@/preferences.js';

const props = defineProps<{
	reader: ReaderPreferences;
	bookId?: string;
	currentId: string;
	localChapters?: LocalBookChapter[];
	chapterId: string;
	focusId?: string;
}>();
const emit = defineEmits<{
	refreshCounts: [chapterId: string];
	selectChapter: [id: string];
}>();
const t = i18n.ts._novels;
const drawerTitles = { settings: t.readerSettings, catalog: t.readerContents, comments: t.commentSidebar };
type ReaderDrawer = keyof typeof drawerTitles;
const drawer = defineModel<ReaderDrawer | null>('drawer', { required: true });
const tab = defineModel<'chapter' | 'paragraph' | 'book'>('tab', { required: true });
const selectedParagraph = defineModel<number | null>('selectedParagraph', { required: true });
const catalogChapters = ref<BookChapter[]>([]);
const catalogVolumes = ref<BookVolume[]>([]);
const catalogGroupOverrides = ref(new Map<string, boolean>());
const catalogOrder = ref<'oldest' | 'newest'>('oldest');
const catalogOrderLabel = computed(() => catalogOrder.value === 'oldest' ? t.oldestFirst : t.newestFirst);
const catalogChapterCount = computed(() => props.localChapters?.length ?? catalogChapters.value.length);
type CatalogChapter = Pick<BookChapter, 'id' | 'title'> & Partial<Pick<BookChapter, 'draft' | 'excerpt' | 'length' | 'position'>> & { number?: number };
type CatalogGroup = {
	key?: string;
	volumeId: string | null;
	volume: Pick<BookVolume, 'title' | 'chapterCount'> | null;
	chapters: CatalogChapter[];
};

const catalogGroups = computed<CatalogGroup[]>(() => {
	const oldest: CatalogGroup[] = [];
	if (props.localChapters) {
		oldest.push(...groupLocalChapters(props.localChapters, (chapter, index) => ({
			id: chapter.id, title: chapter.title, number: index + 1,
		})).map((group, index) => ({ ...group, key: `${group.volumeId ?? 'ungrouped'}:${index}` })));
	} else {
		// The API pages chapters newest-first for cursor pagination; build the base list in global reading order.
		const orderedChapters = [...catalogChapters.value].sort((a, b) => a.position - b.position || a.id.localeCompare(b.id));
		if (catalogVolumes.value.length === 0) {
			oldest.push({ key: 'ungrouped', volumeId: null, volume: null, chapters: orderedChapters });
		} else {
			const volumesById = new Map(catalogVolumes.value.map(volume => [volume.id, volume]));
			for (const chapter of orderedChapters) {
				const volumeId = chapter.volumeId != null && volumesById.has(chapter.volumeId) ? chapter.volumeId : null;
				let group = oldest.at(-1);
				if (!group || group.volumeId !== volumeId) {
					group = {
						key: `${volumeId ?? 'ungrouped'}:${oldest.length}`,
						volumeId,
						volume: volumeId ? volumesById.get(volumeId) ?? null : null,
						chapters: [],
					};
					oldest.push(group);
				}
				group.chapters.push(chapter);
			}
		}
	}
	if (catalogOrder.value === 'oldest') return oldest;
	return [...oldest].reverse().map(group => ({ ...group, chapters: [...group.chapters].reverse() }));
});

function toggleCatalogOrder(): void {
	catalogOrder.value = catalogOrder.value === 'oldest' ? 'newest' : 'oldest';
}

function catalogGroupKey(group: { key?: string; volumeId: string | null }): string {
	return group.key ?? group.volumeId ?? 'ungrouped';
}

const activeGroupIndex = computed(() => catalogGroups.value.findIndex(group =>
	group.chapters.some(chapter => chapter.id === props.currentId)));

function isCatalogGroupCollapsed(group: CatalogGroup, index: number): boolean {
	const override = catalogGroupOverrides.value.get(catalogGroupKey(group));
	if (override != null) return override;
	if (props.localChapters) return group.volume != null && index !== activeGroupIndex.value;
	return activeGroupIndex.value >= 0 && index > activeGroupIndex.value;
}

function toggleCatalogGroup(group: CatalogGroup, index: number): void {
	catalogGroupOverrides.value.set(catalogGroupKey(group), !isCatalogGroupCollapsed(group, index));
}

const catalogLoading = ref(false);
const catalogFailed = ref(false);
const catalogMore = ref(false);
let catalogController: AbortController | null = null;
let catalogGeneration = 0;
let catalogBookId = '';
let catalogCursor: string | undefined;

function closeDrawer(): void {
	drawer.value = null;
}

function selectChapter(id: string): void {
	closeDrawer();
	if (props.localChapters) emit('selectChapter', id);
}

function refreshCounts(): void {
	emit('refreshCounts', props.chapterId);
}

async function fetchCatalogPage(bookId?: string): Promise<void> {
	if (!bookId) return;
	if (catalogLoading.value && catalogBookId === bookId) return;
	let isNewBook = false;
	if (catalogBookId !== bookId) {
		catalogGeneration++;
		catalogController?.abort();
		catalogChapters.value = [];
		catalogVolumes.value = [];
		catalogGroupOverrides.value = new Map();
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
		const loadedVolumes = await volumesPromise;
		if (run !== catalogGeneration || current.signal.aborted) return;
		if (loadedVolumes != null) catalogVolumes.value = loadedVolumes;
		const known = new Set(catalogChapters.value.map(chapter => chapter.id));
		catalogChapters.value.push(...batch.filter(chapter => !known.has(chapter.id)));
		catalogCursor = batch.at(-1)?.id ?? catalogCursor;
		catalogMore.value = batch.length === BOOK_PAGE_SIZE && catalogCursor != null && !known.has(catalogCursor);
	} catch {
		if (run === catalogGeneration && !current.signal.aborted) catalogFailed.value = true;
	} finally {
		if (run === catalogGeneration) catalogLoading.value = false;
	}
}

function loadCatalogIfNeeded(bookId: string): void {
	if (catalogBookId !== bookId || (catalogChapters.value.length === 0 && !catalogLoading.value)) {
		void fetchCatalogPage(bookId);
	}
}

watch(drawer, value => {
	if (value === 'catalog' && props.bookId) loadCatalogIfNeeded(props.bookId);
}, { immediate: true, flush: 'sync' });

watch(() => props.bookId, bookId => {
	if (catalogBookId !== '' && catalogBookId !== bookId) {
		catalogGeneration++;
		catalogController?.abort();
		catalogController = null;
		catalogChapters.value = [];
		catalogVolumes.value = [];
		catalogGroupOverrides.value = new Map();
		catalogCursor = undefined;
		catalogMore.value = false;
		catalogBookId = '';
		catalogLoading.value = false;
		catalogFailed.value = false;
	}
	if (drawer.value === 'catalog' && bookId) loadCatalogIfNeeded(bookId);
});

watch(() => props.localChapters, () => {
	catalogGroupOverrides.value = new Map();
});

onBeforeUnmount(() => {
	catalogGeneration++;
	catalogController?.abort();
});
</script>

<style lang="scss" module>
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

.catalogBody {
	flex: 1;
	min-height: 0;
	padding: 8px 10px 14px;
	overflow: auto;
	overscroll-behavior: contain;
}

.catalogToolbar {
	display: flex;
	justify-content: flex-end;
	margin-bottom: 6px;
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
	align-items: center;
	justify-content: space-between;
	gap: 8px;
	width: 100%;
	padding: 6px 8px;
	border: 0;
	border-radius: 7px;
	background: transparent;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.78);
	font: inherit;
	font-size: 0.86em;
	text-align: left;
	cursor: pointer;

	&:hover {
		background: var(--MI_THEME-panelHighlight);
	}

	strong {
		overflow-wrap: anywhere;
	}

	small {
		flex-shrink: 0;
		color: color(from var(--MI_THEME-fg) srgb r g b / 0.55);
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

@media (prefers-reduced-motion: reduce) {
	.settingsDrawerEnterActive,
	.settingsDrawerLeaveActive {
		transition: none;

		> .settingsPanel {
			transition: none;
		}
	}
}
</style>
