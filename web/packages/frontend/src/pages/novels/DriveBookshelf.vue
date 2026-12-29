<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<section :class="$style.shelf">
	<header :class="$style.header">
		<div :class="$style.heading">
			<h2><i class="ti ti-cloud"></i> {{ t.driveShelf }}</h2>
			<p v-if="folderId && folderName">{{ folderName }}</p>
			<p v-else>{{ t.driveShelfDescription }}</p>
		</div>
		<MkButton
			v-if="folderId"
			:wait="pickingFolder"
			@click="chooseFolder"
		>
			<i class="ti ti-folder"></i> {{ t.driveChangeFolder }}
		</MkButton>
		<MkButton
			v-else
			primary
			:wait="pickingFolder"
			@click="chooseFolder"
		>
			<i class="ti ti-folder"></i> {{ t.driveChooseFolder }}
		</MkButton>
	</header>

	<template v-if="folderId">
		<MkLoading v-if="loading && files.length === 0"/>
		<MkError v-else-if="failed && files.length === 0" @retry="reload"/>
		<template v-else>
			<MkInfo v-if="failed && files.length" warn>
				<div :class="$style.errorRow">
					<span>{{ t.loadError }}</span>
					<MkButton small @click="loadMore">{{ i18n.ts.retry }}</MkButton>
				</div>
			</MkInfo>
			<div v-if="ebookFiles.length" :class="$style.files">
				<MkA
					v-for="file in ebookFiles"
					:key="file.id"
					:to="'/novels/drive/' + file.id"
					class="_panel"
					:class="$style.file"
				>
					<span :class="$style.fileIcon"><i class="ti ti-book"></i></span>
					<span :class="$style.fileBody">
						<strong :title="file.name">{{ file.name }}</strong>
						<small>{{ ebookExtensionLabel(file.name) }} · {{ formatFileSize(file.size) }}</small>
					</span>
					<i class="ti ti-chevron-right" :class="$style.fileChevron"></i>
				</MkA>
			</div>
			<p v-else-if="!loading" :class="$style.empty">{{ t.driveFolderEmpty }}</p>
			<MkLoading v-if="loading && files.length"/>
			<MkButton v-else-if="more" full @click="loadMore">
				<i class="ti ti-chevron-down"></i> {{ i18n.ts.loadMore }}
			</MkButton>
		</template>
	</template>
	<p v-else :class="$style.empty">{{ t.driveNoFolder }}</p>
</section>
</template>

<script lang="ts" setup>
import { computed, ref, watch } from 'vue';
import * as Misskey from 'misskey-js';
import { misskeyApi } from '@/utility/misskey-api.js';
import { selectDriveFolder } from '@/utility/drive.js';
import MkButton from '@/components/MkButton.vue';
import MkError from '@/components/global/MkError.vue';
import MkInfo from '@/components/MkInfo.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { ebookExtensionOf, isSupportedEbookFile } from './localBooks.js';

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

let generation = 0;
let cursor: string | undefined;

const storageKey = computed(() => $i?.id ? `miux:novels:drive-folder:${$i.id}` : null);
const ebookFiles = computed(() => files.value.filter(file => isSupportedEbookFile(file)));

function formatFileSize(size: number): string {
	if (size < 1024) return `${size} B`;
	if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
	return `${(size / 1024 / 1024).toFixed(1)} MB`;
}

function ebookExtensionLabel(name: string): string {
	const extension = ebookExtensionOf(name);
	return extension === '' ? 'BOOK' : extension.toUpperCase();
}

async function fetchFiles(reset: boolean): Promise<void> {
	if (folderId.value == null) return;
	if (reset) {
		generation++;
		files.value = [];
		cursor = undefined;
		more.value = false;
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
		});
		if (run !== generation) return;
		const known = new Set(files.value.map(file => file.id));
		files.value.push(...batch.filter(file => !known.has(file.id)));
		cursor = batch.at(-1)?.id;
		more.value = batch.length === PAGE_SIZE && cursor != null;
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
		const folder = await misskeyApi('drive/folders/show', { folderId: id });
		if (run !== generation) return;
		folderName.value = folder.name;
	} catch {
		if (run !== generation) return;
		folderId.value = null;
		loading.value = false;
		if (storageKey.value != null) localStorage.removeItem(storageKey.value);
		return;
	}
	await fetchFiles(true);
}

async function chooseFolder(): Promise<void> {
	if (pickingFolder.value) return;
	pickingFolder.value = true;
	try {
		const { canceled, folders } = await selectDriveFolder(folderId.value);
		if (canceled) return;
		const selected = folders.filter((folder): folder is Misskey.entities.DriveFolder => folder != null).at(-1);
		if (selected == null) return;
		if (storageKey.value != null) localStorage.setItem(storageKey.value, selected.id);
		await loadFolder(selected.id);
	} finally {
		pickingFolder.value = false;
	}
}

function loadStoredFolder(): void {
	const key = storageKey.value;
	if (key == null) {
		folderId.value = null;
		return;
	}
	const stored = localStorage.getItem(key);
	if (stored != null && stored !== '') {
		void loadFolder(stored);
	} else {
		folderId.value = null;
		files.value = [];
	}
}

watch(() => $i?.id, loadStoredFolder, { immediate: true });
</script>

<style lang="scss" module>
.shelf {
	display: grid;
	gap: 12px;
	min-width: 0;
	padding: 14px;
	border-radius: var(--MI-radius);
	background: var(--MI_THEME-panel);
}

.header {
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

.files {
	display: grid;
	gap: 8px;
}

.file {
	display: flex;
	align-items: center;
	gap: 12px;
	min-width: 0;
	padding: 10px 12px;
	border-radius: var(--MI-radius);
	color: inherit;

	&:hover {
		background: var(--MI_THEME-panelHighlight);
		text-decoration: none;
	}
}

.fileIcon {
	display: grid;
	flex: none;
	place-items: center;
	width: 36px;
	height: 44px;
	border-radius: 6px;
	background: var(--MI-softAccentBg);
	color: var(--MI_THEME-accent);
	font-size: 1.1em;
}

.fileBody {
	display: grid;
	flex: 1;
	gap: 2px;
	min-width: 0;

	strong {
		overflow: hidden;
		font-size: 0.95em;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	small {
		color: color-mix(in srgb, var(--MI_THEME-fg) 56%, transparent);
		font-size: 0.76em;
	}
}

.fileChevron {
	flex: none;
	opacity: 0.45;
}

.empty,
.errorRow {
	margin: 0;
	color: color-mix(in srgb, var(--MI_THEME-fg) 62%, transparent);
	font-size: 0.86em;
	text-align: center;
}

.errorRow {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 8px;
	text-align: left;
}
</style>
