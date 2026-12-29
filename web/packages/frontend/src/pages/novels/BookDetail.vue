<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<BookDetailView
	:key="bookId"
	v-model:order="order"
	:book="book"
	back="/novels"
	:backLabel="t.name"
	:loading="loading"
	:failed="failed"
	:showActions="!!(earliestPublished || book?.latestChapterId || $i)"
	:displayedGroups="displayedGroups"
	:grouped="!!volumes.length"
	:hasChapters="!!chapters.length || (isOwner && !!volumes.length)"
	:chapterPath="id => '/novels/' + id"
	:addChapterPath="volumeAddPath"
	:selectable="isOwner && selectionMode"
	:selectedChapterIds="selectedChapterIds"
	:dragEnabled="isOwner && selectionMode"
	:management="isOwner"
	:loadingChapters="loadingChapters"
	:failedChapters="failedChapters"
	:moreChapters="moreChapters"
	@retry="reset"
	@more="loadMoreChapters"
	@toggleChapter="toggleChapter"
	@moveChapter="moveChapter"
	@reorderChapter="reorderChapter"
>
	<template #management>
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
	</template>
	<template v-if="book" #meta>
		<NovelAuthor class="_link" :username="book.username"/>
		<span v-if="book.draft || book.hasDrafts" :class="$style.badge">{{ i18n.ts.draft }}</span>
	</template>
	<template v-if="book" #actions>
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
	</template>
	<template #afterOverview>
		<section v-if="isOwner && showVolumeManager" class="_panel" :class="$style.volumePanel">
			<header :class="$style.volumePanelHeader">
				<strong><i class="ti ti-stack-2"></i> {{ t.volumeManager }}</strong>
				<MkButton small primary :wait="volumeBusy" @click="createVolume">
					<i class="ti ti-plus"></i> {{ t.addVolume }}
				</MkButton>
			</header>
			<div v-if="volumes.length" :class="$style.volumeRows">
				<div
					v-for="(volume, index) in volumes"
					:key="volume.id"
					:class="[
						$style.volumeRow,
						{
							[$style.volumeDragging]: draggingVolumeId === volume.id,
							[$style.volumeDropBefore]: volumeDropTargetId === volume.id && !volumeDropAfter,
							[$style.volumeDropAfter]: volumeDropTargetId === volume.id && volumeDropAfter,
						},
					]"
					@dragover="onVolumeDragOver($event, volume)"
					@drop.prevent="onVolumeDrop($event, volume)"
				>
					<span
						:class="$style.volumeGrip"
						draggable="true"
						:title="t.volumeManager"
						:aria-label="t.volumeManager"
						@dragstart="onVolumeDragStart($event, volume)"
						@dragend="resetVolumeDrag"
					>
						<i class="ti ti-grip-vertical" aria-hidden="true"></i>
					</span>
					<span :class="$style.volumeRowTitle">{{ volume.title }}</span>
					<div :class="$style.volumeRowActions">
						<MkButton small :disabled="index === 0 || volumeBusy" :aria-label="t.moveVolumeUp" :title="t.moveVolumeUp" @click="moveVolume(volume, -1)">
							<i class="ti ti-arrow-up"></i>
						</MkButton>
						<MkButton small :disabled="index === volumes.length - 1 || volumeBusy" :aria-label="t.moveVolumeDown" :title="t.moveVolumeDown" @click="moveVolume(volume, 1)">
							<i class="ti ti-arrow-down"></i>
						</MkButton>
						<MkA :to="volumeAddPath(volume.id)" :class="$style.volumeAdd" :aria-label="t.quickAddChapter" :title="t.quickAddChapter">
							<i class="ti ti-plus"></i>
						</MkA>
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
	</template>
	<template v-if="book && isOwner" #catalogBanner>
		<div :class="$style.manageBar">
			<div :class="$style.filterRow">
				<input
					v-model="filterSearch"
					type="search"
					:class="$style.filterInput"
					:placeholder="t.searchChapters"
					:aria-label="t.searchChapters"
				>
				<select v-model="filterStatus" :class="$style.filterSelect" :aria-label="t.filterStatus">
					<option value="all">{{ t.filterAll }}</option>
					<option value="published">{{ t.filterPublished }}</option>
					<option value="draft">{{ t.filterDraft }}</option>
				</select>
				<select v-model="filterVolume" :class="$style.filterSelect" :aria-label="t.filterVolume">
					<option value="all">{{ t.filterAll }}</option>
					<option value="ungrouped">{{ t.filterUngrouped }}</option>
					<option v-for="volume in volumes" :key="volume.id" :value="volume.id">{{ volume.title }}</option>
				</select>
			</div>
			<div v-if="selectionMode" :class="$style.selectionRow">
				<MkButton small rounded :disabled="!visibleChapters.length" @click="toggleSelectAll">
					<i :class="allVisibleSelected ? 'ti ti-square-minus' : 'ti ti-square-check'"></i>
					{{ allVisibleSelected ? t.clearSelection : t.selectAll }}
				</MkButton>
				<span :class="$style.selectionCount">{{ i18n.tsx._novels.selectedCount({ n: selectedChapterIds.length }) }}</span>
				<MkButton small rounded :disabled="!selectedChapterIds.length || batchBusy" @click="batchMove">
					<i class="ti ti-folder-input"></i> {{ t.moveToVolume }}
				</MkButton>
				<MkButton small rounded :disabled="!selectedChapterIds.length || batchBusy" @click="batchPublish">
					<i class="ti ti-eye"></i> {{ t.batchPublish }}
				</MkButton>
				<MkButton small rounded :disabled="!selectedChapterIds.length || batchBusy" @click="batchDraft">
					<i class="ti ti-eye-off"></i> {{ t.batchDraft }}
				</MkButton>
				<MkButton small rounded :disabled="!selectedChapterIds.length || batchBusy" @click="batchRename">
					<i class="ti ti-replace"></i> {{ t.batchRename }}
				</MkButton>
				<MkButton small danger rounded :disabled="!selectedChapterIds.length || batchBusy" @click="batchDelete">
					<i class="ti ti-trash"></i> {{ t.batchDelete }}
				</MkButton>
				<MkButton small rounded :disabled="!selectedChapterIds.length" @click="clearSelection">
					{{ t.clearSelection }}
				</MkButton>
			</div>
		</div>
	</template>
	<template v-if="book && isOwner" #tools>
		<MkButton v-if="chapters.length" small rounded :primary="selectionMode" @click="toggleSelectionMode">
			<i class="ti ti-list-check"></i> {{ selectionMode ? t.doneSelecting : t.manageChapters }}
		</MkButton>
		<MkButton v-if="chapters.length" small rounded :wait="exportBusy" @click="exportEpub">
			<i class="ti ti-download"></i> {{ t.exportEpub }}
		</MkButton>
		<MkButton small rounded :primary="!earliestPublished" type="routerLink" :to="bookPath(book.id) + '/chapters/new'">
			<i class="ti ti-plus"></i> {{ t.addChapter }}
		</MkButton>
	</template>
	<template #chapter="{ chapter }">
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
	</template>
</BookDetailView>
</template>

<script lang="ts" setup>
import { computed, onActivated, onBeforeUnmount, ref, watch } from 'vue';
import { miunoApi } from '@/utility/misskey-api.js';
import MkButton from '@/components/MkButton.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { useRouter } from '@/router.js';
import * as os from '@/os.js';
import NovelAuthor from './NovelAuthor.vue';
import BookDetailView from './BookDetailView.vue';
import {
	BOOK_PAGE_SIZE,
	batchBookChapters,
	bookPath,
	createBookVolume,
	deleteBook,
	deleteBookVolume,
	fetchBook,
	fetchBookChapters,
	fetchBookVolumes,
	fetchChapter,
	reorderBookChapters,
	reorderBookVolumes,
	updateBookVolume,
} from './books.js';
import type { BookChapter, BookChapterBatchInput, BookDetail, BookVolume } from './books.js';

const props = defineProps<{ bookId: string }>();
const router = useRouter();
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
const exportBusy = ref(false);
let exportController: AbortController | null = null;
const bookStatusBusy = ref(false);
const chapterStatusBusyId = ref<string | null>(null);
const order = ref<'newest' | 'oldest'>('newest');
const selectionMode = ref(false);
const selectedChapterIds = ref<string[]>([]);
const lastSelectedIndex = ref<number | null>(null);
const batchBusy = ref(false);
const filterSearch = ref('');
const filterStatus = ref<'all' | 'published' | 'draft'>('all');
const filterVolume = ref<string>('all');
const draggingVolumeId = ref<string | null>(null);
const volumeDropTargetId = ref<string | null>(null);
const volumeDropAfter = ref(false);

let bookController: AbortController | null = null;
let chapterController: AbortController | null = null;
let bookGeneration = 0;
let chapterGeneration = 0;
let chapterCursor: string | undefined;
let initialActivation = true;

const isOwner = computed(() => book.value != null && $i?.id === book.value.authorId);

const knownVolumeIds = computed(() => new Set(volumes.value.map(volume => volume.id)));
const hasActiveFilters = computed(() => filterSearch.value.trim() !== '' || filterStatus.value !== 'all' || filterVolume.value !== 'all');
const displayedChapters = computed(() => order.value === 'oldest' ? [...chapters.value].reverse() : chapters.value);
const filteredChapters = computed(() => {
	const query = filterSearch.value.trim().toLowerCase();
	return displayedChapters.value.filter(chapter => {
		if (query && !chapter.title.toLowerCase().includes(query)) return false;
		if (filterStatus.value === 'published' && chapter.draft) return false;
		if (filterStatus.value === 'draft' && !chapter.draft) return false;
		if (filterVolume.value === 'ungrouped') {
			if (chapter.volumeId != null && knownVolumeIds.value.has(chapter.volumeId)) return false;
		} else if (filterVolume.value !== 'all' && chapter.volumeId !== filterVolume.value) {
			return false;
		}
		return true;
	});
});
const displayedGroups = computed(() => {
	if (volumes.value.length === 0) {
		return [{ key: 'ungrouped', volumeId: null, volume: null, chapters: filteredChapters.value }];
	}
	const volumesById = new Map(volumes.value.map(volume => [volume.id, volume]));
	const groups: { key: string; volumeId: string | null; volume: BookVolume | null; chapters: BookChapter[] }[] = [];
	for (const chapter of filteredChapters.value) {
		const volumeId = chapter.volumeId != null && volumesById.has(chapter.volumeId) ? chapter.volumeId : null;
		let group = groups.at(-1);
		if (!group || group.volumeId !== volumeId) {
			group = {
				key: `${volumeId ?? 'ungrouped'}:${groups.length}`,
				volumeId,
				volume: volumeId ? volumesById.get(volumeId) ?? null : null,
				chapters: [],
			};
			groups.push(group);
		}
		group.chapters.push(chapter);
	}
	if (isOwner.value) {
		for (const volume of volumes.value) {
			if (!groups.some(group => group.volumeId === volume.id) && (!hasActiveFilters.value || filterVolume.value === volume.id)) {
				groups.push({ key: `empty:${volume.id}`, volumeId: volume.id, volume, chapters: [] });
			}
		}
		if (!groups.some(group => group.volumeId === null) && (!hasActiveFilters.value || filterVolume.value === 'ungrouped')) {
			groups.push({ key: 'empty:ungrouped', volumeId: null, volume: null, chapters: [] });
		}
		if (groups.length === 0) {
			groups.push({ key: 'empty:ungrouped', volumeId: null, volume: null, chapters: [] });
		}
	}
	return groups;
});
const visibleChapters = computed(() => displayedGroups.value.flatMap(group => group.chapters));
const selectedSet = computed(() => new Set(selectedChapterIds.value));
const allVisibleSelected = computed(() => visibleChapters.value.length > 0 && visibleChapters.value.every(chapter => selectedSet.value.has(chapter.id)));

function volumeAddPath(volumeId: string | null): string {
	return bookPath(props.bookId) + '/chapters/new' + (volumeId ? '?volumeId=' + encodeURIComponent(volumeId) : '');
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
	let cursor = chapterCursor;
	let more = false;

	try {
		for (;;) {
			const batch = await fetchBookChapters(props.bookId, cursor, current.signal);
			if (run !== chapterGeneration || current.signal.aborted) return;
			const known = new Set(chapters.value.map(chapter => chapter.id));
			chapters.value.push(...batch.filter(chapter => !known.has(chapter.id)));
			cursor = batch.at(-1)?.id ?? cursor;
			const pageFull = batch.length === BOOK_PAGE_SIZE;
			if (isOwner.value && pageFull) {
				more = true;
				continue;
			}
			more = !isOwner.value && pageFull;
			break;
		}
		chapterCursor = cursor;
		moreChapters.value = more;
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
	selectedChapterIds.value = [];
	lastSelectedIndex.value = null;
	chapterCursor = undefined;
	moreChapters.value = false;
	loadingChapters.value = false;
	failedChapters.value = false;
	void loadMoreChapters();
}

function reset(): void {
	exportController?.abort();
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
	const previousVolumes = volumes.value.map(item => ({ ...item }));
	const previousChapters = chapters.value.map(item => ({ ...item }));
	const affected = new Set(chapters.value.filter(chapter => chapter.volumeId === volume.id).map(chapter => chapter.id));
	volumeBusy.value = true;
	try {
		await deleteBookVolume(volume.id);
		volumes.value = volumes.value.filter(item => item.id !== volume.id).map((item, index) => ({ ...item, position: index + 1 }));
		const volumeRank = new Map(volumes.value.map((item, index) => [item.id, index]));
		const ascending = [...chapters.value]
			.sort((a, b) => a.position - b.position || a.id.localeCompare(b.id))
			.map(chapter => affected.has(chapter.id) ? { ...chapter, volumeId: null } : chapter);
		ascending.sort((a, b) => (volumeRank.get(a.volumeId ?? '') ?? volumes.value.length) - (volumeRank.get(b.volumeId ?? '') ?? volumes.value.length));
		chapters.value = ascending.map((chapter, index) => ({ ...chapter, position: index + 1 })).reverse();
		void loadBook();
	} catch {
		volumes.value = previousVolumes;
		chapters.value = previousChapters;
		os.alert({ type: 'error', text: t.volumeSaveError });
	} finally {
		volumeBusy.value = false;
	}
}

async function exportEpub(): Promise<void> {
	const current = book.value;
	if (!current || !isOwner.value || exportBusy.value) return;
	const controller = new AbortController();
	exportController = controller;
	exportBusy.value = true;
	try {
		const { canceled, result } = await os.form(t.exportEpub, {
			source: { type: 'boolean', label: t.attachMfm, default: false },
			drafts: { type: 'boolean', label: t.includeDraftChapters, default: false },
		});
		if (canceled || controller.signal.aborted) return;
		const { buildEpub } = await import('./epub.js');
		const output = await buildEpub(current, result, controller.signal);
		controller.signal.throwIfAborted();
		if (!output) {
			await os.alert({ type: 'info', text: t.epubEmpty });
			return;
		}
		const link = window.document.createElement('a');
		link.href = URL.createObjectURL(output.blob);
		link.download = current.title.replace(/[\\/:*?"<>|]/g, '_') + '.epub';
		link.click();
		window.setTimeout(() => URL.revokeObjectURL(link.href), 60000);
		if (output.missingImages) await os.alert({ type: 'warning', text: t.epubMissingImages });
	} catch {
		if (!controller.signal.aborted) await os.alert({ type: 'error', text: t.epubError });
	} finally {
		exportBusy.value = false;
		exportController = null;
	}
}

function toggleSelectionMode(): void {
	if (!isOwner.value) return;
	selectionMode.value = !selectionMode.value;
	if (!selectionMode.value) clearSelection();
}

function clearSelection(): void {
	selectedChapterIds.value = [];
	lastSelectedIndex.value = null;
}

function toggleChapter(id: string, shift: boolean): void {
	const visibleIds = visibleChapters.value.map(chapter => chapter.id);
	const index = visibleIds.indexOf(id);
	if (shift && lastSelectedIndex.value != null && index >= 0) {
		const start = Math.min(lastSelectedIndex.value, index);
		const end = Math.max(lastSelectedIndex.value, index);
		const next = new Set(selectedChapterIds.value);
		for (let i = start; i <= end; i++) next.add(visibleIds[i]);
		selectedChapterIds.value = [...next];
		return;
	}
	const next = new Set(selectedChapterIds.value);
	if (next.has(id)) next.delete(id);
	else next.add(id);
	selectedChapterIds.value = [...next];
	lastSelectedIndex.value = index;
}

function toggleSelectAll(): void {
	const visibleIds = visibleChapters.value.map(chapter => chapter.id);
	if (allVisibleSelected.value) {
		const visibleSet = new Set(visibleIds);
		selectedChapterIds.value = selectedChapterIds.value.filter(id => !visibleSet.has(id));
	} else {
		const next = new Set(selectedChapterIds.value);
		for (const id of visibleIds) next.add(id);
		selectedChapterIds.value = [...next];
	}
}

async function runBatch(input: Omit<BookChapterBatchInput, 'chapterIds'>): Promise<void> {
	if (batchBusy.value || selectedChapterIds.value.length === 0) return;
	const ids = [...selectedChapterIds.value];
	const selected = new Set(ids);
	const previous = chapters.value.map(chapter => ({ ...chapter }));
	let optimistic = chapters.value.map(chapter => {
		if (!selected.has(chapter.id)) return chapter;
		switch (input.operation) {
			case 'move':
				return { ...chapter, volumeId: input.volumeId ?? null };
			case 'publish':
				return { ...chapter, draft: false, updatedAt: new Date().toISOString() };
			case 'draft':
				return { ...chapter, draft: true, updatedAt: new Date().toISOString() };
			case 'rename':
				return { ...chapter, title: input.find ? chapter.title.split(input.find).join(input.replace ?? '') : chapter.title, updatedAt: new Date().toISOString() };
			default:
				return chapter;
		}
	});
	if (input.operation === 'delete') {
		optimistic = optimistic.filter(chapter => !selected.has(chapter.id));
	} else if (input.operation === 'move') {
		const volumeRank = new Map(volumes.value.map((volume, index) => [volume.id, index]));
		const rank = (volumeId: string | null | undefined): number => {
			if (volumeId != null && volumeRank.has(volumeId)) return volumeRank.get(volumeId)!;
			return volumes.value.length;
		};
		const ordered = optimistic.sort((a, b) => a.position - b.position || a.id.localeCompare(b.id));
		ordered.sort((a, b) => rank(a.volumeId) - rank(b.volumeId));
		optimistic = ordered.map((chapter, index) => ({ ...chapter, position: index + 1 })).reverse();
	}
	chapters.value = optimistic;
	batchBusy.value = true;
	try {
		const result = await batchBookChapters(props.bookId, {
			...input,
			chapterIds: ids,
		});
		if (input.operation === 'delete') {
			chapters.value = chapters.value.filter(chapter => !selected.has(chapter.id));
		} else {
			const updated = new Map(result.chapters.map(chapter => [chapter.id, chapter]));
			chapters.value = chapters.value.map(chapter => {
				const summary = updated.get(chapter.id);
				return summary ? { ...chapter, ...summary } : chapter;
			});
		}
		selectedChapterIds.value = [];
		lastSelectedIndex.value = null;
		void loadBook();
	} catch {
		chapters.value = previous;
		os.alert({ type: 'error', text: t.batchFailed });
	} finally {
		batchBusy.value = false;
	}
}

async function batchMove(): Promise<void> {
	const selected = await os.select({
		title: t.moveToVolume,
		items: [
			{ label: t.noVolume, value: '' },
			...volumes.value.map(volume => ({ label: volume.title, value: volume.id })),
		],
	});
	if (selected.canceled || selected.result == null) return;
	await runBatch({ operation: 'move', volumeId: selected.result === '' ? null : selected.result });
}

async function batchPublish(): Promise<void> {
	const empty = chapters.value.filter(chapter => selectedSet.value.has(chapter.id) && chapter.length === 0).length;
	if (empty > 0) {
		await os.alert({ type: 'warning', text: i18n.tsx._novels.batchPublishEmpty({ n: empty }) });
		return;
	}
	const { canceled } = await os.confirm({
		type: 'warning',
		text: i18n.tsx._novels.batchPublishConfirm({ n: selectedChapterIds.value.length }),
	});
	if (canceled) return;
	await runBatch({ operation: 'publish' });
}

async function batchDraft(): Promise<void> {
	const { canceled } = await os.confirm({
		type: 'warning',
		text: i18n.tsx._novels.batchDraftConfirm({ n: selectedChapterIds.value.length }),
	});
	if (canceled) return;
	await runBatch({ operation: 'draft' });
}

async function batchRename(): Promise<void> {
	const findInput = await os.inputText({
		title: t.batchRename,
		placeholder: t.renameFind,
		default: '',
		maxLength: 150,
	});
	const find = findInput.result ?? '';
	if (findInput.canceled || find === '') return;
	const replaceInput = await os.inputText({
		title: t.batchRename,
		placeholder: t.renameReplace,
		default: '',
		maxLength: 150,
	});
	if (replaceInput.canceled) return;
	await runBatch({ operation: 'rename', find, replace: replaceInput.result ?? '' });
}

async function batchDelete(): Promise<void> {
	const { canceled } = await os.confirm({
		type: 'warning',
		text: i18n.tsx._novels.batchDeleteConfirm({ n: selectedChapterIds.value.length }),
	});
	if (canceled) return;
	await runBatch({ operation: 'delete' });
}

function ascendingChapters(): BookChapter[] {
	return [...chapters.value].sort((a, b) => a.position - b.position || a.id.localeCompare(b.id));
}

async function commitChapterOrder(dragged: BookChapter, targetVolumeId: string | null, ordered: BookChapter[]): Promise<void> {
	if (batchBusy.value) return;
	const volumeChanged = (dragged.volumeId ?? null) !== targetVolumeId;
	const previous = chapters.value.map(chapter => ({ ...chapter }));
	chapters.value = ordered.map((chapter, index) => ({ ...chapter, position: index + 1 })).reverse();
	batchBusy.value = true;
	let volumeUpdated = false;
	try {
		if (volumeChanged) {
			await batchBookChapters(props.bookId, {
				operation: 'move',
				chapterIds: [dragged.id],
				volumeId: targetVolumeId,
			});
			volumeUpdated = true;
		}
		await reorderBookChapters(props.bookId, ordered.map((chapter, index) => ({ id: chapter.id, position: index + 1 })));
		void loadBook();
	} catch {
		chapters.value = previous;
		os.alert({ type: 'error', text: t.reorderFailed });
		if (volumeUpdated) refresh();
	} finally {
		batchBusy.value = false;
	}
}

async function moveChapter(chapterId: string, targetVolumeId: string | null): Promise<void> {
	const dragged = chapters.value.find(chapter => chapter.id === chapterId);
	if (!dragged) return;
	const ordered = ascendingChapters().filter(chapter => chapter.id !== chapterId);
	const volumeRank = new Map(volumes.value.map((volume, index) => [volume.id, index]));
	const rank = (volumeId: string | null | undefined): number => volumeId != null && volumeRank.has(volumeId) ? volumeRank.get(volumeId)! : volumes.value.length;
	const targetRank = rank(targetVolumeId);
	let insertAt = ordered.length;
	for (let i = 0; i < ordered.length; i++) {
		if (rank(ordered[i].volumeId) > targetRank) {
			insertAt = i;
			break;
		}
	}
	ordered.splice(insertAt, 0, { ...dragged, volumeId: targetVolumeId });
	await commitChapterOrder(dragged, targetVolumeId, ordered);
}

async function reorderChapter(draggedId: string, targetId: string, after: boolean, targetVolumeId: string | null): Promise<void> {
	const dragged = chapters.value.find(chapter => chapter.id === draggedId);
	if (!dragged || draggedId === targetId) return;
	const ordered = ascendingChapters().filter(chapter => chapter.id !== draggedId);
	const targetIndex = ordered.findIndex(chapter => chapter.id === targetId);
	if (targetIndex < 0) return;
	const insertAfterAscending = order.value === 'oldest' ? after : !after;
	const insertIndex = insertAfterAscending ? targetIndex + 1 : targetIndex;
	ordered.splice(insertIndex, 0, { ...dragged, volumeId: targetVolumeId });
	await commitChapterOrder(dragged, targetVolumeId, ordered);
}

function onVolumeDragStart(event: DragEvent, volume: BookVolume): void {
	if (volumeBusy.value) {
		event.preventDefault();
		return;
	}
	draggingVolumeId.value = volume.id;
	if (event.dataTransfer) {
		event.dataTransfer.effectAllowed = 'move';
		event.dataTransfer.setData('text/plain', volume.id);
	}
}

function resetVolumeDrag(): void {
	draggingVolumeId.value = null;
	volumeDropTargetId.value = null;
	volumeDropAfter.value = false;
}

function onVolumeDragOver(event: DragEvent, volume: BookVolume): void {
	if (volumeBusy.value || draggingVolumeId.value == null || draggingVolumeId.value === volume.id) return;
	event.preventDefault();
	const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
	volumeDropTargetId.value = volume.id;
	volumeDropAfter.value = event.clientY > rect.top + rect.height / 2;
	if (event.dataTransfer) event.dataTransfer.dropEffect = 'move';
}

async function onVolumeDrop(event: DragEvent, target: BookVolume): Promise<void> {
	const draggedId = draggingVolumeId.value ?? event.dataTransfer?.getData('text/plain') ?? null;
	const after = volumeDropTargetId.value === target.id ? volumeDropAfter.value : false;
	resetVolumeDrag();
	if (!draggedId || draggedId === target.id || volumeBusy.value) return;
	const ordered = volumes.value.filter(volume => volume.id !== draggedId);
	const dragged = volumes.value.find(volume => volume.id === draggedId);
	const targetIndex = ordered.findIndex(volume => volume.id === target.id);
	if (!dragged || targetIndex < 0) return;
	ordered.splice(after ? targetIndex + 1 : targetIndex, 0, dragged);
	await saveVolumeOrder(ordered);
}

async function moveVolume(volume: BookVolume, offset: number): Promise<void> {
	if (volumeBusy.value) return;
	const ordered = [...volumes.value];
	const index = ordered.findIndex(item => item.id === volume.id);
	const nextIndex = index + offset;
	if (index < 0 || nextIndex < 0 || nextIndex >= ordered.length) return;
	ordered.splice(index, 1);
	ordered.splice(nextIndex, 0, volume);
	await saveVolumeOrder(ordered);
}

async function saveVolumeOrder(ordered: BookVolume[]): Promise<void> {
	if (volumeBusy.value) return;
	const previousVolumes = volumes.value.map(volume => ({ ...volume }));
	const previousChapters = chapters.value.map(chapter => ({ ...chapter }));
	volumes.value = ordered.map((volume, index) => ({ ...volume, position: index + 1 }));
	const volumeRank = new Map(volumes.value.map((volume, index) => [volume.id, index]));
	const ascending = [...chapters.value].sort((a, b) => a.position - b.position || a.id.localeCompare(b.id));
	ascending.sort((a, b) => (volumeRank.get(a.volumeId ?? '') ?? volumes.value.length) - (volumeRank.get(b.volumeId ?? '') ?? volumes.value.length));
	chapters.value = ascending.map((chapter, index) => ({ ...chapter, position: index + 1 })).reverse();
	volumeBusy.value = true;
	try {
		await reorderBookVolumes(props.bookId, ordered.map((volume, index) => ({ id: volume.id, position: index + 1 })));
		void loadBook();
	} catch {
		volumes.value = previousVolumes;
		chapters.value = previousChapters;
		os.alert({ type: 'error', text: t.volumeOrderFailed });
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
	exportController?.abort();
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

.manage,
.latest {
	display: flex;
	align-items: center;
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

.latest {
	padding: 7px 4px;
	color: var(--MI_THEME-accent);
	font-size: 0.92em;
	gap: 3px;
}

.manageBar {
	display: flex;
	flex-direction: column;
	gap: 10px;
	padding: 14px 20px;
	border-bottom: 1px solid var(--MI_THEME-divider);
}

.filterRow,
.selectionRow {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 8px;
}

.selectionRow {
	position: fixed;
	left: 50%;
	bottom: max(16px, env(safe-area-inset-bottom));
	transform: translateX(-50%);
	z-index: 50;
	width: min(820px, calc(100vw - 24px));
	padding: 10px 12px;
	border: 1px solid var(--MI_THEME-divider);
	border-radius: 12px;
	background: var(--MI_THEME-panel);
	box-shadow: 0 8px 24px rgba(0, 0, 0, 0.18);
}

@media (pointer: coarse) {
	.volumeGrip {
		display: none;
	}
}

.filterInput,
.filterSelect {
	height: 34px;
	padding: 0 10px;
	border: 1px solid var(--MI_THEME-divider);
	border-radius: 8px;
	background: var(--MI_THEME-panel);
	color: inherit;
	font: inherit;
	font-size: 0.9em;
}

.filterInput {
	flex: 1;
	min-width: 160px;
}

.selectionCount {
	margin-right: auto;
	color: color-mix(in srgb, var(--MI_THEME-fg) 65%, transparent);
	font-size: 0.88em;
}

.volumeGrip {
	display: grid;
	place-items: center;
	flex: none;
	width: 24px;
	height: 32px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 50%, transparent);
	cursor: grab;

	&:active {
		cursor: grabbing;
	}
}

.volumeDragging {
	opacity: 0.45;
}

.volumeDropBefore {
	box-shadow: inset 0 2px 0 var(--MI_THEME-accent);
}

.volumeDropAfter {
	box-shadow: inset 0 -2px 0 var(--MI_THEME-accent);
}

.volumeAdd {
	display: grid;
	place-items: center;
	width: 32px;
	height: 32px;
	border-radius: 8px;
	color: var(--MI_THEME-accent);

	&:hover {
		background: var(--MI_THEME-panelHighlight);
	}
}

@container (max-width: 560px) {
	.manage {
		padding: 8px;

		span {
			display: none;
		}
	}
}
</style>
