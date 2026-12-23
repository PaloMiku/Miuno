<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<div class="_spacer _gaps" style="--MI_SPACER-w: 780px;">
		<MkA class="_link" to="/novels">{{ t.name }}</MkA>
		<MkLoading v-if="loading"/>
		<div v-else-if="failed">{{ t.loadError }}</div>
		<template v-else>
			<MkInput v-model="title" :disabled="busy" :max="150">
				<template #label>{{ i18n.ts.title }}</template>
			</MkInput>
			<MkInput v-model="series" :disabled="busy" :max="100">
				<template #label>{{ t.series }}</template>
			</MkInput>
			<label>{{ t.body }}
				<textarea v-model="body" :class="$style.body" :disabled="busy"></textarea>
				<small>{{ length.toLocaleString() }} / 50,000 {{ t.characters }}</small>
			</label>
			<div class="_buttons">
				<MkButton primary :disabled="invalid || !body.trim()" @click="save(false)">{{ published ? i18n.ts.save : i18n.ts.publish }}</MkButton>
				<MkButton :disabled="invalid" @click="save(true)">{{ published ? t.unpublish : t.saveDraft }}</MkButton>
				<MkButton v-if="novelId" danger :disabled="busy" @click="remove">{{ i18n.ts.delete }}</MkButton>
			</div>
		</template>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import MkButton from '@/components/MkButton.vue';
import MkInput from '@/components/MkInput.vue';
import { $i } from '@/i.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { useRouter } from '@/router.js';
import * as os from '@/os.js';

const props = defineProps<{ novelId?: string }>();
const router = useRouter();
const t = i18n.ts._novels;
const title = ref('');
const series = ref('');
const body = ref('');
const length = computed(() => Array.from(body.value).length);
const published = ref(false);
const loading = ref(false);
const failed = ref(false);
const busy = ref(false);
const invalid = computed(() => busy.value || !title.value.trim() || Array.from(title.value).length > 150 || Array.from(series.value).length > 100 || length.value > 50000);

if (props.novelId) {
	loading.value = true;
	miunoApi('miuno/novels/show', { id: props.novelId }).then(work => {
		if (work.authorId !== $i?.id) {
			failed.value = true;
			return;
		}
		title.value = work.title;
		series.value = work.series;
		body.value = work.body;
		published.value = !work.draft;
	}).catch(() => {
		failed.value = true;
	}).finally(() => {
		loading.value = false;
	});
}

async function save(draft: boolean) {
	if (invalid.value) return;
	busy.value = true;
	try {
		const data = { title: title.value, body: body.value, series: series.value, draft };
		const work = props.novelId ? await miunoApi('miuno/novels/update', { ...data, id: props.novelId }) :
			await miunoApi('miuno/novels/create', data);
		router.push('/novels/:novelId', { params: { novelId: work.id } });
	} catch {
		os.alert({ type: 'error', text: t.saveError });
	} finally {
		busy.value = false;
	}
}

async function remove() {
	if (!props.novelId || busy.value) return;
	const { canceled } = await os.confirm({ type: 'warning', text: i18n.ts.deleteConfirm });
	if (canceled) return;
	busy.value = true;
	try {
		await miunoApi('miuno/novels/delete', { id: props.novelId });
		router.push('/novels');
	} catch {
		os.alert({ type: 'error', text: i18n.ts.somethingHappened });
	} finally {
		busy.value = false;
	}
}

definePage(() => ({ title: props.novelId ? i18n.ts.edit : t.write, icon: 'ti ti-pencil' }));
</script>

<style module>
.body {
	display: block;
	box-sizing: border-box;
	width: 100%;
	min-height: 48vh;
	padding: 18px;
	margin: 8px 0;
	color: inherit;
	background: var(--MI_THEME-panel);
	border: 1px solid var(--MI_THEME-divider);
	border-radius: 10px;
	font: inherit;
	font-size: 16px;
	line-height: 1.9;
	resize: vertical;
}
</style>
