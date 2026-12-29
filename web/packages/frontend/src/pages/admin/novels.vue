<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<div class="_spacer _gaps" style="--MI_SPACER-w: 1000px;">
		<MkInfo>{{ t.adminDescription }}</MkInfo>

		<section :class="$style.filters">
			<MkInput v-model="search" type="search" :spellcheck="false">
				<template #label>{{ t.adminSearch }}</template>
				<template #caption>{{ t.adminSearchPlaceholder }}</template>
				<template #prefix><i class="ti ti-search"></i></template>
			</MkInput>
			<MkSelect v-model="status" :items="statusOptions">
				<template #label>{{ t.adminStatus }}</template>
			</MkSelect>
			<MkInput v-model="authorId" type="text" :spellcheck="false">
				<template #label>{{ t.adminAuthorId }}</template>
			</MkInput>
			<div :class="$style.filterActions">
				<MkButton primary :disabled="loading" @click="applyFilters">
					<i class="ti ti-filter"></i> {{ t.adminApplyFilters }}
				</MkButton>
				<MkButton :disabled="loading" @click="clearFilters">
					<i class="ti ti-x"></i> {{ t.adminClearFilters }}
				</MkButton>
			</div>
		</section>

		<MkLoading v-if="loading && books.length === 0"/>
		<MkError v-else-if="failed && books.length === 0" @retry="reload"/>
		<MkResult v-else-if="books.length === 0" type="empty" :text="t.adminEmpty"/>
		<div v-else class="_gaps_s">
			<div v-for="book in books" :key="book.id" :class="$style.book">
				<MkA :to="bookAdminPath(book.id)" :class="$style.bookMain">
					<span :class="$style.bookTitle">
						<span>{{ book.title }}</span>
						<small v-if="book.draft" :class="$style.draftBadge">{{ i18n.ts.draft }}</small>
						<small v-if="book.authorSuspended" :class="$style.warnBadge">{{ t.adminSuspendedAuthor }}</small>
						<small v-if="book.authorDeleted" :class="$style.dangerBadge">{{ t.adminDeletedAuthor }}</small>
					</span>
					<span :class="$style.bookMeta">
						<span><i class="ti ti-user"></i> @{{ book.username }}</span>
						<span><i class="ti ti-section"></i> {{ t.adminChapterCount }} {{ book.chapterCount }}</span>
						<span><i class="ti ti-check"></i> {{ t.adminPublishedCount }} {{ book.publishedCount }}</span>
						<span><i class="ti ti-file"></i> {{ t.adminDraftCount }} {{ book.draftCount }}</span>
						<span><i class="ti ti-writing"></i> {{ book.totalLength.toLocaleString() }} {{ t.characters }}</span>
					</span>
					<span v-if="book.description" :class="$style.excerpt">{{ book.description }}</span>
					<span v-if="book.latestChapterId" :class="$style.latest">
						{{ t.latestChapter }}: {{ book.latestChapterTitle }}
					</span>
				</MkA>
				<MkButton small :to="bookAdminPath(book.id)" type="routerLink">
					<i class="ti ti-settings"></i> {{ t.adminOpenBook }}
				</MkButton>
			</div>
			<MkLoading v-if="loadingMore"/>
			<MkError v-else-if="failed" @retry="loadMore"/>
			<MkButton v-else-if="hasMore" primary @click="loadMore">
				<i class="ti ti-chevron-down"></i> {{ i18n.ts.loadMore }}
			</MkButton>
			<MkInfo v-else-if="books.length >= PAGE_SIZE">{{ t.adminNoMore }}</MkInfo>
		</div>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { ref } from 'vue';
import type { OperationOutputs } from '../../../../../../sdk/typescript/src/miuno.js';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkInput from '@/components/MkInput.vue';
import MkLoading from '@/components/global/MkLoading.vue';
import MkResult from '@/components/global/MkResult.vue';
import MkSelect from '@/components/MkSelect.vue';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { miunoApi } from '@/utility/misskey-api.js';

type AdminBook = OperationOutputs['miuno/admin/novels/books/list'][number];
type BookStatus = '' | 'published' | 'draft' | 'empty';

const PAGE_SIZE = 20;
const t = i18n.ts._novels;
const statusOptions = [
	{ value: '', label: t.adminStatusAll },
	{ value: 'published', label: t.adminStatusPublished },
	{ value: 'draft', label: t.adminStatusDraft },
	{ value: 'empty', label: t.adminStatusEmpty },
];

const search = ref('');
const status = ref<BookStatus>('');
const authorId = ref('');
const books = ref<AdminBook[]>([]);
const loading = ref(false);
const loadingMore = ref(false);
const failed = ref(false);
const hasMore = ref(false);
let untilId: string | undefined;
let generation = 0;
let controller: AbortController | null = null;

function bookAdminPath(bookId: string): string {
	return `/admin/novels/books/${encodeURIComponent(bookId)}`;
}

async function fetchPage(append: boolean): Promise<void> {
	const run = ++generation;
	controller?.abort();
	const current = new AbortController();
	controller = current;
	if (append) {
		loadingMore.value = true;
	} else {
		loading.value = true;
		books.value = [];
		hasMore.value = false;
		untilId = undefined;
	}
	failed.value = false;
	try {
		const batch = await miunoApi('miuno/admin/novels/books/list', {
			search: search.value.trim() || undefined,
			status: status.value,
			authorId: authorId.value.trim() || undefined,
			untilId: append ? untilId : undefined,
		}, undefined, current.signal);
		if (run !== generation || current.signal.aborted) return;
		const known = new Set(books.value.map(book => book.id));
		books.value.push(...batch.filter(book => !known.has(book.id)));
		untilId = batch.at(-1)?.id;
		hasMore.value = batch.length === PAGE_SIZE;
	} catch {
		if (run === generation && !current.signal.aborted) failed.value = true;
	} finally {
		if (run === generation) {
			loading.value = false;
			loadingMore.value = false;
		}
	}
}

function applyFilters(): void {
	void fetchPage(false);
}

function clearFilters(): void {
	search.value = '';
	status.value = '';
	authorId.value = '';
	void fetchPage(false);
}

function reload(): void {
	void fetchPage(false);
}

function loadMore(): void {
	if (loadingMore.value || !hasMore.value) return;
	void fetchPage(true);
}

void fetchPage(false);

definePage(() => ({
	title: t.adminTitle,
	icon: 'ti ti-book',
}));
</script>

<style lang="scss" module>
.filters {
	display: grid;
	grid-template-columns: minmax(0, 2fr) minmax(0, 1fr) minmax(0, 1fr);
	gap: 12px;
	align-items: start;
}

.filterActions {
	display: flex;
	flex-wrap: wrap;
	gap: 8px;
	grid-column: 1 / -1;
}

.book {
	display: flex;
	align-items: center;
	gap: 12px;
	padding: 12px 14px;
	border-radius: 10px;
	background: color-mix(in srgb, var(--MI_THEME-fg) 3%, transparent);
	box-shadow: inset 0 0 0 1px var(--MI_THEME-divider);
}

.bookMain {
	display: flex;
	flex: 1;
	flex-direction: column;
	gap: 4px;
	min-width: 0;
	color: inherit;
	text-decoration: none;
}

.bookTitle {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 8px;
	font-weight: 700;
}

.bookMeta {
	display: flex;
	flex-wrap: wrap;
	gap: 4px 14px;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.65);
	font-size: 0.85em;
}

.excerpt {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.8);
	font-size: 0.9em;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
}

.latest {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.65);
	font-size: 0.85em;
}

.draftBadge,
.warnBadge,
.dangerBadge {
	padding: 1px 6px;
	border-radius: 4px;
	font-size: 0.8em;
	font-weight: 500;
}

.draftBadge {
	background: color-mix(in srgb, var(--MI_THEME-fg) 10%, transparent);
}

.warnBadge {
	background: color-mix(in srgb, var(--MI_THEME-warn) 18%, transparent);
	color: var(--MI_THEME-warn);
}

.dangerBadge {
	background: color-mix(in srgb, var(--MI_THEME-error) 18%, transparent);
	color: var(--MI_THEME-error);
}

@media (max-width: 720px) {
	.filters {
		grid-template-columns: 1fr;
	}

	.book {
		align-items: stretch;
		flex-direction: column;
	}
}
</style>
