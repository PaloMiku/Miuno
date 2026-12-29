<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="$style.root" class="_gaps">
	<MkLoading v-if="loading && books.length === 0"/>
	<MkError v-else-if="failed && books.length === 0" @retry="reset"/>
	<template v-else>
		<MkInfo v-if="failed && books.length" warn>
			<div :class="$style.errorRow">
				<span>{{ t.loadError }}</span>
				<MkButton small @click="loadMore">{{ i18n.ts.retry }}</MkButton>
			</div>
		</MkInfo>

		<template v-if="books.length">
			<section v-if="readingItems.length" :class="$style.section">
				<header :class="$style.sectionHeader">
					<div>
						<h2 :class="$style.sectionTitle"><i class="ti ti-history"></i> {{ t.continueReading }}</h2>
					</div>
					<button type="button" class="_button" :class="$style.headerLink" @click="emit('openShelf')">
						{{ t.discoverOpenShelf }} <i class="ti ti-chevron-right"></i>
					</button>
				</header>
				<div :class="$style.readingGrid">
					<article v-for="item in readingItems" :key="item.id" class="_panel" :class="$style.readingCard">
						<MkA :to="bookPath(item.book.id)" :class="$style.readingCoverLink" :aria-label="item.book.title">
							<NovelCover :book="item.book" size="mini"/>
						</MkA>
						<div :class="$style.readingBody">
							<MkA :to="bookPath(item.book.id)" :class="$style.readingTitle">{{ item.book.title }}</MkA>
							<NovelAuthor :username="item.book.username"/>
							<span :class="$style.readingChapter">{{ item.progress.chapterTitle }}</span>
							<div :class="$style.readingProgress" aria-hidden="true">
								<span :style="{ width: progressPercent(item.progress.position) + '%' }"></span>
							</div>
							<div :class="$style.readingFooter">
								<small>{{ progressPercent(item.progress.position) }}%</small>
								<MkButton
									primary
									small
									rounded
									type="routerLink"
									:to="'/novels/' + item.progress.chapterId"
								>
									<i class="ti ti-player-play"></i> {{ t.continueReading }}
								</MkButton>
							</div>
						</div>
					</article>
				</div>
			</section>

			<section :class="$style.section">
				<header :class="[$style.sectionHeader, $style.allHeader]">
					<MkInput
						v-model="search"
						type="search"
						:placeholder="t.discoverSearchPlaceholder"
						:spellcheck="false"
						:class="$style.search"
					>
						<template #prefix><i class="ti ti-search"></i></template>
					</MkInput>
				</header>

				<template v-if="filteredBooks.length">
					<div :class="$style.bookGrid">
						<div v-for="book in filteredBooks" :key="book.id" :class="$style.book">
							<MkA
								:to="bookPath(book.id)"
								:title="book.title"
								:class="$style.bookCoverLink"
							>
								<NovelCover :book="book"/>
							</MkA>
							<span :class="$style.bookMeta">
								<MkA :to="bookPath(book.id)"
									:class="$style.bookTitle"
								>{{ book.title }}</MkA>
								<NovelAuthor :username="book.username" :class="$style.bookAuthor"/>
								<div :class="$style.bookFoot">
									<MkA :to="bookPath(book.id)" :class="$style.bookChapters">
										{{ i18n.tsx._novels.totalChapters({ n: book.chapterCount }) }}
									</MkA>
									<span v-if="progressForBook(book.id)" :class="$style.bookProgress">
										{{ progressPercent(progressForBook(book.id)?.position ?? 0) }}%
									</span>
								</div>
							</span>
						</div>
					</div>
				</template>
				<div v-else :class="$style.noResults">
					<MkResult type="empty" :text="t.discoverNoResults"/>
					<MkButton v-if="search.trim()" small rounded @click="search = ''">
						<i class="ti ti-x"></i> {{ t.discoverClearSearch }}
					</MkButton>
				</div>

				<MkLoading v-if="loading && books.length"/>
				<MkButton v-else-if="more" primary rounded :class="$style.more" @click="loadMore">
					<i class="ti ti-chevron-down"></i> {{ i18n.ts.loadMore }}
				</MkButton>
			</section>
		</template>

		<MkResult v-else-if="!loading" type="empty" :text="t.empty"/>
	</template>
</div>
</template>

<script lang="ts" setup>
import { computed, onActivated, onBeforeUnmount, ref, watch } from 'vue';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkInput from '@/components/MkInput.vue';
import MkResult from '@/components/global/MkResult.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import NovelAuthor from './NovelAuthor.vue';
import NovelCover from './NovelCover.vue';
import {
	BOOK_PAGE_SIZE,
	bookPath,
	fetchBookList,
	fetchBookshelf,
} from './books.js';
import type { BookSummary, BookshelfItem } from './books.js';

type ShelfProgress = NonNullable<BookshelfItem['progress']>;
type ReadingItem = BookshelfItem & { progress: ShelfProgress };
const emit = defineEmits<{
	openShelf: [];
}>();

const t = i18n.ts._novels;
const books = ref<BookSummary[]>([]);
const shelf = ref<BookshelfItem[]>([]);
const search = ref('');
const loading = ref(false);
const failed = ref(false);
const more = ref(true);

let controller: AbortController | null = null;
let shelfController: AbortController | null = null;
let generation = 0;
let cursor: string | undefined;
let initialActivation = true;

const readingItems = computed<ReadingItem[]>(() => {
	return shelf.value.filter((item): item is ReadingItem => item.progress != null).slice(0, 3);
});

const progressByBook = computed(() => {
	const map = new Map<string, ShelfProgress>();
	for (const item of shelf.value) {
		if (item.progress != null) map.set(item.book.id, item.progress);
	}
	return map;
});

const filteredBooks = computed<BookSummary[]>(() => {
	const query = search.value.trim().toLowerCase();
	if (query === '') return books.value;
	return books.value.filter(book => {
		return [
			book.title,
			book.username,
			book.description,
			book.latestChapterTitle,
			book.latestChapterExcerpt,
		].some(text => text.toLowerCase().includes(query));
	});
});

function progressForBook(bookId: string): ShelfProgress | null {
	return progressByBook.value.get(bookId) ?? null;
}

function progressPercent(position: number): number {
	return Math.min(100, Math.max(0, Math.round(position / 100)));
}

async function loadMore(): Promise<void> {
	if (loading.value || !more.value) return;
	const run = generation;
	const current = new AbortController();
	controller = current;
	loading.value = true;
	failed.value = false;

	try {
		const batch = await fetchBookList(undefined, cursor, current.signal);
		if (run !== generation || current.signal.aborted) return;
		const known = new Set(books.value.map(book => book.id));
		books.value.push(...batch.filter(book => !known.has(book.id)));
		cursor = batch.at(-1)?.id ?? cursor;
		more.value = batch.length === BOOK_PAGE_SIZE;
	} catch {
		if (run === generation && !current.signal.aborted) failed.value = true;
	} finally {
		if (run === generation) loading.value = false;
	}
}

async function loadShelf(): Promise<void> {
	if ($i == null) return;
	const run = generation;
	const current = new AbortController();
	shelfController = current;
	try {
		const batch = await fetchBookshelf(undefined, current.signal);
		if (run !== generation || current.signal.aborted) return;
		shelf.value = batch;
	} catch {
		// The bookshelf is an optional discovery shortcut.
	}
}

function reset(): void {
	generation++;
	controller?.abort();
	shelfController?.abort();
	controller = null;
	shelfController = null;
	books.value = [];
	shelf.value = [];
	search.value = '';
	cursor = undefined;
	more.value = true;
	loading.value = false;
	failed.value = false;
	void loadMore();
	void loadShelf();
}

watch(() => $i?.id, reset, { immediate: true });

onActivated(() => {
	if (initialActivation) {
		initialActivation = false;
		return;
	}
	reset();
});

onBeforeUnmount(() => {
	generation++;
	controller?.abort();
	shelfController?.abort();
});
</script>

<style lang="scss" module>
.root {
	container-type: inline-size;
	min-width: 0;
}

.errorRow {
	display: flex;
	align-items: center;
	justify-content: space-between;
	flex-wrap: wrap;
	gap: 12px;
}

.section {
	display: flex;
	flex-direction: column;
	gap: 12px;
	min-width: 0;
}

.sectionHeader {
	display: flex;
	align-items: flex-end;
	justify-content: space-between;
	flex-wrap: wrap;
	gap: 10px 14px;
	padding: 0 2px;
}

.sectionTitle {
	display: flex;
	align-items: center;
	gap: 8px;
	margin: 0;
	font-size: 1.08rem;
	font-weight: 700;
	line-height: 1.4;
}

.headerLink {
	display: inline-flex;
	align-items: center;
	gap: 2px;
	padding: 4px 6px;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.66);
	font: inherit;
	font-size: 0.84rem;
	cursor: pointer;

	&:hover {
		color: var(--MI_THEME-accent);
	}
}

.readingGrid {
	display: grid;
	grid-template-columns: repeat(auto-fit, minmax(235px, 1fr));
	gap: 10px;
}

.readingCard {
	display: flex;
	gap: 12px;
	min-width: 0;
	padding: 12px;
}

.readingCoverLink {
	flex: none;
	align-self: flex-start;
	width: 50px;
	color: inherit;
}

.readingBody {
	display: flex;
	flex: 1;
	flex-direction: column;
	gap: 3px;
	min-width: 0;

	--novel-author-avatar: 18px;
}

.readingTitle {
	overflow: hidden;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.94);
	font-size: 0.92rem;
	font-weight: 700;
	line-height: 1.45;
	text-overflow: ellipsis;
	white-space: nowrap;

	&:hover {
		color: var(--MI_THEME-accent);
		text-decoration: none;
	}
}

.readingChapter {
	overflow: hidden;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.62);
	font-size: 0.8rem;
	line-height: 1.5;
	text-overflow: ellipsis;
	white-space: nowrap;
}

.readingProgress {
	height: 4px;
	margin: 5px 0 2px;
	overflow: hidden;
	border-radius: 999px;
	background: var(--MI_THEME-divider);

	span {
		display: block;
		height: 100%;
		border-radius: inherit;
		background: var(--MI_THEME-accent);
	}
}

.readingFooter {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 8px;
	margin-top: auto;
	padding-top: 6px;

	small {
		color: color(from var(--MI_THEME-fg) srgb r g b / 0.55);
		font-size: 0.78rem;
		font-variant-numeric: tabular-nums;
	}
}

.allHeader {
	align-items: flex-end;
	justify-content: flex-end;
}

.search {
	flex: 0 1 270px;
	width: min(270px, 100%);
}

.bookGrid {
	display: grid;
	grid-template-columns: repeat(auto-fill, minmax(104px, 1fr));
	gap: 16px 12px;
}

.book {
	display: flex;
	flex-direction: column;
	gap: 6px;
	min-width: 0;
	color: inherit;

	&:focus-visible {
		border-radius: 6px;
		outline: 2px solid var(--MI_THEME-accent);
		outline-offset: 4px;
	}
}

.bookCoverLink {
	display: block;
	color: inherit;
}

.bookMeta {
	display: flex;
	flex-direction: column;
	gap: 1px;
	min-width: 0;
	padding: 0 1px;

	--novel-author-avatar: 14px;
}

.bookTitle,
.bookAuthor,
.bookChapters {
	overflow: hidden;
	line-height: 1.4;
	text-overflow: ellipsis;
	white-space: nowrap;
}

.bookTitle {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.96);
	font-size: 0.82rem;
	font-weight: 700;
}

.bookAuthor {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.76);
	font-size: 0.76rem;
	font-weight: 500;

	&:hover {
		color: var(--MI_THEME-accent);
		text-decoration: none;
	}
}

.bookFoot {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 6px;
	min-width: 0;
}

.bookChapters {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.58);
	font-size: 0.7rem;
	font-variant-numeric: tabular-nums;

	&:hover {
		color: var(--MI_THEME-accent);
		text-decoration: none;
	}
}

.bookProgress {
	flex: none;
	padding: 1px 5px;
	border-radius: 999px;
	color: var(--MI_THEME-accent);
	background: var(--MI_THEME-accentedBg);
	font-size: 0.64rem;
	font-variant-numeric: tabular-nums;
}

.noResults {
	display: flex;
	flex-direction: column;
	align-items: center;
	gap: 8px;
}

.more {
	margin: 0 auto;
}

@container (min-width: 460px) {
	.bookGrid {
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 24px 18px;
	}
}

@container (min-width: 630px) {
	.bookGrid {
		grid-template-columns: repeat(4, minmax(0, 1fr));
		gap: 26px 20px;
	}
}

@container (min-width: 810px) {
	.bookGrid {
		grid-template-columns: repeat(5, minmax(0, 1fr));
	}
}

@container (max-width: 560px) {
	.readingGrid {
		grid-template-columns: 1fr;
	}

	.search {
		flex: 1 1 100%;
		width: 100%;
	}
}
</style>
