<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<section class="_gaps">
	<header class="_panel" :class="$style.header">
		<div :class="$style.heading">
			<h2><i class="ti ti-cloud"></i> {{ t.driveShelf }}</h2>
			<p v-if="folderId && folderName">{{ folderName }}</p>
			<p v-else>{{ t.driveShelfDescription }}</p>
			<p v-if="$i">{{ t.driveShelfSyncHint }}</p>
		</div>
		<MkButton :primary="!folderId" :wait="pickingFolder" @click="chooseFolder">
			<i class="ti ti-folder"></i> {{ folderId ? t.driveChangeFolder : t.driveChooseFolder }}
		</MkButton>
	</header>

	<template v-if="folderId">
		<MkLoading v-if="loading && files.length === 0"/>
		<MkError v-else-if="failed && files.length === 0 && !more" @retry="reload"/>
		<template v-else>
			<MkInfo v-if="failed" warn>
				<div :class="$style.errorRow">
					<span>{{ t.loadError }}</span>
					<MkButton small @click="loadMore">{{ i18n.ts.retry }}</MkButton>
				</div>
			</MkInfo>
			<MkInfo v-if="editsFailed" warn>
				<div :class="$style.errorRow">
					<span>{{ t.loadError }}</span>
					<MkButton small @click="loadEdits">{{ i18n.ts.retry }}</MkButton>
				</div>
			</MkInfo>
			<NovelShelfGrid v-if="ebookFiles.length && $i">
				<DriveBookCard
					v-for="file in ebookFiles"
					:key="file.id"
					:file="file"
					:edits="edits?.[file.id]"
					:inspect="inspect"
					:progressRevision="progressRevision"
					@inspected="remember(file.id, $event)"
				/>
			</NovelShelfGrid>
			<MkResult v-else-if="!loading && !more && !(query && (editsFailed || !edits))" type="empty" :text="query ? t.discoverNoResults : t.driveFolderEmpty"/>
			<MkLoading v-if="loadingMore || (query && ((more && !failed) || (!edits && !editsFailed)))"/>
			<MkButton v-else-if="more && !query" primary :class="$style.more" @click="loadMore">
				<i class="ti ti-chevron-down"></i> {{ i18n.ts.loadMore }}
			</MkButton>
		</template>
	</template>
	<MkResult v-else type="empty" :text="t.driveNoFolder"/>
</section>
</template>

<script lang="ts" setup>
import { computed, onActivated, onBeforeUnmount, ref } from 'vue';
import * as Misskey from 'misskey-js';
import { misskeyApi } from '@/utility/misskey-api.js';
import { selectDriveFolder } from '@/utility/drive.js';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkResult from '@/components/global/MkResult.vue';
import MkInfo from '@/components/MkInfo.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import NovelShelfGrid from './NovelShelfGrid.vue';
import DriveBookCard from './DriveBookCard.vue';
import { matchesShelf, useShelfSearchPages } from './shelfSearch.js';
import { cachedDriveBooks, fetchDriveBookEdits, inspectDriveBook } from './driveBookInfo.js';
import type { DriveBookEdits } from './driveBookInfo.js';
import { clearDriveFolder, readLocalDriveFolder, removeLocalDriveFolder, saveDriveFolder, syncAllDriveState } from './driveSync.js';
import { isSupportedEbookFile } from './localBooks.js';

const props = defineProps<{ query: string }>();
const PAGE_SIZE = 100;

const t = i18n.ts._novels;
const folderId = ref<string | null>(null);
const folderName = ref('');
const files = ref<Misskey.entities.DriveFile[]>([]);
const loading = ref(false);
const loadingMore = ref(false);
const failed = ref(false);
const more = ref(false);
const pickingFolder = ref(false);
const progressRevision = ref(0);

let generation = 0;
let syncRequest = 0;
let cursor: string | undefined;
type BookFields = { title: string; author: string | null; description: string };
const metadata = ref(new Map<string, BookFields>());

function remember(id: string, { title, author, description }: BookFields): void {
	metadata.value.set(id, { title, author, description });
}

const ebookFiles = computed(() => {
	if (!props.query) return files.value;
	return files.value.filter(file => {
		const original = metadata.value.get(file.id);
		const custom = edits.value?.[file.id];
		return matchesShelf(props.query, file.name, custom?.title ?? original?.title, custom?.author ?? original?.author, custom?.description ?? original?.description);
	});
});

const edits = ref<Record<string, DriveBookEdits> | null>(null);
const editsFailed = ref(false);
let editsRequest = 0;
const lifetime = new AbortController();

async function loadEdits(): Promise<void> {
	const request = ++editsRequest;
	editsFailed.value = false;
	try {
		const result = await fetchDriveBookEdits(lifetime.signal);
		if (request === editsRequest) edits.value = result;
	} catch {
		if (request === editsRequest && !lifetime.signal.aborted) editsFailed.value = true;
	}
}

// Inspect visible files one at a time to avoid downloading a whole folder at once.
let queue = Promise.resolve();

function inspect(file: Misskey.entities.DriveFile, signal: AbortSignal) {
	const accountId = $i?.id;
	if (!accountId) return Promise.reject(new Error('No active account.'));
	const task = queue.then(() => {
		signal.throwIfAborted();
		return inspectDriveBook(file, accountId, signal);
	});
	queue = task.then(() => undefined, () => undefined);
	return task;
}

async function fetchFiles(reset: boolean): Promise<void> {
	if (folderId.value == null) return;
	if (reset) {
		generation++;
		files.value = [];
		metadata.value.clear();
		cursor = undefined;
		more.value = false;
		loadingMore.value = false;
		loading.value = true;
		failed.value = false;
	} else {
		if (loadingMore.value || !more.value) return;
		loadingMore.value = true;
		failed.value = false;
	}
	const run = generation;
	const targetFolderId = folderId.value;
	try {
		const batch = await misskeyApi('drive/files', {
			folderId: targetFolderId,
			limit: PAGE_SIZE,
			untilId: reset ? undefined : cursor,
		}, undefined, lifetime.signal);
		if (run !== generation) return;
		const known = new Set(files.value.map(file => file.id));
		const added = batch.filter(file => isSupportedEbookFile(file) && !known.has(file.id));
		if ($i && added.length) {
			const cached = await cachedDriveBooks(added, $i.id);
			if (run !== generation) return;
			cached.forEach((info, index) => {
				if (info) remember(added[index].id, info);
			});
		}
		files.value.push(...added);
		const next = batch.at(-1)?.id;
		more.value = batch.length === PAGE_SIZE && next != null && next !== cursor;
		cursor = next;
	} catch {
		if (run === generation) failed.value = true;
	} finally {
		if (run === generation) {
			loading.value = false;
			loadingMore.value = false;
		}
	}
}

function loadMore(): void {
	void fetchFiles(false);
}

useShelfSearchPages(() => !!props.query && more.value && !loading.value && !loadingMore.value && !failed.value, loadMore);

function reload(): void {
	void fetchFiles(true);
}

async function loadFolder(id: string): Promise<void> {
	const run = ++generation;
	folderId.value = id;
	files.value = [];
	folderName.value = '';
	loading.value = true;
	failed.value = false;
	more.value = false;
	try {
		const folder = await misskeyApi('drive/folders/show', { folderId: id }, undefined, lifetime.signal);
		if (run !== generation) return;
		folderName.value = folder.name;
	} catch (error) {
		if (run !== generation) return;
		folderId.value = null;
		loading.value = false;
		const accountId = $i?.id;
		if (accountId) {
			if (typeof error === 'object' && error != null && (error as { code?: unknown }).code === 'NO_SUCH_FOLDER') {
				clearDriveFolder(accountId);
			} else {
				removeLocalDriveFolder(accountId);
			}
		}
		return;
	}
	await fetchFiles(true);
}

async function chooseFolder(): Promise<void> {
	if (pickingFolder.value) return;
	pickingFolder.value = true;
	try {
		const { canceled, folders } = await selectDriveFolder(folderId.value);
		if (canceled || lifetime.signal.aborted) return;
		const selected = folders.filter((folder): folder is Misskey.entities.DriveFolder => folder != null).at(-1);
		if (selected == null) return;
		const accountId = $i?.id;
		if (accountId) saveDriveFolder(accountId, selected.id);
		await loadFolder(selected.id);
	} finally {
		pickingFolder.value = false;
	}
}

function loadStoredFolder(): void {
	const accountId = $i?.id;
	if (!accountId) {
		folderId.value = null;
		return;
	}
	const stored = readLocalDriveFolder(accountId);
	if (stored?.folderId) {
		void loadFolder(stored.folderId);
	} else {
		folderId.value = null;
		files.value = [];
	}
}

async function syncDriveState(): Promise<void> {
	const accountId = $i?.id;
	if (!accountId) return;
	const request = ++syncRequest;
	try {
		const result = await syncAllDriveState(accountId, lifetime.signal);
		if (!result.ok || request !== syncRequest || lifetime.signal.aborted || $i?.id !== accountId) return;
		if (result.progressChanged) progressRevision.value++;
		const local = readLocalDriveFolder(accountId);
		if (local && (!result.folder || local.updatedAt > result.folder.updatedAt)) return;
		const target = result.folder?.folderId ?? null;
		if (target === folderId.value) return;
		if (target) {
			await loadFolder(target);
		} else {
			generation++;
			folderId.value = null;
			folderName.value = '';
			files.value = [];
			loading.value = false;
			failed.value = false;
			more.value = false;
		}
	} catch {
		// Keep the local selection while cloud sync is unavailable.
	}
}

loadStoredFolder();
void loadEdits();
void syncDriveState();
let initialActivation = true;
onActivated(() => {
	if (!initialActivation) {
		void loadEdits();
		void syncDriveState();
	}
	initialActivation = false;
});

onBeforeUnmount(() => {
	generation++;
	lifetime.abort();
});
</script>

<style lang="scss" module>
.more {
	margin: 0 auto;
}

.header {
	padding: 16px;
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
	min-width: 0;

	h2 {
		display: flex;
		align-items: center;
		gap: 6px;
		margin: 0;
		font-size: 1.05em;
		line-height: 1.4;
	}

	p {
		margin: 2px 0 0;
		color: color-mix(in srgb, var(--MI_THEME-fg) 62%, transparent);
		font-size: 0.82em;
		overflow-wrap: anywhere;
	}
}

.heading {
	min-width: 0;
}

.errorRow {
	margin: 0;
	color: color-mix(in srgb, var(--MI_THEME-fg) 62%, transparent);
	font-size: 0.86em;

	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 8px;
	text-align: left;
}
</style>
