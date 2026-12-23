<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="_gaps">
	<MkA v-for="work in works" :key="work.id" :to="'/novels/' + work.id" class="_panel _gaps_s" :class="$style.card">
		<small v-if="work.series || work.draft" :class="$style.label">
			<span v-if="work.draft">[{{ i18n.ts.draft }}]</span> {{ work.series }}
		</small>
		<strong>{{ work.title }}</strong>
		<small>@{{ work.username }} · {{ work.length.toLocaleString() }} {{ t.characters }}</small>
		<div v-if="!series" :class="$style.excerpt">{{ work.excerpt }}</div>
	</MkA>
	<MkLoading v-if="busy"/>
	<div v-else-if="failed" class="_gaps_s">
		{{ t.loadError }}
		<MkButton @click="load">{{ i18n.ts.retry }}</MkButton>
	</div>
	<MkButton v-else-if="more" @click="load">{{ i18n.ts.loadMore }}</MkButton>
	<div v-else-if="!works.length">{{ t.empty }}</div>
</div>
</template>

<script lang="ts" setup>
import { ref } from 'vue';
import MkButton from '@/components/MkButton.vue';
import { miunoApi } from '@/utility/misskey-api.js';
import { i18n } from '@/i18n.js';

const props = defineProps<{ mine?: boolean; authorId?: string; series?: string }>();
const t = i18n.ts._novels;
const busy = ref(false);
const failed = ref(false);
const more = ref(true);
const works = ref<Awaited<ReturnType<typeof fetchWorks>>>([]);

function fetchWorks(untilId?: string) {
	return props.mine ? miunoApi('miuno/novels/mine', { untilId }) :
		miunoApi('miuno/novels/list', { untilId, authorId: props.authorId, series: props.series });
}

async function load() {
	busy.value = true;
	failed.value = false;
	try {
		const batch = await fetchWorks(works.value.at(-1)?.id);
		works.value.push(...batch);
		more.value = batch.length === 20;
	} catch {
		failed.value = true;
	} finally {
		busy.value = false;
	}
}

void load();
</script>

<style module>
.card {
	display: block;
	padding: 22px;
	overflow-wrap: anywhere;
}

.card strong {
	display: block;
	font-size: 1.3em;
}

.label {
	color: var(--MI_THEME-accent);
}

.excerpt {
	opacity: .8;
	line-height: 1.8;
}
</style>
