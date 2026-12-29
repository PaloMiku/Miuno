<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader v-model:tab="tab" :actions="headerActions" :tabs="headerTabs" :swipable="true">
	<div v-if="tab === 'explore'" key="explore" class="_spacer" style="--MI_SPACER-w: 900px;">
		<NovelDiscover @openShelf="tab = 'shelf'"/>
	</div>
	<div v-else-if="tab === 'shelf'" :key="'shelf:' + ($i?.id ?? 'guest')" class="_spacer" style="--MI_SPACER-w: 700px;">
		<NovelList mode="shelf"/>
	</div>
	<div v-else-if="tab === 'mine'" :key="'mine:' + ($i?.id ?? 'guest')" class="_spacer" style="--MI_SPACER-w: 700px;">
		<NovelList mode="mine"/>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, ref, watch } from 'vue';
import type { PageHeaderItem } from '@/types/page-header.js';
import NovelDiscover from './NovelDiscover.vue';
import NovelList from './NovelList.vue';
import { i18n } from '@/i18n.js';
import { $i } from '@/i.js';
import { definePage } from '@/page.js';
import { useRouter } from '@/router.js';

const router = useRouter();
const t = i18n.ts._novels;

function initialTab(): string {
	const requested = new URLSearchParams(window.location.search).get('tab');
	if (requested === 'shelf' || requested === 'mine') return requested;
	return 'explore';
}

const tab = ref(initialTab());

const headerActions = computed<PageHeaderItem[]>(() => $i ? [
	{
		icon: 'ti ti-pencil-plus',
		text: t.createBook,
		highlighted: true,
		handler: () => {
			router.push('/novels/books/new');
		},
	},
	{
		icon: 'ti ti-file-plus',
		text: t.write,
		handler: () => {
			router.push('/novels/new');
		},
	},
] : []);

const headerTabs = computed(() => {
	const tabs: { key: string; title: string; icon: string }[] = [{
		key: 'explore',
		title: i18n.ts.explore,
		icon: 'ti ti-compass',
	}];
	if ($i) {
		tabs.push({
			key: 'shelf',
			title: t.shelf,
			icon: 'ti ti-books',
		});
		tabs.push({
			key: 'mine',
			title: t.mine,
			icon: 'ti ti-edit',
		});
	}
	return tabs;
});

watch(() => $i?.id, () => {
	if ($i == null && tab.value !== 'explore') tab.value = 'explore';
});

watch(tab, value => {
	const path = value === 'explore' ? '/novels' : `/novels?tab=${value}`;
	if (window.location.pathname + window.location.search !== path) {
		router.replaceByPath(path);
	}
}, { flush: 'post' });

definePage(() => ({ title: t.name, icon: 'ti ti-book' }));
</script>
