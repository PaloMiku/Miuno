<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="_spacer _gaps" style="--MI_SPACER-w: 700px;">
	<div :class="$style.toolbar">
		<MkTab v-model="filter" :tabs="[{ key: 'my', label: i18n.ts.myClips }, { key: 'favorites', label: i18n.ts.favoriteClips }]"/>
		<MkButton v-if="!favorites" small rounded @click="create"><i class="ti ti-plus"></i> {{ i18n.ts.createNewClip }}</MkButton>
	</div>
	<MkPagination :key="filter" v-slot="{ items }" :paginator="favorites ? favoriteClipsPaginator : clipsPaginator" class="_gaps">
		<MkClipPreview v-for="item in items" :key="item.id" :clip="item" :noUserInfo="!favorites"/>
	</MkPagination>
</div>
</template>

<script lang="ts" setup>
import { computed, markRaw, ref } from 'vue';
import MkTab from '@/components/MkTab.vue';
import MkPagination from '@/components/MkPagination.vue';
import MkButton from '@/components/MkButton.vue';
import MkClipPreview from '@/components/MkClipPreview.vue';
import { createClip } from '@/utility/create-clip.js';
import { i18n } from '@/i18n.js';
import { Paginator } from '@/utility/paginator.js';

const filter = ref<'my' | 'favorites'>('my');
const favorites = computed(() => filter.value === 'favorites');

const clipsPaginator = markRaw(new Paginator('clips/list', {}));

const favoriteClipsPaginator = markRaw(new Paginator('clips/my-favorites', {
	noPaging: true,
}));

async function create() {
	if (await createClip()) await clipsPaginator.reload();
}
</script>

<style lang="scss" module>
.toolbar {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 8px;
	flex-wrap: wrap;
}
</style>
