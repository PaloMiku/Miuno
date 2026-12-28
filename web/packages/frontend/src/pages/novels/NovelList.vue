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
		<div v-if="mode === 'explore' && displayBooks.length" :class="$style.shelf">
			<div
				v-for="entry in displayBooks"
				:key="entry.key"
				:data-tone="bookTone(entry.book.id)"
				:class="$style.book"
			>
				<MkA
					:to="bookPath(entry.book.id)"
					:title="exploreBookTitle(entry.book)"
					:class="$style.bookCoverLink"
				>
					<span :class="[$style.cover, hasBookCover(entry.book) && $style.customCover]">
						<img
							v-if="hasBookCover(entry.book)"
							:src="entry.book.coverUrl ?? undefined"
							:class="$style.coverImage"
							alt=""
							loading="lazy"
							decoding="async"
							@error="onBookCoverError(entry.book.id)"
						/>
						<template v-else>
							<span :class="$style.spine" aria-hidden="true"></span>
							<span :class="$style.ornament" aria-hidden="true"><i></i></span>
							<span :class="$style.coverTitle">{{ entry.book.title }}</span>
						</template>
					</span>
				</MkA>
				<span :class="$style.bookMeta">
					<MkA v-if="hasBookCover(entry.book)" :to="bookPath(entry.book.id)" :class="$style.bookTitle">{{ entry.book.title }}</MkA>
					<NovelAuthor :username="entry.book.username" :class="$style.bookAuthor"/>
					<MkA :to="bookPath(entry.book.id)" :class="$style.bookChapters">{{ i18n.tsx._novels.totalChapters({ n: entry.book.chapterCount }) }}</MkA>
				</span>
			</div>
		</div>
		<div v-else-if="displayBooks.length" class="_gaps">
			<article v-for="entry in displayBooks" :key="entry.key" class="_panel" :class="$style.card">
				<div :class="$style.main">
					<MkA v-if="hasBookCover(entry.book)" :to="bookPath(entry.book.id)" :class="$style.listCoverLink">
						<img
							:src="entry.book.coverUrl ?? undefined"
							:class="$style.listCover"
							alt=""
							loading="lazy"
							decoding="async"
							@error="onBookCoverError(entry.book.id)"
						/>
					</MkA>
					<div :class="$style.cardBody">
						<h2 :title="entry.book.title">
							<MkA :to="bookPath(entry.book.id)" :class="$style.cardTitle">{{ entry.book.title }}</MkA>
						</h2>
						<p v-if="entry.book.description" :title="entry.book.description" :class="$style.description">{{ entry.book.description }}</p>
						<p
							v-else-if="entry.book.latestChapterExcerpt"
							:title="entry.book.latestChapterExcerpt"
							:class="$style.description"
						>{{ entry.book.latestChapterExcerpt }}</p>
						<div :class="$style.meta">
							<NovelAuthor :username="entry.book.username" :class="$style.author"/>
							<MkA :to="bookPath(entry.book.id)" :class="$style.chapterCount">{{ i18n.tsx._novels.totalChapters({ n: entry.book.chapterCount }) }}</MkA>
							<span v-if="mode === 'mine' && (entry.book.draft || entry.book.hasDrafts)" :class="$style.badge">{{ i18n.ts.draft }}</span>
							<span v-if="entry.book.latestChapterId">
								{{ t.latestChapter }} · {{ entry.book.latestChapterTitle }}
							</span>
							<span v-if="entry.shelf?.progress" :class="$style.progress">
								<i class="ti ti-history"></i>
								{{ t.lastRead }} · {{ entry.shelf.progress.chapterTitle }} · {{ Math.round(entry.shelf.progress.position / 100) }}%
							</span>
						</div>
					</div>
				</div>
				<div :class="$style.actions">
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
							<i class="ti ti-player-play"></i> {{ t.latestChapter }}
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
import NovelAuthor from './NovelAuthor.vue';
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
const failedCoverIds = ref<Record<string, boolean>>({});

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

function bookTone(bookId: string): number {
	let hash = 0;
	for (let i = 0; i < bookId.length; i++) {
		hash = (hash * 31 + bookId.charCodeAt(i)) % 1000003;
	}
	return hash % 8;
}

function hasBookCover(book: BookSummary): boolean {
	return Boolean(book.coverUrl) && !failedCoverIds.value[book.id];
}

function onBookCoverError(bookId: string): void {
	failedCoverIds.value = { ...failedCoverIds.value, [bookId]: true };
}

function exploreBookTitle(book: BookSummary): string {
	const details = [
		book.title,
		`@${book.username}`,
		i18n.tsx._novels.totalChapters({ n: book.chapterCount }),
	];
	if (book.description) details.push(book.description);
	if (book.latestChapterId && book.latestChapterTitle) {
		details.push(`${t.latestChapter}: ${book.latestChapterTitle}`);
	}
	if (book.latestChapterExcerpt && book.latestChapterExcerpt !== book.description) {
		details.push(book.latestChapterExcerpt);
	}
	return details.join('\n');
}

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
	failedCoverIds.value = {};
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
.shelf {
	display: grid;
	grid-template-columns: repeat(2, minmax(0, 1fr));
	gap: 22px 14px;
}

.book {
	--book-hue: 0;
	--book-saturation: 0.38;
	--book-lightness: 33%;
	--book-glow: 72%;

	display: flex;
	flex-direction: column;
	gap: 8px;
	min-width: 0;
	color: inherit;

	&[data-tone='0'] {
		--book-hue: 0;
	}

	&[data-tone='1'] {
		--book-hue: 44;
	}

	&[data-tone='2'] {
		--book-hue: 88;
	}

	&[data-tone='3'] {
		--book-hue: 132;
	}

	&[data-tone='4'] {
		--book-hue: 176;
	}

	&[data-tone='5'] {
		--book-hue: 220;
	}

	&[data-tone='6'] {
		--book-hue: 264;
	}

	&[data-tone='7'] {
		--book-hue: 308;
	}

	&:focus-visible {
		border-radius: 6px;
		outline: 2px solid var(--MI_THEME-accent);
		outline-offset: 4px;
	}
}

.cover {
	--book-color: hsl(from var(--MI_THEME-accent) calc(h + var(--book-hue)) calc(s * var(--book-saturation)) var(--book-lightness));

	position: relative;
	display: flex;
	flex-direction: column;
	aspect-ratio: 2 / 3;
	box-sizing: border-box;
	min-width: 0;
	overflow: hidden;
	padding: 15px 14px 14px 20px;
	border-radius: 3px 6px 6px 3px;
	color: rgb(255 255 255 / 0.96);
	background:
		radial-gradient(circle at var(--book-glow) 17%, rgb(255 255 255 / 0.16), transparent 29%),
		linear-gradient(102deg, rgb(0 0 0 / 0.2), transparent 25%, rgb(255 255 255 / 0.07) 54%, transparent 76%, rgb(0 0 0 / 0.16)),
		var(--book-color);
	box-shadow:
		0 0 0 1px var(--MI_THEME-divider),
		0 12px 20px -14px rgb(0 0 0 / 0.48),
		0 3px 6px -3px rgb(0 0 0 / 0.24),
		inset 0 1px 0 rgb(255 255 255 / 0.15);
	transition: transform 160ms ease, box-shadow 160ms ease;

	&::after {
		content: '';
		position: absolute;
		top: 15px;
		right: 10px;
		bottom: 15px;
		width: 1px;
		background: linear-gradient(transparent, rgb(255 255 255 / 0.16) 18%, rgb(255 255 255 / 0.16) 82%, transparent);
		pointer-events: none;
	}
}

.customCover {
	background: var(--MI_THEME-panel);

	&::after {
		display: none;
	}
}

.coverImage {
	position: absolute;
	inset: 0;
	display: block;
	width: 100%;
	height: 100%;
	object-fit: cover;
}

.spine {
	position: absolute;
	inset: 0 auto 0 0;
	width: 8px;
	border-radius: 3px 0 0 3px;
	background: linear-gradient(90deg, rgb(0 0 0 / 0.28), rgb(255 255 255 / 0.14) 44%, rgb(0 0 0 / 0.16) 52%, transparent);
	box-shadow: 1px 0 0 rgb(255 255 255 / 0.17), 3px 0 0 rgb(0 0 0 / 0.1);
	pointer-events: none;
}

.ornament {
	display: flex;
	align-items: center;
	gap: 5px;
	height: 7px;
	margin: 0 5px 0 4px;
	color: rgb(255 255 255 / 0.68);

	&::before,
	&::after {
		content: '';
		flex: 1;
		height: 1px;
		background: currentColor;
		opacity: 0.55;
	}

	i {
		width: 5px;
		height: 5px;
		border: 1px solid currentColor;
		transform: rotate(45deg);
		opacity: 0.8;
	}
}

.coverTitle {
	display: -webkit-box;
	box-sizing: border-box;
	width: 100%;
	max-height: 100%;
	margin: auto 0;
	position: relative;
	bottom: 6%;
	overflow: hidden;
	font-family: "Noto Serif CJK SC", "Source Han Serif SC", "Songti SC", "STSong", "SimSun", Georgia, serif;
	font-size: clamp(1rem, 3cqi, 1.25rem);
	font-weight: 700;
	line-height: 1.42;
	letter-spacing: 0.015em;
	text-align: center;
	text-shadow: 0 1px 2px rgb(0 0 0 / 0.24);
	overflow-wrap: anywhere;
	-webkit-box-orient: vertical;
	-webkit-line-clamp: 4;
}

.bookMeta {
	display: flex;
	flex-direction: column;
	gap: 2px;
	min-width: 0;
	padding: 0 2px;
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
	font-size: 0.9rem;
	font-weight: 700;
}

.bookAuthor {
	--novel-author-avatar: 18px;

	color: color(from var(--MI_THEME-fg) srgb r g b / 0.88);
	font-size: 0.9rem;
	font-weight: 600;

	&:hover {
		color: var(--MI_THEME-accent);
		text-decoration: none;
	}
}

.bookChapters {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.6);
	font-size: 0.8rem;
	font-variant-numeric: tabular-nums;

	&:hover {
		color: var(--MI_THEME-accent);
		text-decoration: none;
	}
}

.bookCoverLink {
	display: block;
	color: inherit;
}

@media (hover: hover) {
	.bookCoverLink:hover .cover {
		box-shadow:
			0 0 0 1px color-mix(in srgb, var(--MI_THEME-accent) 28%, var(--MI_THEME-divider)),
			0 18px 24px -16px rgb(0 0 0 / 0.56),
			0 6px 10px -6px rgb(0 0 0 / 0.28),
			inset 0 1px 0 rgb(255 255 255 / 0.18);
		transform: translateY(-2px);
	}
}

.bookCoverLink:focus-visible .cover {
	box-shadow:
		0 0 0 1px color-mix(in srgb, var(--MI_THEME-accent) 28%, var(--MI_THEME-divider)),
		0 18px 24px -16px rgb(0 0 0 / 0.56),
		0 6px 10px -6px rgb(0 0 0 / 0.28),
		inset 0 1px 0 rgb(255 255 255 / 0.18);
	transform: translateY(-2px);
}

@media (prefers-reduced-motion: reduce) {
	.cover {
		transition: none;
	}

	.bookCoverLink:hover .cover,
	.bookCoverLink:focus-visible .cover {
		transform: none;
	}
}

@container (min-width: 460px) {
	.shelf {
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 24px 18px;
	}
}

@container (min-width: 630px) {
	.shelf {
		grid-template-columns: repeat(4, minmax(0, 1fr));
		gap: 26px 20px;
	}
}

@container (min-width: 810px) {
	.shelf {
		grid-template-columns: repeat(5, minmax(0, 1fr));
	}
}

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

.listCover {
	width: 100%;
	aspect-ratio: 2 / 3;
	object-fit: cover;
	display: block;
	border-radius: 5px;
	background: var(--MI_THEME-panel);
	box-shadow:
		0 0 0 1px var(--MI_THEME-divider),
		0 5px 10px -7px rgb(0 0 0 / 0.38);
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
	padding: 10px 16px 12px;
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

@container (max-width: 480px) {
	.main {
		padding: 12px;
	}

	.actions {
		padding: 8px 12px 10px;
	}
}
</style>
