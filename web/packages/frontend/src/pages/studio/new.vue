<!--
SPDX-FileCopyrightText: misskey-go contributors
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<div class="_spacer _gaps" style="--MI_SPACER-w: 700px;">
		<MkA class="_link" to="/studio">{{ i18n.ts._studio.backToStudio }}</MkA>
		<MkInfo v-if="error" warn>{{ error }}</MkInfo>
		<MkButton primary :disabled="sending || blocked" :wait="sending" @click="create">
			{{ pending ? i18n.ts.retry : i18n.ts._studio.newDocument }}
		</MkButton>
	</div>
</PageWithHeader>
</template>

<script setup lang="ts">
import { ref } from 'vue';
import MkButton from '@/components/MkButton.vue';
import MkInfo from '@/components/MkInfo.vue';
import { i18n } from '@/i18n.js';
import { ensureSignin } from '@/i.js';
import { definePage } from '@/page.js';
import { useRouter } from '@/router.js';
import { studioApi, emptyDraft, StudioError } from '@/studio/api.js';
import { useStudioSession } from '@/studio/session.js';

const me = ensureSignin();
const s = i18n.ts._studio;
const router = useRouter();
const sending = ref(false);
const blocked = ref(false);
const error = ref('');
const session = useStudioSession(me.id, 'new', () => pending.value != null, () => {
	sending.value = false;
	blocked.value = true;
	error.value = s.authentication;
}, () => {
	sending.value = false;
	if (pending.value) error.value = s.network;
});
const pending = ref(session.recovered<string>() ?? null);
if (pending.value) error.value = s.network;

async function create() {
	if (!session.isCurrent() || sending.value || blocked.value) return;
	const signal = session.signal;
	const requestId = pending.value ?? crypto.randomUUID();
	pending.value = requestId;
	session.checkpoint(requestId);
	sending.value = true;
	error.value = '';
	try {
		const result = await studioApi.createDraft(me.token, { ...emptyDraft, requestId }, signal);
		if (signal.aborted || !session.isCurrent()) return;
		session.checkpoint(null);
		pending.value = null;
		router.replace('/studio/edit/:contentId', { params: { contentId: result.contentId } });
	} catch (cause) {
		if (signal.aborted || !session.isCurrent()) return;
		const failure = cause as StudioError;
		if (!failure.retryable) {
			session.checkpoint(null);
			pending.value = null;
		}
		blocked.value = failure.status === 401 || failure.status === 403 || failure.status === 409;
		error.value = failure.status === 401 ? s.authentication
			: failure.status === 403 ? s.permission
			: failure.status === 409 ? s.requestConflict
			: failure.status === 0 ? s.network : i18n.ts.error;
	} finally {
		if (!signal.aborted && session.isCurrent()) sending.value = false;
	}
}

definePage(() => ({ title: s.newDocument, icon: 'ti ti-pencil' }));
</script>
