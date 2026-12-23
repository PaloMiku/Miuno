<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<div class="_spacer _gaps" style="--MI_SPACER-w: 780px;">
		<div v-if="$i" class="_buttons">
			<MkButton :primary="!mine" @click="mine = false">{{ i18n.ts.explore }}</MkButton>
			<MkButton :primary="mine" @click="mine = true">{{ t.mine }}</MkButton>
			<MkA class="_link" to="/novels/new"><i class="ti ti-pencil"></i> {{ t.write }}</MkA>
		</div>
		<NovelList :key="String(mine)" :mine="mine"/>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { ref } from 'vue';
import NovelList from './NovelList.vue';
import MkButton from '@/components/MkButton.vue';
import { i18n } from '@/i18n.js';
import { $i } from '@/i.js';
import { definePage } from '@/page.js';

const t = i18n.ts._novels;
const mine = ref(false);
definePage(() => ({ title: t.name, icon: 'ti ti-book' }));
</script>
