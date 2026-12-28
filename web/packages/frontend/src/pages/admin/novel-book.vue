<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<template #leading>
		<MkA :class="$style.backLink" to="/admin/novels" :aria-label="t.adminTitle" :title="t.adminTitle">
			<i class="ti ti-chevron-left"></i>
		</MkA>
	</template>
	<div class="_spacer _gaps" style="--MI_SPACER-w: 900px;">
		<MkA class="_link" :to="'/admin/novels'">
			<i class="ti ti-chevron-left"></i> {{ t.adminBackToList }}
		</MkA>
		<MkLoading v-if="loading && book == null"/>
		<MkError v-else-if="failed && book == null" @retry="load"/>
		<template v-else-if="book">
			<section :class="$style.overview">
				<div :class="$style.coverWrap">
					<img v-if="showCover" :src="book.coverUrl ?? undefined" :class="$style.cover" alt="" @error="coverFailed = true"/>
					<div v-else :class="$style.coverPlaceholder"><i class="ti ti-book"></i></div>
				</div>
				<div :class="$style.details">
					<h1>{{ book.title }}</h1>
					<div :class="$style.meta">
						<MkA class="_link" :to="'/admin/user/' + book.authorId">@{{ book.username }}</MkA>
						<span v-if="book.draft" :class="$style.draftBadge">{{ i18n.ts.draft }}</span>
						<span v-if="book.authorSuspended" :class="$style.warnBadge">{{ t.adminSuspendedAuthor }}</span>
						<span v-if="book.authorDeleted" :class="$style.dangerBadge">{{ t.adminDeletedAuthor }}</span>
					</div>
					<div :class="$style.stats">
						<span>{{ t.adminChapterCount }} {{ book.chapterCount }}</span>
						<span>{{ t.adminPublishedCount }} {{ book.publishedCount }}</span>
						<span>{{ t.adminDraftCount }} {{ book.draftCount }}</span>
						<span>{{ t.adminTotalLength }} {{ book.totalLength.toLocaleString() }} {{ t.characters }}</span>
					</div>
					<small :class="$style.id">ID: {{ book.id }}</small>
				</div>
			</section>

			<section class="_panel" :class="$style.panel">
				<header :class="$style.panelHeader">
					<strong><i class="ti ti-edit"></i> {{ t.adminBookInfo }}</strong>
				</header>
				<div class="_gaps">
					<MkInput v-model="title" :disabled="saving" :max="150">
						<template #label>{{ t.bookTitle }}</template>
					</MkInput>
					<MkTextarea v-model="description" :disabled="saving" tall>
						<template #label>{{ t.description }}</template>
						<template #caption>{{ descriptionLength.toLocaleString() }} / 2,000 {{ t.characters }}</template>
					</MkTextarea>
					<MkSwitch v-model="draft" :disabled="saving">{{ t.adminDraft }}</MkSwitch>
					<MkInfo v-if="saved">{{ t.adminSaved }}</MkInfo>
					<div class="_buttons">
						<MkButton primary :disabled="invalid || saving" :wait="saving" @click="saveBook">
							<i class="ti ti-device-floppy"></i> {{ t.adminSaveBook }}
						</MkButton>
						<MkButton danger :disabled="saving || deleting" :wait="deleting" @click="deleteBook">
							<i class="ti ti-trash"></i> {{ t.adminDeleteBook }}
						</MkButton>
					</div>
				</div>
			</section>

			<section class="_panel" :class="$style.panel">
				<header :class="$style.panelHeader">
					<strong><i class="ti ti-folders"></i> {{ t.volumeManager }}</strong>
					<MkButton small primary :disabled="savingVolume" @click="createVolume">
						<i class="ti ti-plus"></i> {{ t.addVolume }}
					</MkButton>
				</header>
				<MkResult v-if="volumes.length === 0" type="empty" :text="t.volumeEmpty"/>
				<div v-else :class="$style.volumes">
					<div v-for="volume in volumes" :key="volume.id" :class="$style.volumeRow">
						<span :class="$style.volumeTitle">{{ volume.title }}</span>
						<small :class="$style.volumeCount">{{ t.chapterCount }}: {{ volume.chapterCount }}</small>
						<div :class="$style.volumeActions">
							<MkButton small :disabled="savingVolume" @click="renameVolume(volume)">{{ t.renameVolume }}</MkButton>
							<MkButton small danger :disabled="savingVolume" @click="deleteVolume(volume)">{{ t.deleteVolume }}</MkButton>
						</div>
					</div>
				</div>
			</section>

			<section class="_panel" :class="$style.panel">
				<header :class="$style.panelHeader">
					<strong><i class="ti ti-list"></i> {{ t.adminChapters }}</strong>
					<small>{{ i18n.tsx._novels.totalChapters({ n: book.chapterCount }) }}</small>
				</header>
				<MkLoading v-if="loadingChapters && chapters.length === 0"/>
				<MkError v-else-if="failedChapters && chapters.length === 0" @retry="loadChapters"/>
				<MkResult v-else-if="chapters.length === 0" type="empty" :text="t.adminChaptersEmpty"/>
				<div v-else :class="$style.chapters">
					<div v-for="chapter in chapters" :key="chapter.id" :class="$style.chapter">
						<MkA :to="chapterAdminPath(chapter.id)" :class="$style.chapterMain">
							<span :class="$style.chapterTitle">
								{{ chapter.title }}
								<small v-if="chapter.draft" :class="$style.draftBadge">{{ i18n.ts.draft }}</small>
							</span>
							<small :class="$style.chapterMeta"><i class="ti ti-folders"></i> {{ volumeName(chapter.volumeId) }}</small>
							<small v-if="chapter.series" :class="$style.chapterMeta">{{ t.series }}: {{ chapter.series }}</small>
							<small v-if="chapter.excerpt" :class="$style.excerpt">{{ chapter.excerpt }}</small>
							<small :class="$style.chapterMeta">{{ chapter.length.toLocaleString() }} {{ t.characters }}</small>
						</MkA>
						<MkButton small danger :disabled="deletingChapterId === chapter.id" :wait="deletingChapterId === chapter.id" @click="deleteChapter(chapter)">
							<i class="ti ti-trash"></i> {{ t.adminDeleteChapter }}
						</MkButton>
					</div>
					<MkLoading v-if="loadingChapters && chapters.length > 0"/>
					<MkError v-else-if="failedChapters && chapters.length > 0" @retry="loadMoreChapters"/>
					<MkButton v-else-if="moreChapters" primary @click="loadMoreChapters">
						<i class="ti ti-chevron-down"></i> {{ i18n.ts.loadMore }}
					</MkButton>
				</div>
			</section>
		</template>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import type { OperationOutputs } from '../../../../../../sdk/typescript/src/miuno.js';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkInput from '@/components/MkInput.vue';
import MkLoading from '@/components/global/MkLoading.vue';
import MkResult from '@/components/global/MkResult.vue';
import MkSwitch from '@/components/MkSwitch.vue';
import MkTextarea from '@/components/MkTextarea.vue';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { useRouter } from '@/router.js';
import * as os from '@/os.js';
import { miunoApi } from '@/utility/misskey-api.js';

type AdminBook = OperationOutputs['miuno/admin/novels/books/show'];
type AdminChapter = OperationOutputs['miuno/admin/novels/books/chapters'][number];
type AdminVolume = OperationOutputs['miuno/admin/novels/books/volumes'][number];

const PAGE_SIZE = 20;
const props = defineProps<{ bookId: string }>();
const router = useRouter();
const t = i18n.ts._novels;
const book = ref<AdminBook | null>(null);
const chapters = ref<AdminChapter[]>([]);
const volumes = ref<AdminVolume[]>([]);
const title = ref('');
const description = ref('');
const draft = ref(false);
const loading = ref(false);
const failed = ref(false);
const loadingChapters = ref(false);
const failedChapters = ref(false);
const moreChapters = ref(false);
const saving = ref(false);
const deleting = ref(false);
const deletingChapterId = ref<string | null>(null);
const savingVolume = ref(false);
const saved = ref(false);
const coverFailed = ref(false);

let bookController: AbortController | null = null;
let chapterController: AbortController | null = null;
let bookGeneration = 0;
let chapterGeneration = 0;
let chapterCursor: string | undefined;

const titleLength = computed(() => Array.from(title.value).length);
const descriptionLength = computed(() => Array.from(description.value).length);
const invalid = computed(() => !title.value.trim() || titleLength.value > 150 || descriptionLength.value > 2000);
const showCover = computed(() => !coverFailed.value && Boolean(book.value?.coverUrl));

function chapterAdminPath(chapterId: string): string {
	return `/admin/novels/chapters/${encodeURIComponent(chapterId)}`;
}

function volumeName(volumeId: string | null): string {
	if (volumeId == null) return t.noVolume;
	return volumes.value.find(volume => volume.id === volumeId)?.title ?? t.noVolume;
}

async function loadBook(updateForm = true): Promise<void> {
	const run = ++bookGeneration;
	bookController?.abort();
	const current = new AbortController();
	bookController = current;
	loading.value = true;
	failed.value = false;
	coverFailed.value = false;
	try {
		const loaded = await miunoApi('miuno/admin/novels/books/show', { bookId: props.bookId }, undefined, current.signal);
		if (run !== bookGeneration || current.signal.aborted) return;
		book.value = loaded;
		if (updateForm) {
			title.value = loaded.title;
			description.value = loaded.description;
			draft.value = loaded.draft;
			saved.value = false;
		}
	} catch {
		if (run === bookGeneration && !current.signal.aborted) failed.value = true;
	} finally {
		if (run === bookGeneration) loading.value = false;
	}
}

async function loadVolumes(): Promise<void> {
	try {
		volumes.value = await miunoApi('miuno/admin/novels/books/volumes', { bookId: props.bookId });
	} catch {
		volumes.value = [];
	}
}

async function loadChapters(): Promise<void> {
	const run = ++chapterGeneration;
	chapterController?.abort();
	chapterController = null;
	chapters.value = [];
	moreChapters.value = false;
	chapterCursor = undefined;
	await fetchChapterBatch(run, false);
}

async function fetchChapterBatch(run: number, append: boolean): Promise<void> {
	const current = new AbortController();
	chapterController = current;
	loadingChapters.value = true;
	failedChapters.value = false;
	try {
		const batch = await miunoApi('miuno/admin/novels/books/chapters', {
			bookId: props.bookId,
			untilId: append ? chapterCursor : undefined,
		}, undefined, current.signal);
		if (run !== chapterGeneration || current.signal.aborted) return;
		const known = new Set(chapters.value.map(chapter => chapter.id));
		chapters.value.push(...batch.filter(chapter => !known.has(chapter.id)));
		chapterCursor = batch.at(-1)?.id;
		moreChapters.value = batch.length === PAGE_SIZE;
	} catch {
		if (run === chapterGeneration && !current.signal.aborted) failedChapters.value = true;
	} finally {
		if (run === chapterGeneration) loadingChapters.value = false;
	}
}

async function loadMoreChapters(): Promise<void> {
	if (loadingChapters.value) return;
	await fetchChapterBatch(chapterGeneration, true);
}

function load(): void {
	void loadBook(true);
	void loadVolumes();
	void loadChapters();
}

async function saveBook(): Promise<void> {
	if (invalid.value || saving.value || book.value == null) return;
	saving.value = true;
	saved.value = false;
	try {
		await miunoApi('miuno/admin/novels/books/update', {
			bookId: book.value.id,
			title: title.value,
			description: description.value,
			draft: draft.value,
		});
		await loadBook(false);
		saved.value = true;
	} catch {
		os.alert({ type: 'error', text: t.adminSaveError });
	} finally {
		saving.value = false;
	}
}

async function deleteBook(): Promise<void> {
	if (book.value == null || deleting.value) return;
	const { canceled } = await os.confirm({
		type: 'warning',
		text: i18n.tsx._novels.adminDeleteBookConfirm({ title: book.value.title }),
	});
	if (canceled) return;
	deleting.value = true;
	try {
		await miunoApi('miuno/admin/novels/books/delete', { bookId: book.value.id });
		router.push('/admin/novels');
	} catch {
		os.alert({ type: 'error', text: t.adminDeleteError });
	} finally {
		deleting.value = false;
	}
}

async function createVolume(): Promise<void> {
	if (savingVolume.value) return;
	const { canceled, result } = await os.inputText({
		title: t.addVolume,
		placeholder: t.volumeNamePlaceholder,
		maxLength: 150,
	});
	const value = result?.trim();
	if (canceled || !value) return;
	savingVolume.value = true;
	try {
		await miunoApi('miuno/admin/novels/volumes/create', { bookId: props.bookId, title: value });
		await loadVolumes();
	} catch {
		os.alert({ type: 'error', text: t.volumeSaveError });
	} finally {
		savingVolume.value = false;
	}
}

async function renameVolume(volume: AdminVolume): Promise<void> {
	if (savingVolume.value) return;
	const { canceled, result } = await os.inputText({
		title: t.renameVolume,
		placeholder: t.volumeNamePlaceholder,
		default: volume.title,
		maxLength: 150,
	});
	const value = result?.trim();
	if (canceled || !value || value === volume.title) return;
	savingVolume.value = true;
	try {
		await miunoApi('miuno/admin/novels/volumes/update', { volumeId: volume.id, title: value });
		await loadVolumes();
	} catch {
		os.alert({ type: 'error', text: t.volumeSaveError });
	} finally {
		savingVolume.value = false;
	}
}

async function deleteVolume(volume: AdminVolume): Promise<void> {
	if (savingVolume.value) return;
	const { canceled } = await os.confirm({
		type: 'warning',
		text: i18n.tsx._novels.deleteVolumeConfirm({ title: volume.title }),
	});
	if (canceled) return;
	savingVolume.value = true;
	try {
		await miunoApi('miuno/admin/novels/volumes/delete', { volumeId: volume.id });
		await Promise.all([loadVolumes(), loadChapters()]);
	} catch {
		os.alert({ type: 'error', text: t.volumeSaveError });
	} finally {
		savingVolume.value = false;
	}
}

async function deleteChapter(chapter: AdminChapter): Promise<void> {
	if (deletingChapterId.value != null) return;
	const { canceled } = await os.confirm({
		type: 'warning',
		text: i18n.tsx._novels.adminDeleteChapterConfirm({ title: chapter.title }),
	});
	if (canceled) return;
	deletingChapterId.value = chapter.id;
	try {
		await miunoApi('miuno/admin/novels/chapters/delete', { chapterId: chapter.id });
		chapters.value = chapters.value.filter(item => item.id !== chapter.id);
		await loadBook(false);
	} catch {
		os.alert({ type: 'error', text: t.adminDeleteError });
	} finally {
		deletingChapterId.value = null;
	}
}

watch(() => props.bookId, load, { immediate: true });

onBeforeUnmount(() => {
	bookGeneration++;
	chapterGeneration++;
	bookController?.abort();
	chapterController?.abort();
});

definePage(() => ({
	title: book.value?.title ?? t.adminBookDetail,
	icon: 'ti ti-book',
}));
</script>

<style lang="scss" module>
.backLink {
	display: inline-flex;
	align-items: center;
	justify-content: center;
	width: 32px;
	height: 32px;
	color: inherit;
	font-size: 1.1em;
}

.overview {
	display: flex;
	align-items: flex-start;
	gap: 16px;
	padding: 14px;
	border-radius: 12px;
	background: color-mix(in srgb, var(--MI_THEME-fg) 3%, transparent);
	box-shadow: inset 0 0 0 1px var(--MI_THEME-divider);
}

.coverWrap {
	display: flex;
	flex: none;
	align-items: center;
	justify-content: center;
	width: 104px;
	aspect-ratio: 2 / 3;
	overflow: hidden;
	border-radius: 5px;
	background: color-mix(in srgb, var(--MI_THEME-fg) 6%, var(--MI_THEME-panel));
	box-shadow: 0 0 0 1px var(--MI_THEME-divider);
}

.cover {
	display: block;
	width: 100%;
	height: 100%;
	object-fit: cover;
}

.coverPlaceholder {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.35);
	font-size: 1.8rem;
}

.details {
	display: flex;
	flex: 1;
	flex-direction: column;
	gap: 6px;
	min-width: 0;
}

.details h1 {
	margin: 0;
	font-size: 1.35em;
}

.meta,
.stats {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 4px 12px;
}

.stats {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.7);
	font-size: 0.9em;
}

.id {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.55);
	font-family: monospace;
	font-size: 0.8em;
	overflow-wrap: anywhere;
}

.panel {
	padding: 14px;
}

.panelHeader {
	display: flex;
	flex-wrap: wrap;
	align-items: baseline;
	justify-content: space-between;
	gap: 8px;
	margin-bottom: 12px;
}

.panelHeader small {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.6);
}

.volumes {
	display: flex;
	flex-direction: column;
	gap: 8px;
}

.volumeRow {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 8px 12px;
	padding: 10px 12px;
	border-radius: 8px;
	box-shadow: inset 0 0 0 1px var(--MI_THEME-divider);
}

.volumeTitle {
	font-weight: 600;
}

.volumeCount {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.6);
}

.volumeActions {
	display: flex;
	gap: 6px;
	margin-left: auto;
}

.chapters {
	display: flex;
	flex-direction: column;
	gap: 8px;
}

.chapter {
	display: flex;
	align-items: center;
	gap: 10px;
	padding: 10px 12px;
	border-radius: 8px;
	box-shadow: inset 0 0 0 1px var(--MI_THEME-divider);
}

.chapterMain {
	display: flex;
	flex: 1;
	flex-direction: column;
	gap: 2px;
	min-width: 0;
	color: inherit;
	text-decoration: none;
}

.chapterTitle {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 6px;
	font-weight: 600;
}

.chapterMeta,
.excerpt {
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.65);
	font-size: 0.85em;
}

.excerpt {
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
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

@media (max-width: 600px) {
	.overview {
		flex-direction: column;
	}

	.coverWrap {
		width: 88px;
	}

	.chapter {
		align-items: stretch;
		flex-direction: column;
	}
}
</style>
