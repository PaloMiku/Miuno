<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkModalWindow ref="dialog" :height="Math.min(420, 185 + folders.length * 48)" @close="close" @click="close" @esc="close" @closed="emit('closed')">
	<template #header><i class="ti ti-folder-plus"></i> {{ i18n.ts.addToClip }}</template>
	<div class="_spacer _gaps">
		<div v-if="folders.length" class="_panel">
			<label v-for="folder in folders" :key="folder.id" :class="$style.row">
				<input type="checkbox" :checked="selected.has(folder.id)" :disabled="busy" @change="change($event, folder)"/>
				<span>{{ folder.name }}</span>
			</label>
		</div>
		<MkLoading v-if="loading"/>
		<MkError v-else-if="loadError" @retry="loadFolders"/>
		<MkButton v-else-if="more" full :disabled="busy" @click="loadFolders">{{ i18n.ts.loadMore }}</MkButton>
	</div>
	<template #footer>
		<MkButton full :disabled="busy || loading" @click="create"><i class="ti ti-plus"></i> {{ i18n.ts.createNewClip }}</MkButton>
	</template>
</MkModalWindow>
</template>

<script lang="ts" setup>
import { onBeforeUnmount, ref, useTemplateRef } from 'vue';
import type { Clip } from 'misskey-js/entities.js';
import MkButton from '@/components/MkButton.vue';
import MkModalWindow from '@/components/MkModalWindow.vue';
import { globalEvents } from '@/events.js';
import { clipsCache } from '@/cache.js';
import { i18n } from '@/i18n.js';
import * as os from '@/os.js';
import { claimAchievement } from '@/utility/achievements.js';
import { createClip } from '@/utility/create-clip.js';
import { misskeyApi } from '@/utility/misskey-api.js';

const props = defineProps<{ noteId: string }>();
const emit = defineEmits<{ (ev: 'closed'): void }>();
const dialog = useTemplateRef('dialog');
const folders = ref<Clip[]>([]);
const selected = ref(new Set<string>());
const busy = ref(false);
const loading = ref(false);
const more = ref(true);
const loadError = ref(false);
const controller = new AbortController();
const { signal } = controller;
const limit = 10;

onBeforeUnmount(() => controller.abort());

function close() {
	dialog.value?.close();
}

async function loadFolders() {
	if (loading.value) return;
	loading.value = true;
	loadError.value = false;
	try {
		const page = await misskeyApi('clips/list', { limit, untilId: folders.value.at(-1)?.id }, undefined, signal);
		// notes/clips only lists public folders. Check nonempty private folders
		// against the owner's descending note IDs, using an exclusive upper bound.
		const publicFolders = page.some(folder => folder.isPublic)
			? await misskeyApi('notes/clips', { noteId: props.noteId }, undefined, signal)
			: [];
		const matches = await Promise.all(page.map(async folder => {
			if (folder.isPublic) return publicFolders.some(item => item.id === folder.id);
			if (folder.notesCount === 0) return false;
			const notes = await misskeyApi('clips/notes', {
				clipId: folder.id,
				untilId: props.noteId + '0',
				limit: 1,
			}, undefined, signal);
			return notes[0]?.id === props.noteId;
		}));
		page.forEach((folder, index) => {
			if (matches[index]) selected.value.add(folder.id);
		});
		folders.value.push(...page);
		more.value = page.length === limit;
	} catch {
		loadError.value = true;
	} finally {
		loading.value = false;
	}
}

async function change(event: Event, folder: Clip) {
	const input = event.currentTarget as HTMLInputElement;
	await toggle(folder);
	input.checked = selected.value.has(folder.id);
}

async function toggle(folder: Clip) {
	if (busy.value) return;
	busy.value = true;
	try {
		const noteId = props.noteId;
		const add = !selected.value.has(folder.id);
		await misskeyApi(add ? 'clips/add-note' : 'clips/remove-note', { noteId, clipId: folder.id });
		if (add) {
			selected.value.add(folder.id);
			claimAchievement('noteClipped1');
		} else {
			selected.value.delete(folder.id);
			globalEvents.emit('noteRemovedFromClip', folder.id, noteId);
		}
		clipsCache.delete();
	} catch (error) {
		const code = error != null && typeof error === 'object' && 'code' in error ? error.code : null;
		if (code === 'ALREADY_CLIPPED') {
			selected.value.add(folder.id);
			return;
		}
		const full = code === 'TOO_MANY_CLIP_NOTES';
		os.alert({ type: 'error', text: full ? i18n.ts.clipNoteLimitExceeded : i18n.ts.somethingHappened });
	} finally {
		busy.value = false;
	}
}

async function create() {
	const folder = await createClip().catch(() => null);
	if (!folder) return;
	folders.value.unshift(folder);
	await toggle(folder);
}

loadFolders();
</script>

<style lang="scss" module>
.row {
	display: flex;
	align-items: center;
	gap: 10px;
	padding: 14px;
	cursor: pointer;

	& + & {
		border-top: 1px solid var(--MI_THEME-divider);
	}

	&:hover {
		background: var(--MI_THEME-panelHighlight);
	}

	> input {
		width: 18px;
		height: 18px;
		margin: 0;
		accent-color: var(--MI_THEME-accent);
	}

	> span {
		flex: 1;
		overflow-wrap: anywhere;
	}
}
</style>
