<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="_gaps">
	<ImportMfmEpub v-if="mode === 'mine' && $i"/>
	<MkLoading v-if="pending && !hasBooks"/>
	<MkError v-else-if="failed && !hasBooks" @retry="reset"/>
	<template v-else>
		<MkInfo v-if="failed && hasBooks" warn>
			<div :class="$style.errorRow">
				<span>{{ t.loadError }}</span>
				<MkButton small @click="loadMore">{{ i18n.ts.retry }}</MkButton>
			</div>
		</MkInfo>
		<NovelShelfGrid v-if="mode === 'shelf' && filteredShelf.length">
			<NovelBookCard
				v-for="item in filteredShelf"
				:key="item.id"
				:book="item.book"
				:to="bookPath(item.book.id)"
				:progress="item.progress"
				:resumeTo="item.progress ? '/novels/' + item.progress.chapterId : undefined"
			/>
		</NovelShelfGrid>
		<div v-else-if="mode === 'mine' && books.length" class="_gaps">
			<article v-for="book in books" :key="book.id" class="_panel" :class="$style.card">
				<div :class="$style.main">
					<MkA :to="bookPath(book.id)" :class="$style.listCoverLink">
						<NovelCover :book="book" size="mini"/>
					</MkA>
					<div :class="$style.cardBody">
						<h2 :title="book.title">
							<MkA :to="bookPath(book.id)" :class="$style.cardTitle">{{ book.title }}</MkA>
						</h2>
						<p v-if="book.description || book.latestChapterExcerpt" :title="book.description || book.latestChapterExcerpt" :class="$style.description">{{ book.description || book.latestChapterExcerpt }}</p>
						<div :class="$style.meta">
							<NovelAuthor :username="book.username" :class="$style.author"/>
							<MkA :to="bookPath(book.id)" :class="$style.chapterCount">{{ i18n.tsx._novels.totalChapters({ n: book.chapterCount }) }}</MkA>
							<span v-if="book.draft || book.hasDrafts" :class="$style.badge">{{ i18n.ts.draft }}</span>
							<span v-if="book.latestChapterId">{{ t.latestChapter }} · {{ book.latestChapterTitle }}</span>
						</div>
					</div>
				</div>
				<div :class="$style.actions">
					<MkButton small type="routerLink" :to="bookPath(book.id) + '/edit'">
						<i class="ti ti-pencil"></i> {{ i18n.ts.edit }}
					</MkButton>
					<MkButton primary small type="routerLink" :to="bookPath(book.id) + '/chapters/new'">
						<i class="ti ti-pencil-plus"></i> {{ t.addChapter }}
					</MkButton>
				</div>
			</article>
		</div>
		<MkResult v-else type="empty" :text="emptyText"/>
		<MkLoading v-if="pending && hasBooks"/>
		<MkButton v-else-if="more && !query" primary :class="$style.more" @click="loadMore">
			<i class="ti ti-chevron-down"></i> {{ i18n.ts.loadMore }}
		</MkButton>
	</template>
</div>
</template>

<script lang="ts" setup>
import { computed, onActivated, onBeforeUnmount, ref, watch } from 'vue';
import ImportMfmEpub from './ImportMfmEpub.vue';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkResult from '@/components/global/MkResult.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { matchesShelf, useShelfSearchPages } from './shelfSearch.js';
import NovelCover from './NovelCover.vue';
import NovelShelfGrid from './NovelShelfGrid.vue';
import NovelAuthor from './NovelAuthor.vue';
import NovelBookCard from './NovelBookCard.vue';
import {
	BOOK_PAGE_SIZE,
	bookPath,
	fetchBookshelf,
	fetchMyBooks,
} from './books.js';
import type { BookSummary, BookshelfItem } from './books.js';

type ListMode = 'mine' | 'shelf';

const props = defineProps<{
	mode: ListMode;
	query?: string;
}>();

const t = i18n.ts._novels;
const books = ref<BookSummary[]>([]);
const shelfItems = ref<BookshelfItem[]>([]);
const loading = ref(false);
const failed = ref(false);
const more = ref(true);
const pending = computed(() => !failed.value && (loading.value || (!!props.query && more.value)));
const emptyText = computed(() => props.query ? t.discoverNoResults : props.mode === 'shelf' ? t.emptyShelf : t.empty);

let controller: AbortController | null = null;
let generation = 0;
let cursor: string | undefined;
let initialActivation = true;

const filteredShelf = computed(() => {
	const query = props.query;
	return query ? shelfItems.value.filter(({ book }) => matchesShelf(query, book.title, book.username, book.description)) : shelfItems.value;
});
const hasBooks = computed(() => (props.mode === 'shelf' ? filteredShelf.value : books.value).length > 0);

async function loadMore(): Promise<void> {
	if (loading.value || !more.value) return;
	const run = generation;
	const current = new AbortController();
	controller = current;
	loading.value = true;
	failed.value = false;

	try {
		const untilId = cursor;
		if (props.mode === 'shelf') {
			const batch = await fetchBookshelf(untilId, current.signal);
			if (run !== generation || current.signal.aborted) return;
			const known = new Set(shelfItems.value.map(item => item.id));
			shelfItems.value.push(...batch.filter(item => !known.has(item.id)));
			cursor = batch.at(-1)?.id ?? cursor;
			more.value = batch.length === BOOK_PAGE_SIZE && cursor !== untilId;
		} else {
			const batch = await fetchMyBooks(untilId, current.signal);
			if (run !== generation || current.signal.aborted) return;
			const known = new Set(books.value.map(book => book.id));
			books.value.push(...batch.filter(book => !known.has(book.id)));
			cursor = batch.at(-1)?.id ?? cursor;
			more.value = batch.length === BOOK_PAGE_SIZE && cursor !== untilId;
		}
	} catch {
		if (run === generation && !current.signal.aborted) failed.value = true;
	} finally {
		if (run === generation) loading.value = false;
	}
}

useShelfSearchPages(() => !!props.query && more.value && !loading.value && !failed.value, loadMore);

function reset(): void {
	generation++;
	controller?.abort();
	controller = null;
	books.value = [];
	shelfItems.value = [];
	cursor = undefined;
	more.value = true;
	loading.value = false;
	failed.value = false;
	void loadMore();
}

watch([() => props.mode, () => $i?.id], reset, { immediate: true });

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
});
</script>

<style lang="scss" module>
.card {
	min-width: 0;
}

.main {
	display: flex;
	align-items: flex-start;
	gap: 14px;
	min-width: 0;
	padding: 16px;
	color: inherit;
	overflow-wrap: anywhere;

	h2 {
		margin: 0;
		font-size: 1.05em;
		line-height: 1.45;
	}
}

.cardTitle {
	color: inherit;

	&:hover {
		color: var(--MI_THEME-accent);
		text-decoration: none;
	}
}

.listCoverLink {
	flex: none;
	width: 72px;
	color: inherit;
}

.cardBody {
	display: flex;
	flex: 1;
	flex-direction: column;
	gap: 10px;
	min-width: 0;
}

.description {
	display: -webkit-box;
	margin: 0;
	overflow: hidden;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.78);
	font-size: 0.9em;
	line-height: 1.75;
	-webkit-box-orient: vertical;
	-webkit-line-clamp: 3;
}

.meta {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 5px 10px;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.62);
	font-size: 0.8em;
	line-height: 1.55;
}

.actions {
	display: flex;
	flex-wrap: wrap;
	gap: 8px;
	padding: 10px 16px 12px;
	border-top: solid 0.5px var(--MI_THEME-divider);
}

@container (max-width: 480px) {
	.main {
		padding: 12px;
	}

	.actions {
		padding: 8px 12px 10px;
	}
}

.author {
	--novel-author-avatar: 18px;

	color: color(from var(--MI_THEME-fg) srgb r g b / 0.78);

	&:hover {
		color: var(--MI_THEME-accent);
		text-decoration: none;
	}
}

.chapterCount {
	color: inherit;

	&:hover {
		color: var(--MI_THEME-accent);
		text-decoration: none;
	}
}

.badge {
	padding: 1px 7px;
	border-radius: 999px;
	color: var(--MI_THEME-accent);
	background: var(--MI_THEME-accentedBg);
}

.errorRow {
	display: flex;
	align-items: center;
	justify-content: space-between;
	flex-wrap: wrap;
	gap: 12px;
}

.more {
	margin: 0 auto;
}
</style>
