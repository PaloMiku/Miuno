<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<div class="_spacer _gaps" style="--MI_SPACER-w: 820px;">
		<MkA class="_link" to="/novels"><i class="ti ti-chevron-left"></i> {{ t.name }}</MkA>
		<MkLoading v-if="loading && book == null"/>
		<MkError v-else-if="failed && book == null" @retry="reset"/>
		<template v-else-if="book">
			<section class="_panel" :class="$style.hero">
				<div :class="$style.heroMain">
					<span :class="$style.icon"><i class="ti ti-book"></i></span>
					<div :class="$style.heroText">
						<h1>{{ book.title }}</h1>
						<MkA class="_link" :to="'/@' + book.username">@{{ book.username }}</MkA>
					</div>
				</div>
				<p v-if="book.description" :class="$style.description">{{ book.description }}</p>
				<p v-else :class="$style.noDescription">{{ t.noDescription }}</p>
				<div :class="$style.meta">
					<span><i class="ti ti-list"></i> {{ i18n.tsx._novels.totalChapters({ n: book.chapterCount }) }}</span>
					<span v-if="book.hasDrafts" :class="$style.badge">{{ i18n.ts.draft }}</span>
				</div>
				<div v-if="book.latestChapterId || isOwner || $i" class="_buttons">
					<MkButton v-if="earliestPublished" primary type="routerLink" :to="'/novels/' + earliestPublished.id">
						<i class="ti ti-player-play"></i> {{ t.readFromStart }}
					</MkButton>
					<MkButton v-if="isOwner && !earliestPublished" primary type="routerLink" :to="bookPath(book.id) + '/chapters/new'">
						<i class="ti ti-pencil-plus"></i> {{ t.addChapter }}
					</MkButton>
					<MkButton v-if="isOwner && earliestPublished" type="routerLink" :to="bookPath(book.id) + '/chapters/new'">
						<i class="ti ti-pencil-plus"></i> {{ t.addChapter }}
					</MkButton>
					<MkButton v-if="isOwner" type="routerLink" :to="bookPath(book.id) + '/edit'">
						<i class="ti ti-pencil"></i> {{ t.editBook }}
					</MkButton>
					<MkButton v-if="$i" :wait="shelfBusy" @click="toggleShelf">
						<i :class="book.inBookshelf ? 'ti ti-books-off' : 'ti ti-books'"></i>
						{{ book.inBookshelf ? t.removeFromShelf : t.addToShelf }}
					</MkButton>
					<MkButton v-if="book.latestChapterId" type="routerLink" :to="'/novels/' + book.latestChapterId">
						<i class="ti ti-player-play"></i> {{ t.latestChapter }}
					</MkButton>
				</div>
			</section>

			<section class="_panel" :class="$style.catalog">
				<header :class="$style.catalogHeader">
					<div :class="$style.catalogTitle">
						<strong><i class="ti ti-list"></i> {{ t.catalog }}</strong>
						<small>{{ i18n.tsx._novels.totalChapters({ n: book.chapterCount }) }}</small>
					</div>
					<MkRadios v-model="order" :options="orderOptions"/>
				</header>
				<div v-if="chapters.length" :class="$style.chapters">
					<div v-for="chapter in displayedChapters" :key="chapter.id" :class="$style.chapter">
						<MkA :to="'/novels/' + chapter.id" :class="$style.chapterMain">
							<span :class="$style.chapterText">
								<span :class="$style.chapterTitle">
									{{ chapter.title }}
									<small v-if="chapter.draft" :class="$style.badge">{{ i18n.ts.draft }}</small>
								</span>
								<small v-if="chapter.excerpt" :class="$style.excerpt">{{ chapter.excerpt }}</small>
								<small :class="$style.chapterMeta">
									@{{ chapter.username }} · {{ chapter.length.toLocaleString() }} {{ t.characters }}
								</small>
							</span>
						</MkA>
						<MkA v-if="isOwner" :to="'/novels/' + chapter.id + '/edit'" :class="$style.edit">
							<i class="ti ti-pencil"></i>
							<span>{{ t.editChapter }}</span>
						</MkA>
					</div>
				</div>
				<MkLoading v-else-if="loadingChapters"/>
				<MkResult v-else-if="failedChapters" type="error" :text="t.loadError">
					<MkButton primary rounded @click="loadMoreChapters">
						<i class="ti ti-refresh"></i> {{ i18n.ts.retry }}
					</MkButton>
				</MkResult>
				<MkResult v-else type="empty" :text="t.catalogEmpty"/>
			</section>

			<MkInfo v-if="failedChapters && chapters.length" warn>
				<div :class="$style.errorRow">
					<span>{{ t.loadError }}</span>
					<MkButton small @click="loadMoreChapters">{{ i18n.ts.retry }}</MkButton>
				</div>
			</MkInfo>
			<MkLoading v-else-if="loadingChapters && chapters.length"/>
			<MkButton v-else-if="moreChapters && chapters.length" primary :class="$style.more" @click="loadMoreChapters">
				<i class="ti ti-chevron-down"></i> {{ i18n.ts.loadMore }}
			</MkButton>
		</template>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, onActivated, onBeforeUnmount, ref, watch } from 'vue';
import { miunoApi } from '@/utility/misskey-api.js';
import type { MkRadiosOption } from '@/components/MkRadios.vue';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkRadios from '@/components/MkRadios.vue';
import MkResult from '@/components/global/MkResult.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import * as os from '@/os.js';
import {
	BOOK_PAGE_SIZE,
	bookPath,
	fetchBook,
	fetchBookChapters,
} from './books.js';
import type { BookChapter, BookDetail } from './books.js';

const props = defineProps<{ bookId: string }>();
const t = i18n.ts._novels;
const book = ref<BookDetail | null>(null);
const chapters = ref<BookChapter[]>([]);
const loading = ref(false);
const failed = ref(false);
const loadingChapters = ref(false);
const failedChapters = ref(false);
const moreChapters = ref(false);
const shelfBusy = ref(false);
const order = ref<'newest' | 'oldest'>('newest');

let bookController: AbortController | null = null;
let chapterController: AbortController | null = null;
let bookGeneration = 0;
let chapterGeneration = 0;
let chapterCursor: string | undefined;
let initialActivation = true;

const isOwner = computed(() => book.value != null && $i?.id === book.value.authorId);
const orderOptions = computed<MkRadiosOption[]>(() => [
	{ value: 'newest', label: t.newestFirst },
	{ value: 'oldest', label: t.oldestFirst },
]);
const displayedChapters = computed(() => order.value === 'oldest' ? [...chapters.value].reverse() : chapters.value);
const earliestPublished = computed(() => {
	if (loadingChapters.value || failedChapters.value || moreChapters.value) return null;
	for (let i = chapters.value.length - 1; i >= 0; i--) {
		const chapter = chapters.value[i];
		if (!chapter.draft) return chapter;
	}
	return null;
});

async function loadBook(): Promise<void> {
	const run = ++bookGeneration;
	bookController?.abort();
	const current = new AbortController();
	bookController = current;
	loading.value = true;
	failed.value = false;

	try {
		const loaded = await fetchBook(props.bookId, current.signal);
		if (run !== bookGeneration || current.signal.aborted) return;
		book.value = loaded;
	} catch {
		if (run !== bookGeneration || current.signal.aborted) return;
		failed.value = true;
	} finally {
		if (run === bookGeneration) loading.value = false;
	}
}

async function loadMoreChapters(): Promise<void> {
	if (loadingChapters.value) return;
	const run = chapterGeneration;
	const current = new AbortController();
	chapterController = current;
	loadingChapters.value = true;
	failedChapters.value = false;

	try {
		const batch = await fetchBookChapters(props.bookId, chapterCursor, current.signal);
		if (run !== chapterGeneration || current.signal.aborted) return;
		const known = new Set(chapters.value.map(chapter => chapter.id));
		chapters.value.push(...batch.filter(chapter => !known.has(chapter.id)));
		chapterCursor = batch.at(-1)?.id ?? chapterCursor;
		moreChapters.value = batch.length === BOOK_PAGE_SIZE;
	} catch {
		if (run === chapterGeneration && !current.signal.aborted) failedChapters.value = true;
	} finally {
		if (run === chapterGeneration) loadingChapters.value = false;
	}
}

function resetChapters(): void {
	chapterGeneration++;
	chapterController?.abort();
	chapterController = null;
	chapters.value = [];
	chapterCursor = undefined;
	moreChapters.value = false;
	loadingChapters.value = false;
	failedChapters.value = false;
	void loadMoreChapters();
}

function reset(): void {
	book.value = null;
	void loadBook();
	resetChapters();
}

function refresh(): void {
	void loadBook();
	resetChapters();
}

async function toggleShelf(): Promise<void> {
	const current = book.value;
	if (current == null || $i == null || shelfBusy.value) return;
	const target = !current.inBookshelf;
	shelfBusy.value = true;
	try {
		if (target) {
			await miunoApi('miuno/books/shelf/add', { bookId: current.id });
		} else {
			await miunoApi('miuno/books/shelf/remove', { bookId: current.id });
		}
		if (book.value?.id === current.id) {
			book.value = { ...book.value, inBookshelf: target };
		}
	} catch {
		os.alert({ type: 'error', text: t.shelfError });
	} finally {
		shelfBusy.value = false;
	}
}

watch([() => props.bookId, () => $i?.id], reset, { immediate: true });

onActivated(() => {
	if (initialActivation) {
		initialActivation = false;
		return;
	}
	refresh();
});

onBeforeUnmount(() => {
	bookGeneration++;
	chapterGeneration++;
	bookController?.abort();
	chapterController?.abort();
});

definePage(() => ({
	title: book.value?.title ?? t.name,
	icon: 'ti ti-book',
}));
</script>

<style lang="scss" module>
.hero {
	display: flex;
	flex-direction: column;
	gap: 14px;
	padding: clamp(20px, 4cqi, 32px);
	box-shadow: inset 0 0 0 0.5px var(--MI_THEME-divider);
}

.heroMain {
	display: flex;
	align-items: flex-start;
	gap: 14px;
	min-width: 0;
}

.icon {
	display: grid;
	place-items: center;
	flex-shrink: 0;
	width: 44px;
	height: 44px;
	border-radius: var(--MI-radius);
	color: var(--MI_THEME-accent);
	background: var(--MI_THEME-accentedBg);
	font-size: 22px;
}

.heroText {
	min-width: 0;
	overflow-wrap: anywhere;

	h1 {
		margin: 0 0 4px;
		font-size: clamp(1.35em, 4cqi, 1.8em);
		line-height: 1.35;
	}
}

.description,
.noDescription {
	margin: 0;
	line-height: 1.75;
	overflow-wrap: anywhere;
	white-space: pre-wrap;
}

.noDescription {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.55);
}

.meta {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 8px 16px;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.68);
	font-size: 0.88em;

	span {
		display: inline-flex;
		align-items: center;
		gap: 5px;
	}
}

.badge {
	padding: 1px 7px;
	border-radius: 999px;
	color: var(--MI_THEME-accent);
	background: var(--MI_THEME-accentedBg);
	font-size: 0.78em;
	font-weight: normal;
}

.catalog {
	box-shadow: inset 0 0 0 0.5px var(--MI_THEME-divider);
}

.catalogHeader {
	display: flex;
	align-items: center;
	justify-content: space-between;
	flex-wrap: wrap;
	gap: 12px;
	padding: 16px 20px;
	border-bottom: solid 0.5px var(--MI_THEME-divider);

}

.catalogTitle {
	display: flex;
	align-items: baseline;
	gap: 10px;
	flex-wrap: wrap;

	strong {
		font-size: 1.05em;
	}

	small {
		color: color(from var(--MI_THEME-fg) srgb r g b / 0.62);
	}
}

.chapters {
	display: flex;
	flex-direction: column;
}

.chapter {
	display: flex;
	align-items: stretch;
	min-width: 0;

	& + & {
		border-top: solid 0.5px var(--MI_THEME-divider);
	}
}

.chapterMain {
	display: flex;
	flex: 1;
	align-items: flex-start;
	min-width: 0;
	padding: 16px 20px;
	color: inherit;
	overflow-wrap: anywhere;

	&:hover {
		text-decoration: none;
		background: var(--MI_THEME-panelHighlight);
	}
}

.chapterText {
	display: flex;
	flex: 1;
	flex-direction: column;
	gap: 4px;
	min-width: 0;
}

.chapterTitle {
	display: flex;
	align-items: baseline;
	flex-wrap: wrap;
	gap: 6px;
	font-weight: bold;
	line-height: 1.5;
}

.excerpt {
	display: -webkit-box;
	overflow: hidden;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.72);
	font-size: 0.86em;
	line-height: 1.65;
	-webkit-box-orient: vertical;
	-webkit-line-clamp: 2;
}

.chapterMeta {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.58);
	font-size: 0.8em;
}

.edit {
	display: inline-flex;
	align-items: center;
	gap: 5px;
	flex-shrink: 0;
	padding: 0 16px;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.68);
	font-size: 0.84em;

	&:hover {
		color: var(--MI_THEME-accent);
		text-decoration: none;
		background: var(--MI_THEME-panelHighlight);
	}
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

@container (max-width: 480px) {
	.edit span {
		display: none;
	}
}
</style>
