<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<div class="_spacer" :style="{ '--MI_SPACER-w': `${width + 24}px` }">
		<div :class="$style.root">
			<div :class="$style.controls">
				<span>宽度</span>
				<button v-for="w in widths" :key="w" type="button" class="_button" :class="$style.width" :aria-pressed="width === w" @click="width = w">{{ w }}px</button>
			</div>
			<MkPostForm :class="[$style.form, '_panel']" :style="{ width: `${width}px` }" :mock="true" :autofocus="false"/>
		</div>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { ref } from 'vue';
import MkPostForm from '@/components/MkPostForm.vue';
import { definePage } from '@/page.js';

const widths = [360, 480, 600, 800];
const width = ref(600);

definePage(() => ({
	title: '编辑器',
	icon: 'ti ti-pencil',
}));
</script>

<style lang="scss" module>
.root {
	display: flex;
	flex-direction: column;
	gap: 12px;
	align-items: center;
}

.controls {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 4px;
	font-size: .9em;
	align-self: stretch;
}

.width {
	padding: 4px 10px;
	border-radius: 6px;

	&:hover {
		background: var(--MI-overlay05);
	}

	&[aria-pressed=true] {
		color: var(--MI-softAccentText);
		background: var(--MI-softAccentBg);
		box-shadow: inset 0 0 0 0.5px var(--MI-softAccentBorder);
	}
}

.form {
	max-width: 100%;
}
</style>
