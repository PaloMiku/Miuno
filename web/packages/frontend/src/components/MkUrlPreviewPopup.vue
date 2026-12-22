<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div ref="rootEl" :popover="supportsPopover ? 'manual' : undefined" :class="$style.root" :style="{ zIndex, top: top + 'px', left: left + 'px' }">
	<Transition :name="prefer.s.animation ? '_transition_zoom' : ''" @afterLeave="onAfterLeave">
		<MkUrlPreview v-if="showing" class="_popup _shadow" :url="url" :showActions="false"/>
	</Transition>
</div>
</template>

<script lang="ts" setup>
import { onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue';
import MkUrlPreview from '@/components/MkUrlPreview.vue';
import * as os from '@/os.js';
import { prefer } from '@/preferences.js';
import { hidePopover, showPopover, supportsPopover } from '@/utility/popover.js';

const props = defineProps<{
	showing: boolean;
	url: string;
	anchorElement: HTMLElement;
}>();

const emit = defineEmits<{
	(ev: 'closed'): void;
}>();

const zIndex = os.claimZIndex('middle');
const rootEl = useTemplateRef('rootEl');
const top = ref(0);
const left = ref(0);

function onAfterLeave() {
	hidePopover(rootEl.value);
	emit('closed');
}

onMounted(() => {
	const rect = props.anchorElement.getBoundingClientRect();
	const x = Math.max((rect.left + (props.anchorElement.offsetWidth / 2)) - (300 / 2), 6) + window.scrollX;
	const y = rect.top + props.anchorElement.offsetHeight + window.scrollY;

	top.value = y;
	left.value = x;
	if (props.showing) showPopover(rootEl.value);
});

watch(() => props.showing, (showing) => {
	if (showing) showPopover(rootEl.value);
});

onBeforeUnmount(() => {
	hidePopover(rootEl.value);
});
</script>

<style lang="scss" module>
.root {
	position: absolute;
	width: 500px;
	max-width: calc(90vw - 12px);
	pointer-events: none;
}
</style>
