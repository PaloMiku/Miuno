<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<Transition :name="prefer.s.animation ? '_transition_zoom' : ''" appear>
	<div :class="$style.root" class="_gaps">
		<img v-if="imageUrl" :src="imageUrl" alt="" draggable="false" :class="$style.img"/>
		<MkSystemIcon v-else :type="iconType" aria-hidden="true" :class="$style.icon"/>

		<div :class="$style.message">{{ props.text ?? (props.type === 'empty' ? i18n.ts.nothing : props.type === 'notFound' ? i18n.ts.notFound : props.type === 'error' ? i18n.ts.somethingHappened : null) }}</div>
		<slot></slot>
	</div>
</Transition>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { instance } from '@/instance.js';
import { i18n } from '@/i18n.js';
import { prefer } from '@/preferences.js';

const props = defineProps<{
	type: 'empty' | 'notFound' | 'error';
	text?: string;
}>();

const imageUrl = computed(() => {
	if (props.type === 'empty') return instance.infoImageUrl;
	if (props.type === 'notFound') return instance.notFoundImageUrl;
	return instance.serverErrorImageUrl;
});

const iconType = computed(() => {
	if (props.type === 'notFound') return 'question';
	if (props.type === 'error') return 'error';
	return 'info';
});
</script>

<style lang="scss" module>
.root {
	padding: 32px 16px;
	text-align: center;
	overflow-wrap: anywhere;
}

.img {
	max-width: 100%;
	max-height: 144px;
	margin: 0 auto;
	border-radius: 12px;
}

.icon {
	width: 56px;
	height: 56px;
	margin: 0 auto;
}

.message {
	opacity: 0.8;
	line-height: 1.6;
}
</style>
