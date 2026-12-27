<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div ref="el" :class="$style.root">
	<MkMenu
		:items="items"
		:align="align"
		:width="width"
		:asDrawer="false"
		:debugDisablePredictionCone="debugDisablePredictionCone"
		:debugShowPredictionCone="debugShowPredictionCone"
		@close="onChildClosed"
	/>
</div>
</template>

<script lang="ts" setup>
import { nextTick, onMounted, onUnmounted, provide, useTemplateRef, watch } from 'vue';
import MkMenu from './MkMenu.vue';
import type { MenuItem } from '@/types/menu.js';

const props = defineProps<{
	items: MenuItem[];
	anchorElement: HTMLElement;
	rootElement: HTMLElement;
	width?: number;
	debugDisablePredictionCone?: boolean;
	debugShowPredictionCone?: boolean;
}>();

const emit = defineEmits<{
	(ev: 'closed'): void;
	(ev: 'actioned'): void;
}>();

provide('isNestingMenu', true);

const el = useTemplateRef('el');
const align = 'left';

const MARGIN = 16;

function setPosition() {
	if (el.value == null) return;
	const rootRect = props.rootElement.getBoundingClientRect();
	const parentRect = props.anchorElement.getBoundingClientRect();
	const myRect = el.value.getBoundingClientRect();

	let left = props.anchorElement.offsetWidth;
	let viewportLeft = rootRect.left + left;
	if (viewportLeft + myRect.width > window.innerWidth - MARGIN) {
		left = -myRect.width;
		viewportLeft = rootRect.left + left;
	}
	const maxLeft = Math.max(MARGIN, window.innerWidth - MARGIN - myRect.width);
	viewportLeft = Math.min(Math.max(viewportLeft, MARGIN), maxLeft);
	left = viewportLeft - rootRect.left;

	let top = (parentRect.top - rootRect.top) - 8;
	let viewportTop = rootRect.top + top;
	const maxTop = Math.max(MARGIN, window.innerHeight - MARGIN - myRect.height);
	viewportTop = Math.min(Math.max(viewportTop, MARGIN), maxTop);
	top = viewportTop - rootRect.top;

	el.value.style.left = left + 'px';
	el.value.style.top = top + 'px';
}

function onChildClosed(actioned?: boolean) {
	if (actioned) {
		emit('actioned');
	} else {
		emit('closed');
	}
}

watch(() => props.anchorElement, () => {
	setPosition();
});

const ro = new ResizeObserver((entries, observer) => {
	setPosition();
});

onMounted(() => {
	if (el.value) ro.observe(el.value);
	setPosition();
	nextTick(() => {
		setPosition();
	});
});

onUnmounted(() => {
	ro.disconnect();
});

defineExpose({
	rootElement: el,
	checkHit: (ev: MouseEvent) => {
		return (ev.target === el.value || el.value?.contains(ev.target as Node));
	},
});
</script>

<style lang="scss" module>
.root {
	position: absolute;
}
</style>
