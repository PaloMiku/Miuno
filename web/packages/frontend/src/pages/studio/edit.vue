<!--
SPDX-FileCopyrightText: misskey-go contributors
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<div class="_spacer _gaps" style="--MI_SPACER-w: 780px;">
		<MkA class="_link" to="/studio">{{ i18n.ts._studio.backToStudio }}</MkA>
		<MkLoading v-if="!editor && loading"/>
		<MkResult v-else-if="!editor && unavailable" type="notFound" :text="i18n.ts.notFoundDescription"/>
		<MkError v-else-if="!editor" @retry="load()"/>
		<template v-else>
			<div :class="$style.publication">
				<span v-if="editor.publicationState.value !== 'unknown'">{{ editor.state.receipt.activePublicationId ? i18n.ts._studio.published : i18n.ts._studio.draft }}</span>
				<MkA v-if="editor.state.receipt.activePublicationId" class="_link" :to="`/studio/read/${props.contentId}`">{{ i18n.ts._studio.viewPublication }}</MkA>
			</div>
			<MkInfo v-if="editor.publicationState.value === 'unknown' || (loadFailed && editor.state.receipt.activePublicationId)">{{ i18n.ts._studio.snapshotUnknown }}</MkInfo>
			<MkInfo v-else-if="editor.publicationState.value === 'behind' || (editor.publicationState.value === 'current' && editor.dirty.value)">{{ i18n.ts._studio.unpublished }}</MkInfo>
			<StudioFields
				:buffer="editor.state.buffer"
				:readonly="editor.state.action != null || loading"
				@edit="editor.edit"
				@compose="editor.compose"
			/>
			<div :class="$style.status" role="status">{{ statusText }}</div>
			<MkInfo v-if="loadFailed" warn>{{ i18n.ts.error }}</MkInfo>
			<MkInfo v-if="editor.state.error" warn>
				{{ errorText }}
				<div v-if="editor.state.status === 'conflict'" :class="$style.actions">
					<MkButton small inline :disabled="loading || editor.state.composing" @click="reloadServer">{{ i18n.ts._studio.reloadWorkspace }}</MkButton>
					<MkButton small inline @click="copyLocal">{{ i18n.ts._studio.copyLocal }}</MkButton>
				</div>
				<MkButton v-else-if="editor.state.pending" small inline :disabled="editor.state.action != null || editor.state.composing" @click="editor.retry()">
					{{ i18n.ts.retry }}
				</MkButton>
				<MkButton v-else-if="canRetrySave" small inline :disabled="editor.state.composing" @click="editor.retry()">{{ i18n.ts.retry }}</MkButton>
			</MkInfo>
			<div :class="$style.actions">
				<MkButton primary inline :disabled="actionsLocked || !canPublish" :wait="editor.state.action === 'publish'" @click="editor.act('publish')">{{ i18n.ts.publish }}</MkButton>
				<MkButton v-if="editor.state.receipt.activePublicationId" inline danger :disabled="actionsLocked" :wait="editor.state.action === 'withdraw'" @click="withdraw">{{ i18n.ts._studio.withdraw }}</MkButton>
			</div>
		</template>
	</div>
</PageWithHeader>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef } from 'vue';
import StudioFields from './StudioFields.vue';
import MkButton from '@/components/MkButton.vue';
import MkInfo from '@/components/MkInfo.vue';
import { i18n } from '@/i18n.js';
import { ensureSignin } from '@/i.js';
import { definePage } from '@/page.js';
import { useRouter } from '@/router.js';
import { confirm } from '@/os.js';
import { copyToClipboard } from '@/utility/copy-to-clipboard.js';
import { draftValid, studioApi, StudioError } from '@/studio/api.js';
import { createEditor } from '@/studio/editor.js';
import { useStudioLeaveGuard, useStudioSession } from '@/studio/session.js';
import type { WriteCommand } from '@/studio/api.js';
import type { Recovery } from '@/studio/editor.js';

const props = defineProps<{ contentId: string }>();
const me = ensureSignin();
const s = i18n.ts._studio;
const editor = shallowRef<ReturnType<typeof createEditor>>();
const loading = ref(false);
const loadFailed = ref(false);
const unavailable = ref(false);
let attempt = 0;
const unsettled = () => editor.value?.unsettled.value === true;
const session = useStudioSession(me.id, props.contentId, unsettled, () => {
	editor.value?.dispose();
	editor.value = undefined;
	unavailable.value = true;
	loading.value = false;
}, () => { void load(); }, () => {
	editor.value?.dispose();
	editor.value = undefined;
});

useStudioLeaveGuard(useRouter(), () => session.isCurrent() && unsettled(), () => i18n.ts.leaveConfirm);

const actionsLocked = computed(() => {
	const state = editor.value?.state;
	return !state || loading.value || state.composing || state.action != null || state.status === 'conflict' ||
		(state.pending != null && state.status !== 'saving') ||
		['AUTHENTICATION', 'PERMISSION', 'NOT_FOUND'].includes(state.error ?? '');
});
const canPublish = computed(() => {
	const buffer = editor.value?.state.buffer;
	return buffer != null && buffer.title.trim() !== '' && buffer.body.trim() !== '' && draftValid(buffer);
});
const canRetrySave = computed(() => {
	const current = editor.value;
	return current?.dirty.value && current.state.status === 'error' &&
		!['AUTHENTICATION', 'PERMISSION', 'NOT_FOUND', 'LIMIT'].includes(current.state.error ?? '');
});

const statusText = computed(() => {
	const current = editor.value;
	if (!current) return '';
	if (current.state.composing) return s.dirty;
	if (current.state.status === 'error' && current.state.pending) return s.writeUnconfirmed;
	if (current.state.action === 'publish' && current.state.pending?.operation === 'publish') return s.publishing;
	if (current.state.action === 'withdraw' && current.state.pending?.operation === 'withdraw') return s.withdrawing;
	switch (current.state.status) {
		case 'saving': return s.saving;
		case 'dirty': return s.dirty;
		case 'error':
		case 'conflict': return current.dirty.value ? s.saveFailed : s.saved;
		default: return s.saved;
	}
});

const errorText = computed(() => {
	switch (editor.value?.state.error) {
		case 'VERSION_CONFLICT': return s.versionConflict;
		case 'STUDIO_DRAFT_CHANGED': return s.draftConflict;
		case 'STUDIO_REQUEST_CONFLICT': return s.requestConflict;
		case 'NETWORK': return s.network;
		case 'AUTHENTICATION': return s.authentication;
		case 'PERMISSION': return s.permission;
		case 'NOT_FOUND': return i18n.ts.notFoundDescription;
		case 'LIMIT': return s.limit;
		case 'STUDIO_INCOMPLETE_DRAFT': return s.incomplete;
		default: return i18n.ts.error;
	}
});

async function load(discard = false) {
	if (!session.isCurrent()) return;
	const currentAttempt = ++attempt;
	const id = props.contentId;
	const signal = session.signal;
	const valid = () => currentAttempt === attempt && !signal.aborted && session.isCurrent();
	loading.value = true;
	loadFailed.value = false;
	unavailable.value = false;
	try {
		const workspace = await studioApi.getWorkspace(me.token, id, signal);
		if (!valid()) return;
		editor.value?.dispose();
		if (discard) session.checkpoint(null);
		editor.value = createEditor(workspace, (command: WriteCommand) => {
			if (signal.aborted || !session.isCurrent()) return Promise.reject(new StudioError(401, 'AUTHENTICATION'));
			switch (command.operation) {
				case 'save': return studioApi.saveDraft(me.token, id, command.payload, signal);
				case 'publish': return studioApi.publish(me.token, id, command.payload, signal);
				case 'withdraw': return studioApi.withdraw(me.token, id, command.payload, signal);
			}
		}, discard ? undefined : session.recovered<Recovery>(), session.checkpoint);
	} catch (error) {
		if (!valid()) return;
		const failure = error as StudioError;
		unavailable.value = failure.status === 404 || failure.status === 403 || failure.status === 401;
		loadFailed.value = true;
	} finally {
		if (valid()) loading.value = false;
	}
}

async function reloadServer() {
	const { canceled } = await confirm({ type: 'warning', text: s.reloadConfirm });
	if (!canceled) await load(true);
}

function copyLocal() {
	const buffer = editor.value?.state.buffer;
	if (buffer) copyToClipboard([buffer.title, buffer.summary, buffer.body].join('\n\n'));
}

async function withdraw() {
	const current = editor.value;
	const { canceled } = await confirm({ type: 'warning', text: s.withdrawConfirm });
	if (!canceled && current === editor.value && !actionsLocked.value) await current?.act('withdraw');
}

void load();
onBeforeUnmount(() => editor.value?.dispose());
definePage(() => ({ title: editor.value?.state.saved.title || s.untitled, icon: 'ti ti-pencil' }));
</script>

<style module>
.actions, .publication {
	display: flex;
	gap: 8px 14px;
	flex-wrap: wrap;
	align-items: center;
}
.publication {
	font-size: .9em;
}
.publication span {
	font-weight: 700;
}
.status {
	font-size: .9em;
	min-height: 1em;
}
</style>
