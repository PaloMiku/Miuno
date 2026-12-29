<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div ref="card">
	<NovelBookCard :book="preview" :to="driveDetailPath(file.id)" :progress="progress" :resumeTo="driveReadPath(file.id)"/>
	<MkButton v-if="failed" small :title="t.bookInfoError" @click="inspectFile">{{ i18n.ts.retry }}</MkButton>
</div>
</template>

<script lang="ts" setup>
import { computed, onActivated, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import NovelBookCard from './NovelBookCard.vue';
import { driveDetailPath, driveReadPath, readDriveProgress } from './driveReader.js';
import { driveCoverUrl } from './driveBookInfo.js';
import { stripExtension } from './localBooks.js';
import type { DriveBookEdits, inspectDriveBook } from './driveBookInfo.js';
import type { entities } from 'misskey-js';
import MkButton from '@/components/MkButton.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';

const props = defineProps<{
	file: entities.DriveFile;
	edits?: DriveBookEdits;
	inspect: (file: entities.DriveFile, signal: AbortSignal) => ReturnType<typeof inspectDriveBook>;
	progressRevision?: number;
}>();
const emit = defineEmits<{ inspected: [info: Awaited<ReturnType<typeof inspectDriveBook>>] }>();
const t = i18n.ts._novels;
const card = ref<HTMLElement>();
const progress = ref(readDriveProgress(props.file.id, $i?.id ?? null));

function loadProgress(): void {
	progress.value = readDriveProgress(props.file.id, $i?.id ?? null);
}

onActivated(loadProgress);
watch(() => props.progressRevision, loadProgress);

const controller = new AbortController();
let observer: IntersectionObserver | undefined;
const visible = ref(false);
const failed = ref(false);
const original = ref({ title: stripExtension(props.file.name), author: '' });
const embeddedCover = ref<string | null>(null);
const customCover = ref<string | null>(null);
const preview = computed(() => {
	const id = props.edits?.coverId;
	return {
		id: props.file.id,
		title: props.edits?.title || original.value.title,
		username: props.edits?.author ?? original.value.author,
		coverUrl: id === undefined ? embeddedCover.value : id ? customCover.value : null,
	};
});

watch(() => visible.value && props.edits?.coverId, async (id, _, onCleanup) => {
	customCover.value = null;
	if (!id) return;
	const request = new AbortController();
	onCleanup(() => request.abort());
	const url = await driveCoverUrl(id, request.signal);
	if (!request.signal.aborted && url) customCover.value = url;
});

async function inspectFile(): Promise<void> {
	failed.value = false;
	try {
		const info = await props.inspect(props.file, controller.signal);
		if (controller.signal.aborted) return;
		original.value = { title: info.title, author: info.author ?? '' };
		emit('inspected', info);
		if (info.cover) embeddedCover.value = URL.createObjectURL(info.cover);
	} catch {
		if (!controller.signal.aborted) failed.value = true;
	}
}

onMounted(() => {
	observer = new IntersectionObserver(entries => {
		if (!entries.some(entry => entry.isIntersecting)) return;
		observer?.disconnect();
		visible.value = true;
		void inspectFile();
	});
	if (card.value) observer.observe(card.value);
});

onBeforeUnmount(() => {
	observer?.disconnect();
	controller.abort();
	if (embeddedCover.value) URL.revokeObjectURL(embeddedCover.value);
});
</script>
