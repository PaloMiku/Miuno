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
	<div class="_spacer _gaps" :class="$style.page" style="--MI_SPACER-w: 820px;">
		<MkLoading v-if="loading && book == null"/>
		<MkError v-else-if="failed && book == null" @retry="reset"/>
		<template v-else-if="book">
			<section class="_panel" :class="$style.overview">
				<div :class="$style.coverWrap">
					<NovelCover :book="book"/>
				</div>
				<div :class="$style.details">
					<div :class="$style.heading">
						<h1>{{ book.title }}</h1>
						<button
							v-if="isOwner"
							type="button"
							class="_button"
							:class="$style.manage"
							:disabled="bookStatusBusy"
							aria-haspopup="menu"
							:aria-label="i18n.ts.manage"
							@click="openManagement"
						>
							<i class="ti ti-dots"></i>
							<span>{{ i18n.ts.manage }}</span>
						</button>
					</div>
					<div :class="$style.meta">
						<NovelAuthor class="_link" :username="book.username"/>
						<span v-if="book.draft || book.hasDrafts" :class="$style.badge">{{ i18n.ts.draft }}</span>
					</div>
				</div>
				<div v-if="earliestPublished || book.latestChapterId || $i" :class="$style.actions">
					<MkButton v-if="earliestPublished" rounded primary type="routerLink" :to="'/novels/' + earliestPublished.id">
						<i class="ti ti-player-play"></i> {{ t.readFromStart }}
					</MkButton>
					<MkButton v-if="$i" rounded :wait="shelfBusy" @click="toggleShelf">
						<i :class="book.inBookshelf ? 'ti ti-books-off' : 'ti ti-books'"></i>
						{{ book.inBookshelf ? t.removeFromShelf : t.addToShelf }}
					</MkButton>
					<MkA
						v-if="book.latestChapterId && book.latestChapterId !== earliestPublished?.id"
						:class="$style.latest"
						:to="'/novels/' + book.latestChapterId"
					>
						{{ t.latestChapter }} <i class="ti ti-chevron-right"></i>
					</MkA>
				</div>
				<p v-if="book.description" :class="$style.description">{{ book.description }}</p>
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
					<div v-if="book.chapterCount > 1 || isOwner" :class="$style.catalogTools">
						<MkButton v-if="book.chapterCount > 1" small rounded @click="toggleOrder">
							<i class="ti ti-arrows-sort"></i> {{ orderLabel }}
						</MkButton>
						<MkButton v-if="isOwner" small rounded :primary="!earliestPublished" type="routerLink" :to="bookPath(book.id) + '/chapters/new'">
							<i class="ti ti-plus"></i> {{ t.addChapter }}
						</MkButton>
					</div>
				</header>
				<div v-if="chapters.length || (isOwner && volumes.length)" :class="$style.chapters">
					<section v-for="group in displayedGroups" :key="groupKey(group)" :class="[$style.volumeGroup, { [$style.grouped]: volumes.length }]">
						<button
							v-if="volumes.length"
							type="button"
							class="_button"
							:class="$style.volumeHeader"
							:aria-expanded="!isGroupCollapsed(groupKey(group))"
							@click="toggleGroup(groupKey(group))"
						>
							<span :class="$style.volumeHeaderTitle">
								<i
									class="ti ti-chevron-down"
									:class="[$style.volumeChevron, { [$style.collapsed]: isGroupCollapsed(groupKey(group)) }]"
								></i>
								<strong>{{ group.volume?.title ?? t.noVolume }}</strong>
							</span>
							<small v-if="moreChapters || loadingChapters || failedChapters">{{ i18n.tsx._novels.loadedChapters({ n: group.chapters.length }) }}</small>
							<small v-else>{{ i18n.tsx._novels.totalChapters({ n: group.chapters.length }) }}</small>
						</button>
						<template v-if="!isGroupCollapsed(groupKey(group))">
							<div v-for="chapter in group.chapters" :key="chapter.id" :class="$style.chapter">
								<MkA :to="'/novels/' + chapter.id" :class="$style.chapterMain">
									<span :class="$style.chapterText">
										<span :class="$style.chapterTitle">
											{{ chapter.title }}
											<small v-if="chapter.draft" :class="$style.badge">{{ i18n.ts.draft }}</small>
										</span>
										<small v-if="chapter.excerpt" :class="$style.excerpt">{{ chapter.excerpt }}</small>
									</span>
									<small :class="$style.chapterMeta">{{ chapter.length.toLocaleString() }} {{ t.characters }}</small>
								</MkA>
								<button
									v-if="isOwner"
									type="button"
									class="_button"
									:class="$style.chapterMore"
									:aria-label="chapter.title + ' · ' + i18n.ts.manage"
									:title="i18n.ts.manage"
									aria-haspopup="menu"
									:disabled="chapterStatusBusyId != null"
									@click="openChapterMenu($event, chapter)"
								>
									<i class="ti ti-dots" aria-hidden="true"></i>
								</button>
							</div>
							<div v-if="!group.chapters.length" :class="$style.groupEmpty">{{ t.catalogEmpty }}</div>
						</template>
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
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkResult from '@/components/global/MkResult.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { useRouter } from '@/router.js';
import * as os from '@/os.js';
import NovelAuthor from './NovelAuthor.vue';
import NovelCover from './NovelCover.vue';
import {
	BOOK_PAGE_SIZE,
	bookPath,
	createBookVolume,
	deleteBook,
	deleteBookVolume,
	fetchBook,
	fetchBookChapters,
	fetchBookVolumes,
	fetchChapter,
	updateBookVolume,
} from './books.js';
import type { BookChapter, BookDetail, BookVolume } from './books.js';

const props = defineProps<{ bookId: string }>();
const router = useRouter();
const t = i18n.ts._novels;
const book = ref<BookDetail | null>(null);
const chapters = ref<BookChapter[]>([]);
const volumes = ref<BookVolume[]>([]);
const showVolumeManager = ref(false);
const collapsedGroups = ref(new Set<string>());
const volumeBusy = ref(false);
const loading = ref(false);
const failed = ref(false);
const loadingChapters = ref(false);
const failedChapters = ref(false);
const moreChapters = ref(false);
const shelfBusy = ref(false);
const bookStatusBusy = ref(false);
const chapterStatusBusyId = ref<string | null>(null);
const order = ref<'newest' | 'oldest'>('newest');
const orderLabel = computed(() => order.value === 'newest' ? t.newestFirst : t.oldestFirst);

let bookController: AbortController | null = null;
let chapterController: AbortController | null = null;
let bookGeneration = 0;
let chapterGeneration = 0;
let chapterCursor: string | undefined;
let initialActivation = true;

const isOwner = computed(() => book.value != null && $i?.id === book.value.authorId);

function toggleOrder(): void {
	order.value = order.value === 'newest' ? 'oldest' : 'newest';
}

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
	if (ungrouped.length) {
		groups.push({ volumeId: null, volume: null, chapters: ungrouped });
	}
	return groups;
});

function groupKey(group: { volumeId: string | null }): string {
	return group.volumeId ?? 'ungrouped';
}

function isGroupCollapsed(key: string): boolean {
	return collapsedGroups.value.has(key);
}

function toggleGroup(key: string): void {
	const next = new Set(collapsedGroups.value);
	if (next.has(key)) {
		next.delete(key);
	} else {
		next.add(key);
	}
	collapsedGroups.value = next;
}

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

function openManagement(ev: MouseEvent): void {
	const current = book.value;
	if (!current || !isOwner.value) return;
	os.popupMenu([{
		type: 'link',
		icon: 'ti ti-pencil',
		text: t.editBook,
		to: bookPath(current.id) + '/edit',
	}, {
		icon: 'ti ti-stack-2',
		text: t.volumeManager,
		active: showVolumeManager.value,
		action: () => {
			showVolumeManager.value = !showVolumeManager.value;
		},
	}, { type: 'divider' }, {
		icon: current.draft ? 'ti ti-eye' : 'ti ti-eye-off',
		text: current.draft ? t.publish : t.unpublish,
		action: toggleBookDraft,
	}, { type: 'divider' }, {
		icon: 'ti ti-trash',
		text: t.deleteBook,
		danger: true,
		action: deleteBookAction,
	}], ev.currentTarget ?? ev.target);
}

async function deleteBookAction(): Promise<void> {
	const current = book.value;
	if (current == null || !isOwner.value || bookStatusBusy.value) return;
	const { canceled } = await os.confirm({
		type: 'warning',
		text: i18n.tsx._novels.deleteBookConfirm({ title: current.title }),
	});
	if (canceled || book.value?.id !== current.id) return;
	bookStatusBusy.value = true;
	try {
		await deleteBook(current.id);
		if (book.value?.id === current.id) router.push('/novels');
	} catch {
		os.alert({ type: 'error', text: t.deleteBookFailed });
	} finally {
		bookStatusBusy.value = false;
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

function openChapterMenu(ev: MouseEvent, chapter: BookChapter): void {
	if (!isOwner.value) return;
	os.popupMenu([{
		type: 'link',
		icon: 'ti ti-pencil',
		text: t.editChapter,
		to: '/novels/' + chapter.id + '/edit',
	}, {
		icon: chapter.draft ? 'ti ti-eye' : 'ti ti-eye-off',
		text: chapter.draft ? t.publishChapter : t.unpublish,
		action: () => toggleChapterDraft(chapter),
	}], ev.currentTarget ?? ev.target);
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
	--gutter: 20px;
	--indent: var(--gutter);

	&.grouped {
		--indent: calc(var(--gutter) + 24px);
	}

	& + & {
		border-top: 1px solid var(--MI_THEME-divider);
	}

	.chapter {
		align-items: center;

		&:hover, &:focus-within {
			background: var(--MI_THEME-panelHighlight);
		}
	}

	.chapterMain {
		align-items: center;
		gap: 12px;
		padding: 12px var(--gutter) 12px var(--indent);

		&:hover {
			background: transparent;
		}

		&:not(:only-child) {
			padding-right: 4px;
		}
	}

	.chapterMeta {
		flex: none;
		font-variant-numeric: tabular-nums;
	}

	.excerpt {
		-webkit-line-clamp: 1;
	}
}

.volumeHeader {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 10px;
	width: 100%;
	padding: 12px var(--gutter);
	background: color-mix(in srgb, var(--MI_THEME-accent) 6%, transparent);
	text-align: start;

	&:hover, &:focus-visible {
		background: color-mix(in srgb, var(--MI_THEME-accent) 11%, transparent);
	}

	strong {
		overflow-wrap: anywhere;
	}

	small {
		flex-shrink: 0;
		color: color(from var(--MI_THEME-fg) srgb r g b / 0.58);
	}
}

.volumeHeaderTitle {
	display: inline-flex;
	align-items: center;
	gap: 8px;
	min-width: 0;
}

.volumeChevron {
	flex: 0 0 16px;
	text-align: center;
	color: var(--MI_THEME-accent);
	transition: transform 0.15s ease;

	&.collapsed {
		transform: rotate(-90deg);
	}
}

.groupEmpty {
	padding: 14px var(--gutter) 14px var(--indent);
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.58);
	font-size: 0.86em;
}

.chapterMore {
	display: grid;
	place-items: center;
	flex: 0 0 36px;
	height: 36px;
	margin-right: calc(var(--gutter) - 10px);
	border-radius: 50%;
	font-size: 1.15em;
	color: color-mix(in srgb, var(--MI_THEME-fg) 65%, transparent);

	&:hover, &:focus-visible {
		background: var(--MI_THEME-accentedBg);
		color: var(--MI_THEME-accent);
	}
}

@container (max-width: 520px) {
	.volumeGroup {
		--gutter: 16px;
	}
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

.page {
	container-type: inline-size;
}

.overview {
	display: grid;
	grid-template-columns: clamp(108px, 16cqi, 124px) minmax(0, 1fr);
	gap: 16px 24px;
	align-items: center;
	padding: 22px;

	h1 {
		margin: 0;
		font-size: clamp(1.4em, 4cqi, 1.85em);
		line-height: 1.3;
		overflow-wrap: anywhere;
	}
}

.coverWrap {
	grid-row: 1 / 3;
	align-self: start;
}

.details {
	display: grid;
	gap: 10px;
	min-width: 0;
}

.heading,
.meta,
.actions,
.catalogTools,
.manage,
.latest {
	display: flex;
	align-items: center;
	gap: 8px;
}

.heading {
	justify-content: space-between;
	align-items: flex-start;
}

.manage {
	flex: none;
	padding: 7px 12px;
	gap: 5px;
	border-radius: 20px;
	background: var(--MI_THEME-buttonBg);
	font-size: 0.9em;

	&:hover {
		background: var(--MI_THEME-buttonHoverBg);
	}
}

.meta {
	--novel-author-avatar: 1.6em;
	flex-wrap: wrap;
	color: color-mix(in srgb, var(--MI_THEME-fg) 75%, transparent);
	font-size: 0.92em;
}

.actions {
	flex-wrap: wrap;
}

.catalogTools {
	flex: 1;
	flex-wrap: wrap;
	justify-content: flex-end;
	gap: 6px;
	min-width: 0;
}

.actions > * {
	max-width: 100%;
}

.latest {
	padding: 7px 4px;
	color: var(--MI_THEME-accent);
	font-size: 0.92em;
	gap: 3px;
}

.description {
	grid-column: 1 / -1;
	margin: 0;
	padding-top: 14px;
	border-top: 1px solid var(--MI_THEME-divider);
	color: color-mix(in srgb, var(--MI_THEME-fg) 84%, transparent);
	line-height: 1.75;
	overflow-wrap: anywhere;
	white-space: pre-wrap;
}

@container (max-width: 560px) {
	.overview {
		grid-template-columns: clamp(76px, 24cqi, 104px) minmax(0, 1fr);
		gap: 14px;
		padding: 16px;
	}

	.coverWrap {
		grid-row: 1;
	}

	.details {
		gap: 6px;
	}

	.manage {
		padding: 8px;

		span {
			display: none;
		}
	}

	.actions {
		grid-column: 1 / -1;

		> * {
			flex: 1 1 auto;
			justify-content: center;
		}
	}
}
</style>
