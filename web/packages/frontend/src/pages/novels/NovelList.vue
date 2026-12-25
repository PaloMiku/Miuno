<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="_gaps">
	<MkLoading v-if="loading && displayBooks.length === 0"/>
	<MkError v-else-if="failed && displayBooks.length === 0" @retry="reset"/>
	<template v-else>
		<MkInfo v-if="failed && displayBooks.length" warn>
			<div :class="$style.errorRow">
				<span>{{ t.loadError }}</span>
				<MkButton small @click="loadMore">{{ i18n.ts.retry }}</MkButton>
			</div>
		</MkInfo>
		<div v-if="displayBooks.length" :class="$style.grid">
			<article v-for="entry in displayBooks" :key="entry.key" class="_panel" :class="$style.card">
				<MkA :to="bookPath(entry.book.id)" :class="$style.main">
					<div :class="$style.heading">
						<span :class="$style.icon"><i class="ti ti-book"></i></span>
						<div :class="$style.titles">
							<h2>{{ entry.book.title }}</h2>
							<small>@{{ entry.book.username }}</small>
						</div>
					</div>
					<p v-if="entry.book.description" :class="$style.description">{{ entry.book.description }}</p>
					<div v-if="entry.book.latestChapterId" :class="$style.latest">
						<small>{{ t.latestChapter }}</small>
						<strong>{{ entry.book.latestChapterTitle }}</strong>
						<span v-if="entry.book.latestChapterExcerpt">{{ entry.book.latestChapterExcerpt }}</span>
					</div>
				</MkA>
				<div :class="$style.meta">
					<span>{{ i18n.tsx._novels.totalChapters({ n: entry.book.chapterCount }) }}</span>
					<span v-if="mode === 'mine' && entry.book.hasDrafts" :class="$style.badge">{{ i18n.ts.draft }}</span>
					<span v-if="entry.shelf?.progress" :class="$style.progress">
						<i class="ti ti-history"></i>
						{{ t.lastRead }} · {{ entry.shelf.progress.chapterTitle }} · {{ Math.round(entry.shelf.progress.position / 100) }}%
					</span>
				</div>
				<div v-if="mode !== 'explore'" :class="$style.actions">
					<template v-if="mode === 'shelf' && entry.shelf">
						<MkButton
							v-if="entry.shelf.progress"
							primary
							small
							type="routerLink"
							:to="'/novels/' + entry.shelf.progress.chapterId"
						>
							<i class="ti ti-player-play"></i> {{ t.continueReading }}
						</MkButton>
						<MkButton
							v-else-if="entry.book.latestChapterId"
							primary
							small
							type="routerLink"
							:to="'/novels/' + entry.book.latestChapterId"
						>
							<i class="ti ti-player-play"></i> {{ t.readFromStart }}
						</MkButton>
						<MkButton
							small
							:wait="removingBookId === entry.book.id"
							@click="removeFromShelf(entry.book.id)"
						>
							<i class="ti ti-books-off"></i> {{ t.removeFromShelf }}
						</MkButton>
					</template>
					<template v-else-if="mode === 'mine'">
						<MkButton small type="routerLink" :to="bookPath(entry.book.id) + '/edit'">
							<i class="ti ti-pencil"></i> {{ i18n.ts.edit }}
						</MkButton>
						<MkButton primary small type="routerLink" :to="bookPath(entry.book.id) + '/chapters/new'">
							<i class="ti ti-pencil-plus"></i> {{ t.addChapter }}
						</MkButton>
					</template>
				</div>
			</article>
		</div>
		<MkResult v-else-if="!loading" type="empty" :text="mode === 'shelf' ? t.emptyShelf : t.empty"/>
		<MkLoading v-if="loading && displayBooks.length"/>
		<MkButton v-else-if="more" primary :class="$style.more" @click="loadMore">
			<i class="ti ti-chevron-down"></i> {{ i18n.ts.loadMore }}
		</MkButton>
	</template>
</div>
</template>

<script lang="ts" setup>
import { computed, onActivated, onBeforeUnmount, ref, watch } from 'vue';
import { miunoApi } from '@/utility/misskey-api.js';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkResult from '@/components/global/MkResult.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import * as os from '@/os.js';
import {
	BOOK_PAGE_SIZE,
	bookPath,
	fetchBookList,
	fetchBookshelf,
	fetchMyBooks,
} from './books.js';
import type { BookSummary, BookshelfItem } from './books.js';

type ListMode = 'explore' | 'mine' | 'shelf';

type DisplayBook = {
	key: string;
	book: BookSummary;
	shelf: BookshelfItem | null;
};

const props = withDefaults(defineProps<{
	mode?: ListMode;
	authorId?: string;
}>(), {
	mode: 'explore',
});

const t = i18n.ts._novels;
const books = ref<BookSummary[]>([]);
const shelfItems = ref<BookshelfItem[]>([]);
const loading = ref(false);
const failed = ref(false);
const more = ref(true);
const removingBookId = ref<string | null>(null);

let controller: AbortController | null = null;
let generation = 0;
let cursor: string | undefined;
let initialActivation = true;

const displayBooks = computed<DisplayBook[]>(() => {
	if (props.mode === 'shelf') {
		return shelfItems.value.map(item => ({
			key: item.id,
			book: item.book,
			shelf: item,
		}));
	}
	return books.value.map(book => ({
		key: book.id,
		book,
		shelf: null,
	}));
});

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
			more.value = batch.length === BOOK_PAGE_SIZE;
		} else {
			const batch = props.mode === 'mine'
				? await fetchMyBooks(untilId, current.signal)
				: await fetchBookList(props.authorId, untilId, current.signal);
			if (run !== generation || current.signal.aborted) return;
			const known = new Set(books.value.map(book => book.id));
			books.value.push(...batch.filter(book => !known.has(book.id)));
			cursor = batch.at(-1)?.id ?? cursor;
			more.value = batch.length === BOOK_PAGE_SIZE;
		}
	} catch {
		if (run === generation && !current.signal.aborted) failed.value = true;
	} finally {
		if (run === generation) loading.value = false;
	}
}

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

async function removeFromShelf(bookId: string): Promise<void> {
	if (removingBookId.value != null) return;
	removingBookId.value = bookId;
	try {
		await miunoApi('miuno/books/shelf/remove', { bookId });
		shelfItems.value = shelfItems.value.filter(item => item.book.id !== bookId);
	} catch {
		os.alert({ type: 'error', text: t.shelfError });
	} finally {
		removingBookId.value = null;
	}
}

watch([() => props.mode, () => props.authorId, () => $i?.id], reset, { immediate: true });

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
.grid {
	display: grid;
	grid-template-columns: repeat(auto-fill, minmax(min(100%, 310px), 1fr));
	gap: var(--MI-margin);
}

.card {
	display: flex;
	flex-direction: column;
	min-width: 0;
	box-shadow: inset 0 0 0 0.5px var(--MI_THEME-divider);
}

.main {
	display: flex;
	flex: 1;
	flex-direction: column;
	gap: 12px;
	min-width: 0;
	padding: 20px;
	color: inherit;
	overflow-wrap: anywhere;

	&:hover {
		text-decoration: none;
		background: var(--MI_THEME-panelHighlight);
	}
}

.heading {
	display: flex;
	align-items: flex-start;
	gap: 12px;
	min-width: 0;
}

.icon {
	display: grid;
	place-items: center;
	flex-shrink: 0;
	width: 36px;
	height: 36px;
	border-radius: var(--MI-radius);
	color: var(--MI_THEME-accent);
	background: var(--MI_THEME-accentedBg);
	font-size: 18px;
}

.titles {
	min-width: 0;

	h2 {
		margin: 0;
		font-size: 1.18em;
		line-height: 1.4;
	}

	small {
		color: color(from var(--MI_THEME-fg) srgb r g b / 0.65);
	}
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

.latest {
	display: flex;
	flex-direction: column;
	gap: 2px;
	margin-top: auto;
	padding: 10px 12px;
	border-left: 2px solid var(--MI_THEME-accent);
	background: color(from var(--MI_THEME-panel) srgb r g b / 0.5);
	line-height: 1.5;

	small {
		color: var(--MI_THEME-accent);
		font-size: 0.78em;
	}

	strong {
		font-size: 0.94em;
	}

	span {
		display: -webkit-box;
		overflow: hidden;
		color: color(from var(--MI_THEME-fg) srgb r g b / 0.72);
		font-size: 0.84em;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
	}
}

.meta {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 6px 12px;
	padding: 0 20px 12px;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.62);
	font-size: 0.78em;
}

.badge {
	padding: 2px 7px;
	border-radius: 999px;
	color: var(--MI_THEME-accent);
	background: var(--MI_THEME-accentedBg);
}

.progress {
	display: inline-flex;
	align-items: center;
	gap: 4px;
	min-width: 0;
	color: var(--MI_THEME-accent);
	overflow-wrap: anywhere;
}

.actions {
	display: flex;
	flex-wrap: wrap;
	gap: 8px;
	padding: 12px 20px 16px;
	border-top: solid 0.5px var(--MI_THEME-divider);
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

@container (max-width: 450px) {
	.grid {
		grid-template-columns: 1fr;
	}

	.main {
		padding: 16px;
	}

	.meta {
		padding: 0 16px 10px;
	}

	.actions {
		padding: 10px 16px 14px;
	}
}
</style>
