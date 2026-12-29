<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<template v-for="(fragment, index) in fragments" :key="index">
	<MkMfm v-if="fragment.type === 'text'" :text="fragment.value" :textColoring="textColoring"/>
	<img v-else :class="$style.image" :src="fragment.url" :alt="fragment.alt" loading="lazy" decoding="async">
</template>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { parseNovelRichText } from './rich-text.js';
import MkMfm from '@/components/global/MkMfm.js';

const props = defineProps<{ text: string; textColoring?: boolean; }>();
const fragments = computed(() => parseNovelRichText(props.text));
</script>

<style lang="scss" module>
.image {
	display: block;
	max-width: 100%;
	height: auto;
	margin: 0.9em auto;
	border-radius: 8px;
	object-fit: contain;
}
</style>
