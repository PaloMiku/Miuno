<!--
SPDX-FileCopyrightText: misskey-go contributors
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<div class="_spacer _gaps" style="--MI_SPACER-w: 780px;">
		<div :class="$style.toolbar">
			<h2>{{ i18n.ts._studio.myDocuments }}</h2>
			<MkButton primary type="routerLink" to="/studio/new"><i class="ti ti-plus"></i> {{ i18n.ts._studio.newDocument }}</MkButton>
		</div>
		<MkLoading v-if="loading && !items.length"/>
		<MkResult v-else-if="!failed && !items.length" type="empty" :text="i18n.ts._studio.empty"/>
		<ul v-if="items.length" :class="$style.list">
			<li v-for="item in items" :key="item.contentId" class="_panel" :class="$style.row">
				<div :class="$style.details">
					<MkA :class="$style.title" :title="item.title || undefined" :to="`/studio/edit/${item.contentId}`">{{ item.title || i18n.ts._studio.untitled }}</MkA>
					<p v-if="item.summary" :class="$style.summary">{{ item.summary }}</p>
					<div :class="$style.meta">
						<span>{{ item.activePublicationId ? i18n.ts._studio.published : i18n.ts._studio.draft }}</span>
						<time :datetime="item.updatedAt">{{ i18n.tsx._studio.updatedAt({ date: dates.format(new Date(item.updatedAt)) }) }}</time>
					</div>
				</div>
				<MkA v-if="item.activePublicationId" class="_link" :to="`/studio/read/${item.contentId}`">{{ i18n.ts._studio.viewPublication }}</MkA>
			</li>
		</ul>
		<MkInfo v-if="failed" warn>{{ errorText }} <MkButton small inline @click="load">{{ i18n.ts.retry }}</MkButton></MkInfo>
		<MkButton v-else-if="cursor" :disabled="loading" @click="load">{{ i18n.ts.loadMore }}</MkButton>
	</div>
</PageWithHeader>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import MkButton from '@/components/MkButton.vue';
import MkInfo from '@/components/MkInfo.vue';
import { i18n } from '@/i18n.js';
import { ensureSignin } from '@/i.js';
import { definePage } from '@/page.js';
import { studioApi, StudioError } from '@/studio/api.js';
import { useStudioSession } from '@/studio/session.js';
import type { WorkspaceSummary } from '@/studio/api.js';

const me = ensureSignin();
const s = i18n.ts._studio;
const dates = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });
const items = ref<WorkspaceSummary[]>([]);
const cursor = ref<string | null>(null);
const loading = ref(false);
const failed = ref<StudioError | null>(null);
const session = useStudioSession(me.id, 'list', () => false, () => {
	items.value = [];
	loading.value = false;
	failed.value = new StudioError(401, 'AUTHENTICATION');
}, () => {
	items.value = [];
	cursor.value = null;
	loading.value = false;
	void load();
});
const errorText = computed(() => failed.value?.status === 401 ? s.authentication
	: failed.value?.status === 403 ? s.permission
	: failed.value?.status === 0 ? s.network : i18n.ts.error);

async function load() {
	if (!session.isCurrent() || loading.value) return;
	const signal = session.signal;
	loading.value = true;
	failed.value = null;
	try {
		const result = await studioApi.listOwned(me.token, cursor.value, signal);
		if (signal.aborted || !session.isCurrent()) return;
		items.value.push(...result.items);
		cursor.value = result.nextCursor;
	} catch (error) {
		if (!signal.aborted && session.isCurrent()) failed.value = error as StudioError;
	} finally {
		if (!signal.aborted && session.isCurrent()) loading.value = false;
	}
}

definePage(() => ({ title: s.title, icon: 'ti ti-pencil' }));
void load();
</script>

<style module>
.toolbar, .row, .meta {
	display: flex;
	align-items: center;
	gap: 12px;
	flex-wrap: wrap;
}
.toolbar, .row {
	justify-content: space-between;
}
.toolbar h2, .summary {
	margin: 0;
}
.toolbar h2 {
	font-size: 1.15rem;
}
.list {
	display: grid;
	gap: 8px;
	padding: 0;
	margin: 0;
	list-style: none;
}
.row {
	padding: 14px 16px;
}
.details {
	flex: 1 1 310px;
	min-width: 0;
}
.title, .summary {
	display: -webkit-box;
	-webkit-box-orient: vertical;
	-webkit-line-clamp: 2;
	overflow: hidden;
	overflow-wrap: anywhere;
}
.title {
	font-weight: 700;
}
.summary {
	margin-top: 4px;
}
.meta {
	margin-top: 8px;
	font-size: .85em;
	opacity: .75;
}
</style>
