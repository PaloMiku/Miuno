<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<template #leading>
		<MkA :class="$style.backLink" to="/novels" :aria-label="t.name" :title="t.name">
			<i class="ti ti-chevron-left"></i>
		</MkA>
	</template>
	<div class="_spacer _gaps" style="--MI_SPACER-w: 820px;">
		<MkLoading v-if="loading && book == null"/>
		<MkError v-else-if="failed && book == null" @retry="reset"/>
		<template v-else-if="book">
			<section :class="[$style.overview, !hasSide && $style.noSide]">
				<div :class="$style.coverWrap">
					<img
						v-if="showCover"
						:src="book.coverUrl ?? undefined"
						:class="$style.cover"
						alt=""
						loading="lazy"
						decoding="async"
						@error="coverFailed = true"
					/>
					<div v-else :class="$style.coverPlaceholder">
						<i class="ti ti-book"></i>
					</div>
				</div>
				<div :class="$style.details">
					<h1>{{ book.title }}</h1>
					<div :class="$style.meta">
						<NovelAuthor class="_link" :username="book.username"/>
						<span v-if="book.draft || book.hasDrafts" :class="$style.badge">{{ i18n.ts.draft }}</span>
					</div>
					<p v-if="book.description" :class="$style.description">{{ book.description }}</p>
					<p v-else :class="$style.noDescription">{{ t.noDescription }}</p>
				</div>
				<div v-if="hasSide" :class="$style.side">
					<div :class="$style.actions">
						<MkButton v-if="earliestPublished" full primary type="routerLink" :to="'/novels/' + earliestPublished.id">
							<i class="ti ti-player-play"></i> {{ t.readFromStart }}
						</MkButton>
						<MkButton v-if="isOwner" full :primary="!earliestPublished" type="routerLink" :to="bookPath(book.id) + '/chapters/new'">
							<i class="ti ti-pencil-plus"></i> {{ t.addChapter }}
						</MkButton>
						<MkButton v-if="isOwner" full type="routerLink" :to="bookPath(book.id) + '/edit'">
							<i class="ti ti-pencil"></i> {{ t.editBook }}
						</MkButton>
						<MkButton v-if="isOwner" full @click="showVolumeManager = !showVolumeManager">
							<i class="ti ti-stack-2"></i> {{ t.volumeManager }}
						</MkButton>
						<MkButton v-if="isOwner" full :wait="bookStatusBusy" @click="toggleBookDraft">
							<i :class="book.draft ? 'ti ti-eye' : 'ti ti-eye-off'"></i>
							{{ book.draft ? t.publish : t.unpublish }}
						</MkButton>
						<MkButton v-if="$i" full :wait="shelfBusy" @click="toggleShelf">
							<i :class="book.inBookshelf ? 'ti ti-books-off' : 'ti ti-books'"></i>
							{{ book.inBookshelf ? t.removeFromShelf : t.addToShelf }}
						</MkButton>
						<MkButton
							v-if="book.latestChapterId && book.latestChapterId !== earliestPublished?.id"
							full
							type="routerLink"
							:to="'/novels/' + book.latestChapterId"
						>
							<i class="ti ti-player-play"></i> {{ t.latestChapter }}
						</MkButton>
					</div>
				</div>
			</section>

			<section v-if="isOwner && showVolumeManager" class="_panel" :class="$style.volumePanel">
				<header :class="$style.volumePanelHeader">
					<strong><i class="ti ti-stack-2"></i> {{ t.volumeManager }}</strong>
					<MkButton small primary :wait="volumeBusy" @click="createVolume">
						<i class="ti ti-plus"></i> {{ t.addVolume }}
					</MkButton>
				</header>
				<div v-if="volumes.length" :class="$style.volumeRows">
					<div v-for="volume in volumes" :key="volume.id" :class="$style.volumeRow">
						<span :class="$style.volumeRowTitle">{{ volume.title }}</span>
						<div :class="$style.volumeRowActions">
							<MkButton small :disabled="volumeBusy" @click="renameVolume(volume)">
								<i class="ti ti-pencil"></i> {{ t.renameVolume }}
							</MkButton>
							<MkButton small danger :disabled="volumeBusy" @click="deleteVolume(volume)">
								<i class="ti ti-trash"></i> {{ t.deleteVolume }}
							</MkButton>
						</div>
					</div>
				</div>
				<div v-else :class="$style.volumeEmpty">{{ t.volumeEmpty }}</div>
			</section>

			<section class="_panel" :class="$style.catalog">
				<header :class="$style.catalogHeader">
					<div :class="$style.catalogTitle">
						<strong><i class="ti ti-list"></i> {{ t.catalog }}</strong>
						<small>{{ i18n.tsx._novels.totalChapters({ n: book.chapterCount }) }}</small>
					</div>
					<MkRadios v-if="book.chapterCount > 1" v-model="order" :options="orderOptions"/>
				</header>
				<div v-if="chapters.length || (isOwner && volumes.length)" :class="$style.chapters">
					<section v-for="group in displayedGroups" :key="group.volumeId ?? 'ungrouped'" :class="$style.volumeGroup">
						<header v-if="group.volume || volumes.length" :class="$style.volumeHeader">
							<strong>{{ group.volume?.title ?? t.noVolume }}</strong>
							<small>{{ group.chapters.length }}</small>
						</header>
						<div v-for="chapter in group.chapters" :key="chapter.id" :class="$style.chapter">
						<MkA :to="'/novels/' + chapter.id" :class="$style.chapterMain">
							<span :class="$style.chapterText">
								<span :class="$style.chapterTitle">
									{{ chapter.title }}
									<small v-if="chapter.draft" :class="$style.badge">{{ i18n.ts.draft }}</small>
								</span>
								<small v-if="chapter.excerpt" :class="$style.excerpt">{{ chapter.excerpt }}</small>
								<small :class="$style.chapterMeta">
									{{ chapter.length.toLocaleString() }} {{ t.characters }}
								</small>
							</span>
						</MkA>
						<div v-if="isOwner" :class="$style.chapterActions">
							<button
								type="button"
								:class="$style.chapterToggle"
								:disabled="chapterStatusBusyId != null"
								@click="toggleChapterDraft(chapter)"
							>
								<i :class="chapter.draft ? 'ti ti-eye' : 'ti ti-eye-off'"></i>
								<span>{{ chapter.draft ? t.publishChapter : t.unpublish }}</span>
							</button>
							<MkA :to="'/novels/' + chapter.id + '/edit'" :class="$style.edit">
								<i class="ti ti-pencil"></i>
								<span>{{ t.editChapter }}</span>
							</MkA>
						</div>
						</div>
						<div v-if="!group.chapters.length" :class="$style.groupEmpty">{{ t.catalogEmpty }}</div>
					</section>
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
import NovelAuthor from './NovelAuthor.vue';
import {
	BOOK_PAGE_SIZE,
	bookPath,
	createBookVolume,
	deleteBookVolume,
	fetchBook,
	fetchBookChapters,
	fetchBookVolumes,
	fetchChapter,
	updateBookVolume,
} from './books.js';
import type { BookChapter, BookDetail, BookVolume } from './books.js';

const props = defineProps<{ bookId: string }>();
const t = i18n.ts._novels;
const book = ref<BookDetail | null>(null);
const chapters = ref<BookChapter[]>([]);
const volumes = ref<BookVolume[]>([]);
const showVolumeManager = ref(false);
const volumeBusy = ref(false);
const loading = ref(false);
const failed = ref(false);
const loadingChapters = ref(false);
const failedChapters = ref(false);
const moreChapters = ref(false);
const shelfBusy = ref(false);
const bookStatusBusy = ref(false);
const chapterStatusBusyId = ref<string | null>(null);
const coverFailed = ref(false);
const order = ref<'newest' | 'oldest'>('newest');

let bookController: AbortController | null = null;
let chapterController: AbortController | null = null;
let bookGeneration = 0;
let chapterGeneration = 0;
let chapterCursor: string | undefined;
let initialActivation = true;

const isOwner = computed(() => book.value != null && $i?.id === book.value.authorId);
const showCover = computed(() => !coverFailed.value && Boolean(book.value?.coverUrl));
const hasSide = computed(() => book.value != null && Boolean(book.value.latestChapterId || isOwner.value || $i));
const orderOptions = computed<MkRadiosOption[]>(() => [
	{ value: 'newest', label: t.newestFirst },
	{ value: 'oldest', label: t.oldestFirst },
]);
const displayedChapters = computed(() => order.value === 'oldest' ? [...chapters.value].reverse() : chapters.value);
const displayedGroups = computed(() => {
	if (volumes.value.length === 0) {
		return [{ volumeId: null, volume: null, chapters: displayedChapters.value }];
	}
	const ordered = displayedChapters.value;
	const knownIds = new Set(volumes.value.map(volume => volume.id));
	const groups: { volumeId: string | null; volume: BookVolume | null; chapters: BookChapter[] }[] = [];
	for (const volume of volumes.value) {
		const items = ordered.filter(chapter => chapter.volumeId === volume.id);
		if (items.length || isOwner.value) {
			groups.push({ volumeId: volume.id, volume, chapters: items });
		}
	}
	const ungrouped = ordered.filter(chapter => chapter.volumeId == null || !knownIds.has(chapter.volumeId));
	if (ungrouped.length || isOwner.value) {
		groups.push({ volumeId: null, volume: null, chapters: ungrouped });
	}
	return groups;
});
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
	coverFailed.value = false;

	try {
		const loaded = await fetchBook(props.bookId, current.signal);
		if (run !== bookGeneration || current.signal.aborted) return;
		book.value = loaded;
		const loadedVolumes = await fetchBookVolumes(props.bookId, current.signal).catch(() => []);
		if (run !== bookGeneration || current.signal.aborted) return;
		volumes.value = loadedVolumes;
		if (!isOwner.value) showVolumeManager.value = false;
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
	volumes.value = [];
	showVolumeManager.value = false;
	void loadBook();
	resetChapters();
}

function refresh(): void {
	void loadBook();
	resetChapters();
}

async function reloadVolumes(): Promise<void> {
	try {
		volumes.value = await fetchBookVolumes(props.bookId);
	} catch {
		// Keep the last shown volumes when refreshing fails.
	}
}

async function createVolume(): Promise<void> {
	if (!isOwner.value || volumeBusy.value) return;
	const { canceled, result } = await os.inputText({
		title: t.volumeTitle,
		placeholder: t.volumeNamePlaceholder,
		default: '',
		maxLength: 150,
	});
	const title = result?.trim() ?? '';
	if (canceled || title === '') return;
	volumeBusy.value = true;
	try {
		await createBookVolume(props.bookId, title);
		await reloadVolumes();
	} catch {
		os.alert({ type: 'error', text: t.volumeSaveError });
	} finally {
		volumeBusy.value = false;
	}
}

async function renameVolume(volume: BookVolume): Promise<void> {
	if (!isOwner.value || volumeBusy.value) return;
	const { canceled, result } = await os.inputText({
		title: t.volumeTitle,
		placeholder: t.volumeNamePlaceholder,
		default: volume.title,
		maxLength: 150,
	});
	const title = result?.trim() ?? '';
	if (canceled || title === '' || title === volume.title) return;
	volumeBusy.value = true;
	try {
		await updateBookVolume(volume.id, title);
		await reloadVolumes();
	} catch {
		os.alert({ type: 'error', text: t.volumeSaveError });
	} finally {
		volumeBusy.value = false;
	}
}

async function deleteVolume(volume: BookVolume): Promise<void> {
	if (!isOwner.value || volumeBusy.value) return;
	const { canceled } = await os.confirm({
		type: 'warning',
		text: i18n.tsx._novels.deleteVolumeConfirm({ title: volume.title }),
	});
	if (canceled) return;
	volumeBusy.value = true;
	try {
		await deleteBookVolume(volume.id);
		await reloadVolumes();
	} catch {
		os.alert({ type: 'error', text: t.volumeSaveError });
	} finally {
		volumeBusy.value = false;
	}
}

async function toggleBookDraft(): Promise<void> {
	const current = book.value;
	if (current == null || !isOwner.value || bookStatusBusy.value) return;
	const target = !current.draft;
	if (target) {
		const { canceled } = await os.confirm({ type: 'warning', text: t.unpublishConfirm });
		if (canceled || book.value?.id !== current.id) return;
	}
	bookStatusBusy.value = true;
	try {
		await miunoApi('miuno/books/update', {
			bookId: current.id,
			title: current.title,
			description: current.description,
			draft: target,
		});
		if (book.value?.id === current.id) {
			book.value = { ...book.value, draft: target };
		}
	} catch {
		os.alert({ type: 'error', text: t.saveError });
	} finally {
		bookStatusBusy.value = false;
	}
}

async function toggleChapterDraft(chapter: BookChapter): Promise<void> {
	if (chapterStatusBusyId.value != null) return;
	const target = !chapter.draft;
	if (target) {
		const { canceled } = await os.confirm({ type: 'warning', text: t.unpublishConfirm });
		if (canceled || !chapters.value.some(item => item.id === chapter.id)) return;
	}
	chapterStatusBusyId.value = chapter.id;
	try {
		const latest = await fetchChapter(chapter.id);
		await miunoApi('miuno/novels/update', {
			id: chapter.id,
			title: latest.chapter.title,
			series: latest.chapter.series,
			body: latest.chapter.body,
			volumeId: latest.chapter.volumeId ?? null,
			draft: target,
		});
		refresh();
	} catch {
		os.alert({ type: 'error', text: t.saveError });
	} finally {
		chapterStatusBusyId.value = null;
	}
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
	title: t.catalog,
	icon: 'ti ti-book',
}));
</script>

<style lang="scss" module>
@use './catalog';

.volumePanel {
	display: flex;
	flex-direction: column;
	gap: 12px;
	padding: 16px 20px;
}

.volumePanelHeader {
	display: flex;
	align-items: center;
	justify-content: space-between;
	flex-wrap: wrap;
	gap: 12px;

	strong {
		display: inline-flex;
		align-items: center;
		gap: 6px;
	}
}

.volumeRows {
	display: flex;
	flex-direction: column;
}

.volumeRow {
	display: flex;
	align-items: center;
	justify-content: space-between;
	flex-wrap: wrap;
	gap: 10px;
	padding: 10px 0;

	& + & {
		border-top: solid 0.5px var(--MI_THEME-divider);
	}
}

.volumeRowTitle {
	flex: 1;
	min-width: 120px;
	overflow-wrap: anywhere;
}

.volumeRowActions {
	display: flex;
	flex-wrap: wrap;
	gap: 6px;
}

.volumeEmpty {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.6);
	font-size: 0.9em;
}

.volumeGroup {
	& + & {
		border-top: solid 0.5px var(--MI_THEME-divider);
	}
}

.volumeHeader {
	display: flex;
	align-items: baseline;
	justify-content: space-between;
	gap: 10px;
	padding: 10px 20px;
	background: var(--MI_THEME-bg);
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.82);
	font-size: 0.9em;

	strong {
		overflow-wrap: anywhere;
	}

	small {
		color: color(from var(--MI_THEME-fg) srgb r g b / 0.58);
	}
}

.groupEmpty {
	padding: 14px 20px;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.58);
	font-size: 0.86em;
}

.backLink {
	display: inline-flex;
	flex-shrink: 0;
	align-items: center;
	padding: 0 4px;
	color: inherit;
	font-weight: 600;
	white-space: nowrap;

	&:hover {
		color: var(--MI_THEME-accent);
		text-decoration: none;
	}
}

.overview {
	display: grid;
	grid-template-columns: clamp(84px, 20cqi, 112px) minmax(0, 1fr) clamp(120px, 24cqi, 168px);
	gap: 16px 20px;
	align-items: start;
	min-width: 0;

	&.noSide {
		grid-template-columns: clamp(84px, 20cqi, 112px) minmax(0, 1fr);
	}

	h1 {
		margin: 0;
		font-size: clamp(1.35em, 4cqi, 1.8em);
		line-height: 1.35;
		overflow-wrap: anywhere;
	}
}

.coverWrap {
	min-width: 0;
}

.cover,
.coverPlaceholder {
	display: block;
	width: 100%;
	aspect-ratio: 2 / 3;
	border-radius: 6px;
	background: var(--MI_THEME-panel);
	box-shadow:
		0 0 0 1px var(--MI_THEME-divider),
		0 10px 18px -12px rgb(0 0 0 / 0.44);
}

.cover {
	object-fit: cover;
}

.coverPlaceholder {
	display: grid;
	place-items: center;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.35);
	font-size: 2em;
}

.details {
	display: flex;
	flex-direction: column;
	gap: 12px;
	min-width: 0;
}

.description,
.noDescription {
	margin: 0;
	line-height: 1.7;
	overflow-wrap: anywhere;
	white-space: pre-wrap;
}

.description {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.84);
}

.noDescription {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.55);
}

.meta {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 8px 12px;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.68);
	font-size: 0.86em;
	overflow-wrap: anywhere;
}

.side {
	min-width: 0;
}

.actions {
	display: flex;
	flex-direction: column;
	align-items: stretch;
	gap: 8px;
}

@container (max-width: 420px) {
	.overview,
	.overview.noSide {
		grid-template-columns: 84px minmax(0, 1fr);
		gap: 12px 16px;
	}

	.side {
		grid-column: 1 / -1;
	}

	.actions {
		flex-direction: row;
		flex-wrap: wrap;
		padding-top: 12px;
		border-top: solid 0.5px var(--MI_THEME-divider);
	}
}
</style>
