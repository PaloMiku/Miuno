<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkModalWindow
	ref="dialogEl"
	:width="600"
	:height="650"
	:withOkButton="false"
	@click="close"
	@close="close"
	@closed="emit('closed')"
	@esc="close"
>
	<template #header>
		{{ i18n.ts.noteEditHistory }}
	</template>

	<div class="_spacer">
		<div v-if="loading" :class="$style.state">
			<MkLoading/>
		</div>
		<div v-else-if="failed" :class="[$style.state, '_gaps_s']">
			<div>{{ i18n.ts.noteEditHistoryLoadFailed }}</div>
			<MkButton @click="load">{{ i18n.ts.retry }}</MkButton>
		</div>
		<div v-else-if="revisions.length === 0" :class="$style.state">
			{{ i18n.ts.noteEditHistoryEmpty }}
		</div>
		<div v-else class="_gaps_s">
			<div v-for="revision in revisions" :key="revision.id" v-panel :class="$style.revision">
				<div :class="$style.meta">
					<MkTime :time="revision.updatedAt" mode="detail" colored/>
				</div>
				<div v-if="revision.cw" :class="$style.cw">
					<i class="ti ti-eye-off"></i>
					<Mfm :text="revision.cw" :plain="true"/>
				</div>
				<div v-if="revision.text" :class="$style.text">
					<Mfm :text="revision.text" :plain="true"/>
				</div>
				<ul v-if="revision.files.length > 0" :class="$style.files">
					<li v-for="file in revision.files" :key="file.id">
						<i class="ti ti-paperclip"></i> {{ file.name }}
					</li>
				</ul>
				<div :class="$style.actions">
					<MkButton small @click="editRevision(revision)">{{ i18n.ts.noteEditFromRevision }}</MkButton>
				</div>
			</div>
		</div>
	</div>
</MkModalWindow>
</template>

<script lang="ts" setup>
import { onMounted, ref, useTemplateRef } from 'vue';
import type { NoteRevision } from '../../../../../sdk/typescript/src/miuno.js';
import MkModalWindow from '@/components/MkModalWindow.vue';
import MkButton from '@/components/MkButton.vue';
import MkLoading from '@/components/global/MkLoading.vue';
import { miunoApi } from '@/utility/misskey-api.js';
import { i18n } from '@/i18n.js';

const props = defineProps<{
	noteId: string;
}>();

const emit = defineEmits<{
	(ev: 'edit', revision: NoteRevision): void;
	(ev: 'closed'): void;
}>();

const dialogEl = useTemplateRef('dialogEl');
const loading = ref(true);
const failed = ref(false);
const revisions = ref<NoteRevision[]>([]);

async function load() {
	loading.value = true;
	failed.value = false;
	try {
		revisions.value = await miunoApi('notes/revisions', { noteId: props.noteId });
	} catch {
		failed.value = true;
	} finally {
		loading.value = false;
	}
}

function close() {
	dialogEl.value?.close();
}

function editRevision(revision: NoteRevision) {
	emit('edit', revision);
	close();
}

onMounted(() => {
	void load();
});
</script>

<style lang="scss" module>
.state {
	display: flex;
	flex-direction: column;
	align-items: center;
	gap: 12px;
	padding: 24px 0;
	color: color-mix(in srgb, var(--MI_THEME-fg) 60%, transparent);
	text-align: center;
}

.revision {
	display: flex;
	flex-direction: column;
	gap: 8px;
	padding: 12px;
	border-radius: var(--MI-radius);
}

.meta {
	opacity: 0.7;
	font-size: 0.85em;
}

.cw {
	display: flex;
	align-items: center;
	gap: 6px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 70%, transparent);
	font-size: 0.9em;
}

.text {
	overflow-wrap: break-word;
	white-space: pre-wrap;
}

.files {
	margin: 0;
	padding-left: 1.2em;
	font-size: 0.85em;
	opacity: 0.8;
}

.actions {
	display: flex;
	justify-content: flex-end;
}
</style>
