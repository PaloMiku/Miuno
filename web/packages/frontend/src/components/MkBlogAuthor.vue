<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<component :is="to ? MkA : 'span'" :to="to" :class="$style.root">
	<img v-if="author.avatarUrl" :src="author.avatarUrl" :alt="displayName" :class="$style.avatar"/>
	<span v-else :class="[$style.avatar, $style.avatarFallback]"><i class="ti ti-user"></i></span>
	<span :class="$style.names">
		<span :class="$style.name">{{ displayName }}</span>
		<span :class="$style.acct">@{{ author.username }}{{ author.host ? `@${author.host}` : '' }}</span>
	</span>
</component>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import MkA from '@/components/global/MkA.vue';
import type { BlogAuthor } from '../../../../../sdk/typescript/src/miuno.js';

const props = defineProps<{
	author: BlogAuthor;
	to?: string;
}>();

const displayName = computed(() => props.author.name || props.author.username);
</script>

<style lang="scss" module>
.root {
	display: inline-flex;
	align-items: center;
	gap: 10px;
	min-width: 0;
	color: inherit;
}

.avatar {
	width: 38px;
	height: 38px;
	border-radius: 999px;
	object-fit: cover;
	flex: 0 0 auto;
}

.avatarFallback {
	display: inline-flex;
	align-items: center;
	justify-content: center;
	background: var(--MI_THEME-panelAlt);
	color: var(--MI_THEME-fgTransparent);
	font-size: 16px;
}

.names {
	display: flex;
	flex-direction: column;
	min-width: 0;
	line-height: 1.3;
}

.name {
	font-weight: 700;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
}

.acct {
	color: var(--MI_THEME-fgTransparent);
	font-size: 0.85em;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
}
</style>
