<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<div class="_spacer _gaps" style="--MI_SPACER-w: 780px;">
		<MkA class="_link" to="/novels"><i class="ti ti-books"></i> {{ t.name }}</MkA>
		<MkSuspense v-slot="{ result: work }" :key="novelId" :p="fetchWork">
			<article class="_panel _selectable" :class="$style.page">
				<small v-if="work.draft">{{ i18n.ts.draft }}</small>
				<h1>{{ work.title }}</h1>
				<div class="_buttons">
					<MkA :to="'/@' + work.username">@{{ work.username }}</MkA>
					<MkA v-if="$i?.id === work.authorId" class="_link" :to="'/novels/' + work.id + '/edit'">{{ i18n.ts.edit }}</MkA>
				</div>
				<div :class="$style.body">{{ work.body }}</div>
			</article>
			<details v-if="work.series && !work.draft">
				<summary>{{ work.series }}</summary>
				<NovelList :authorId="work.authorId" :series="work.series"/>
			</details>
		</MkSuspense>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import NovelList from './NovelList.vue';
import { $i } from '@/i.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';

const props = defineProps<{ novelId: string }>();
const t = i18n.ts._novels;

function fetchWork() {
	return miunoApi('miuno/novels/show', { id: props.novelId });
}

definePage(() => ({ title: t.name, icon: 'ti ti-book' }));
</script>

<style module>
.page {
	padding: clamp(20px, 5vw, 54px);
	overflow-wrap: anywhere;
}

.page h1 {
	margin: 0 0 14px;
}

.body {
	margin-top: 2em;
	white-space: pre-wrap;
	font-family: serif;
	font-size: 18px;
	line-height: 2;
}
</style>
