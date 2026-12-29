<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<section class="_panel _gaps_s" :class="$style.editor">
	<NovelCover :book="{ ...book, title: draft.title, username: draft.author, coverUrl: previewUrl }" size="mini" :class="$style.cover"/>
	<div :class="$style.actions">
		<MkButton small :disabled="busy" @click="chooseCover"><i class="ti ti-photo"></i> {{ t.setCover }}</MkButton>
		<MkButton v-if="previewUrl" small :disabled="busy" @click="draft.coverId = null">{{ i18n.ts.clear }}</MkButton>
	</div>
	<MkInput v-model="draft.title" :disabled="busy">
		<template #label>{{ t.bookTitle }}</template>
	</MkInput>
	<MkInput v-model="draft.author" :disabled="busy">
		<template #label>{{ i18n.ts.author }}</template>
	</MkInput>
	<MkTextarea v-model="draft.description" :disabled="busy">
		<template #label>{{ t.description }}</template>
		<template #caption>{{ t.driveBookInfoHint }}</template>
	</MkTextarea>
	<div :class="$style.actions">
		<MkButton small primary :wait="saving" :disabled="busy || !draft.title.trim()" @click="save">{{ i18n.ts.save }}</MkButton>
		<MkButton small :disabled="busy" @click="emit('close')">{{ i18n.ts.cancel }}</MkButton>
		<MkButton small :disabled="busy" @click="reset">{{ t.restoreBookInfo }}</MkButton>
	</div>
</section>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import NovelCover from './NovelCover.vue';
import { saveDriveBookEdits } from './driveBookInfo.js';
import { selectBookCover } from './selectBookCover.js';
import type { DriveBookEdits } from './driveBookInfo.js';
import MkButton from '@/components/MkButton.vue';
import MkInput from '@/components/MkInput.vue';
import MkTextarea from '@/components/MkTextarea.vue';
import { i18n } from '@/i18n.js';
import * as os from '@/os.js';

const props = defineProps<{
	book: { id: string; title: string; username: string; coverUrl: string | null };
	original: { title: string; author: string; description: string };
	embeddedUrl?: string;
	edits: DriveBookEdits;
}>();
const emit = defineEmits<{ saved: []; close: [] }>();
const t = i18n.ts._novels;
const draft = ref({ ...props.original, ...props.edits });
const selectedUrl = ref(props.book.coverUrl);
const previewUrl = computed(() => draft.value.coverId === undefined ? props.embeddedUrl ?? null : draft.value.coverId ? selectedUrl.value : null);
const saving = ref(false);
const picking = ref(false);
const busy = computed(() => saving.value || picking.value);

function reset(): void {
	const coverId = draft.value.coverId;
	draft.value = { ...props.original, ...(coverId !== undefined ? { coverId } : {}) };
}

async function chooseCover(ev: PointerEvent): Promise<void> {
	picking.value = true;
	try {
		const file = await selectBookCover(ev);
		if (!file) return;
		draft.value.coverId = file.id;
		selectedUrl.value = file.thumbnailUrl ?? file.url;
	} finally {
		picking.value = false;
	}
}

async function save(): Promise<void> {
	if (busy.value || !draft.value.title.trim()) return;
	const edits: DriveBookEdits = {};
	for (const key of ['title', 'author', 'description'] as const) {
		const value = draft.value[key].trim();
		if (value !== props.original[key]) edits[key] = value;
	}
	if (draft.value.coverId !== undefined) edits.coverId = draft.value.coverId;
	saving.value = true;
	try {
		if (Object.keys(props.edits ?? {}).length || Object.keys(edits).length) await saveDriveBookEdits(props.book.id, edits);
		emit('saved');
	} catch {
		os.alert({ type: 'error', text: t.saveError });
	} finally {
		saving.value = false;
	}
}
</script>

<style lang="scss" module>
.editor {
	padding: 16px;
}

.cover {
	width: 72px;
}

.actions {
	display: flex;
	align-items: center;
	flex-wrap: wrap;
	gap: 8px;
}
</style>
