<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="className" :style="style">
	<img
		v-if="loadResult !== 'error'"
		:src="src"
		alt=""
		:class="imgClassName"
		:style="{ display: loadResult === 'loaded' ? 'block' : 'none' }"
		@load="loadResult = 'loaded'"
		@error="loadResult = 'error'"
	/>
	<div v-if="loadResult === 'error'" :class="fallbackClassName"><slot></slot></div>
	<div v-if="loadResult === 'loading'" :class="skeletonClassName"></div>
</div>
</template>

<script lang="ts" setup>
import { ref, watch } from 'vue';
import type { CSSProperties } from 'vue';

const props = defineProps<{
	src: string
	className: string
	imgClassName: string
	skeletonClassName: string
	fallbackClassName: string
	style: CSSProperties | undefined
}>();

const loadResult = ref<'loading' | 'error' | 'loaded'>(props.src ? 'loading' : 'error');
watch(
	() => props.src,
	(src) => {
		loadResult.value = src ? 'loading' : 'error';
	},
);
</script>
