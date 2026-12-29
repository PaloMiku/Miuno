<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<BookDetailView
	:key="fileId"
	v-model:order="order"
	:book="details?.book ?? null"
	back="/novels?tab=shelf&shelf=drive"
	:backLabel="t.driveShelf"
	:loading="loading"
	:failed="failed"
	showActions
	:displayedGroups="displayedGroups"
	:grouped="!!details?.groups.some(group => group.volume)"
	:hasChapters="!!details?.groups.length"
	:chapterPath="id => driveReadPath(fileId, id)"
	@retry="load"
>
	<template v-if="details" #meta>
		<span v-if="details.book.username"><i class="ti ti-user"></i> {{ details.book.username }}</span>
		<span>{{ i18n.tsx._novels.totalChapters({ n: details.book.chapterCount }) }}</span>
		<span>{{ details.length.toLocaleString() }} {{ t.characters }}</span>
		<span>{{ details.format }} · {{ details.size }}</span>
		<span v-if="progress">{{ t.lastRead }} · {{ progress.title }} · {{ Math.round(progress.position / 100) }}%</span>
	</template>
	<template v-if="details" #actions>
		<MkButton v-if="progress" rounded primary type="routerLink" :to="driveReadPath(fileId)">
			<i class="ti ti-player-play"></i> {{ t.continueReading }}
		</MkButton>
		<MkButton rounded :primary="!progress" type="routerLink" :to="driveReadPath(fileId, details.firstId)">
			<i class="ti ti-book"></i> {{ t.readFromStart }}
		</MkButton>
		<MkButton rounded :disabled="editing" @click="editing = true">
			<i class="ti ti-pencil"></i> {{ i18n.ts.edit }}
		</MkButton>
	</template>
	<template #afterOverview>
		<DriveBookEditor
			v-if="details && editing"
			:book="details.book"
			:original="details.original"
			:embeddedUrl="embeddedUrl"
			:edits="details.source.edits"
			@close="editing = false"
			@saved="load"
		/>
	</template>
</BookDetailView>
</template>

<script lang="ts" setup>
import { computed, onActivated, onBeforeUnmount, ref, shallowRef, watch } from 'vue';
import DriveBookEditor from './DriveBookEditor.vue';
import BookDetailView from './BookDetailView.vue';
import { driveCoverUrl, driveFileSize, inspectDriveBook } from './driveBookInfo.js';
import { driveReadPath, loadDriveReader } from './driveReader.js';
import { ebookExtensionOf, groupLocalChapters } from './localBooks.js';
import MkButton from '@/components/MkButton.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';

const props = defineProps<{ fileId: string }>();
const t = i18n.ts._novels;
const details = shallowRef<Awaited<ReturnType<typeof loadDetails>>>();
const progress = computed(() => {
	const source = details.value?.source;
	const saved = source?.restore();
	return source && saved ? { title: source.book.chapters[saved.index].title, position: saved.position } : null;
});
const editing = ref(false);
const loading = ref(false);
const failed = ref(false);
const order = ref<'newest' | 'oldest'>('oldest');
const displayedGroups = computed(() => {
	const groups = details.value?.groups ?? [];
	if (order.value === 'oldest') return groups;
	return [...groups].reverse().map(group => ({ ...group, chapters: [...group.chapters].reverse() }));
});

let initialActivation = true;
let controller: AbortController | undefined;
let embeddedUrl: string | undefined;

async function loadDetails(fileId: string, accountId: string, signal: AbortSignal) {
	const source = await loadDriveReader(fileId, accountId, signal);
	const { file, edits, book } = source;
	const [info, customUrl] = await Promise.all([
		inspectDriveBook(file, accountId, signal, source.data.downloaded).catch(() => null),
		edits.coverId ? driveCoverUrl(edits.coverId, signal) : null,
	]);
	signal.throwIfAborted();
	let length = 0;
	const groups = groupLocalChapters(book.chapters, chapter => {
		let count = 0;
		let excerpt = '';
		for (const paragraph of chapter.paragraphs) {
			for (const character of paragraph) {
				count++;
				if (count <= 100) excerpt += character;
			}
		}
		length += count;
		return { id: chapter.id, title: chapter.title, length: count, excerpt: count > 100 ? excerpt + '…' : excerpt };
	});
	if (info?.cover) embeddedUrl = URL.createObjectURL(info.cover);
	return {
		source,
		original: {
			title: source.data.book.title,
			author: source.data.book.author ?? '',
			description: info?.description ?? '',
		},
		book: {
			id: file.id,
			title: book.title,
			username: book.author ?? '',
			coverUrl: edits.coverId === undefined ? embeddedUrl ?? null : customUrl,
			description: edits.description ?? info?.description ?? '',
			chapterCount: book.chapters.length,
		},
		length, groups,
		format: ebookExtensionOf(file.name).toUpperCase() || file.type,
		size: driveFileSize(file.size),
		firstId: book.chapters[0].id,
	};
}

function clear(): void {
	editing.value = false;
	controller?.abort();
	if (embeddedUrl) URL.revokeObjectURL(embeddedUrl);
	embeddedUrl = undefined;
	details.value = undefined;
}

async function load(): Promise<void> {
	clear();
	const current = new AbortController();
	controller = current;
	loading.value = true;
	failed.value = false;
	try {
		if (!$i) throw new Error('Missing account.');
		const result = await loadDetails(props.fileId, $i.id, current.signal);
		if (current.signal.aborted) return;
		details.value = result;
	} catch {
		if (!current.signal.aborted) failed.value = true;
	} finally {
		if (!current.signal.aborted) loading.value = false;
	}
}

watch([() => props.fileId, () => $i?.id], load, { immediate: true });
onActivated(() => {
	if (!initialActivation) void load();
	initialActivation = false;
});
onBeforeUnmount(clear);

definePage(() => ({
	title: t.catalog,
	icon: 'ti ti-book',
}));
</script>
