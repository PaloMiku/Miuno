<!--
SPDX-FileCopyrightText: misskey-go contributors
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<div class="_spacer" style="--MI_SPACER-w: 740px;">
		<MkLoading v-if="loading"/>
		<MkResult v-else-if="unavailable" type="notFound" :text="i18n.ts._studio.unavailable"/>
		<MkError v-else-if="!publication" @retry="load"/>
		<article v-else :class="$style.article">
			<header :class="$style.header">
				<h1>{{ publication.title }}</h1>
				<p v-if="publication.summary" :class="$style.summary">{{ publication.summary }}</p>
				<div :class="$style.byline">
					<MkA class="_link" :to="`/@${publication.author.username}`">@{{ publication.author.username }}</MkA>
					<time :datetime="publication.publishedAt">{{ dates.format(new Date(publication.publishedAt)) }}</time>
				</div>
			</header>
			<div :class="$style.body">{{ publication.body }}</div>
		</article>
	</div>
</PageWithHeader>
</template>

<script setup lang="ts">
import { onActivated, onBeforeUnmount, onDeactivated, ref } from 'vue';
import { i18n } from '@/i18n.js';
import { $i } from '@/i.js';
import { definePage } from '@/page.js';
import { studioApi, StudioError } from '@/studio/api.js';
import type { Publication } from '@/studio/api.js';

const props = defineProps<{ contentId: string }>();
const s = i18n.ts._studio;
const dates = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });
const publication = ref<Publication | null>(null);
const loading = ref(false);
const unavailable = ref(false);
let request: AbortController | undefined;

async function load() {
	request?.abort();
	const controller = new AbortController();
	request = controller;
	publication.value = null;
	loading.value = true;
	unavailable.value = false;
	try {
		const result = await studioApi.getPublication(props.contentId, $i?.token, controller.signal);
		if (!controller.signal.aborted) publication.value = result;
	} catch (error) {
		if (!controller.signal.aborted && error instanceof StudioError) {
			unavailable.value = error.status === 404 || error.status === 403 || error.status === 401;
		}
	} finally {
		if (!controller.signal.aborted) loading.value = false;
	}
}

void load();
onDeactivated(() => request?.abort());
onActivated(() => {
	if (request?.signal.aborted) void load();
});
onBeforeUnmount(() => request?.abort());
definePage(() => ({ title: publication.value?.title ?? s.title, icon: 'ti ti-file-text' }));
</script>

<style module>
.article {
	padding-block: 10px 40px;
	overflow-wrap: anywhere;
}
.header {
	padding-bottom: 18px;
	margin-bottom: 20px;
	border-bottom: 1px solid var(--MI_THEME-divider);
}
.header h1 {
	margin: 0;
	font-size: clamp(1.55rem, 4cqw, 2.2rem);
	line-height: 1.25;
}
.summary {
	white-space: pre-wrap;
	line-height: 1.6;
}
.byline {
	display: flex;
	flex-wrap: wrap;
	gap: 6px 14px;
	margin-top: 12px;
	font-size: .9em;
}
.body {
	white-space: pre-wrap;
	font-size: 1.06em;
	line-height: 1.75;
}
</style>
