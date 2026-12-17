<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<button
	v-tooltip="label"
	class="_button"
	:aria-label="label"
	:aria-pressed="favorited"
	@mouseenter="emit('preview')"
	@focus="emit('preview')"
	@pointerdown="start"
	@pointerup="cancel"
	@pointerleave="cancel"
	@pointercancel="cancel"
	@contextmenu.stop.prevent
	@click.stop="click"
>
	<i v-if="favorited" class="ti ti-star-filled" style="color: var(--MI_THEME-accent);"></i>
	<i v-else class="ti ti-star"></i>
</button>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount } from 'vue';
import { i18n } from '@/i18n.js';

const props = defineProps<{ favorited: boolean | undefined }>();
const emit = defineEmits<{ preview: []; toggle: []; clip: [] }>();
const label = computed(() => props.favorited ? i18n.ts.unfavorite : i18n.ts.favorite);
let timer: number | undefined;
let held = false;

function start(event: PointerEvent) {
	if (!event.isPrimary || event.button !== 0) return;
	cancel();
	held = false;
	timer = window.setTimeout(() => {
		held = true;
		emit('clip');
	}, 500);
}

function cancel() {
	window.clearTimeout(timer);
}

function click(event: MouseEvent) {
	if (!held || event.detail === 0) emit('toggle');
	held = false;
}

onBeforeUnmount(cancel);
</script>
