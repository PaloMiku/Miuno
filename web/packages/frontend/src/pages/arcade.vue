<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<div class="_spacer" style="--MI_SPACER-w: 800px;">
		<ArcadeBoard v-if="selected" :key="selected" :game="selected"/>
		<MkA v-else to="/games">{{ i18n.ts._arcade.gamesTitle }}</MkA>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import ArcadeBoard from './arcade.board.vue';
import { arcadeGames, gameTitle } from './arcade.js';
import { definePage } from '@/page.js';
import { i18n } from '@/i18n.js';

const props = defineProps<{ game: string }>();
const selected = computed(() => arcadeGames.find(game => game === props.game));

definePage(() => ({
	title: selected.value ? gameTitle(selected.value) : i18n.ts.notFound,
	icon: 'ti ti-device-gamepad',
}));
</script>
