<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div ref="timelineEl" :class="$style.root" class="_gaps">
	<div
		ref="notesMainContainerEl"
		class="_gaps"
		:class="[$style.scrollBoxMain, { [$style.scrollIntro]: (scrollState === 'intro'), [$style.scrollLoop]: (scrollState === 'loop') }]"
		@animationend.self="changeScrollState"
	>
		<XNote v-for="note in notes" :key="`${note.id}_1`" :class="$style.note" :note="note"/>
	</div>
	<div v-if="scrollState" class="_gaps" :class="[$style.scrollBoxSub, { [$style.scrollIntro]: (scrollState === 'intro'), [$style.scrollLoop]: (scrollState === 'loop') }]">
		<XNote v-for="note in notes" :key="`${note.id}_2`" :class="$style.note" :note="note"/>
	</div>
</div>
</template>

<script lang="ts" setup>
import * as Misskey from 'misskey-js';
import { onMounted, onUnmounted, ref, useTemplateRef } from 'vue';
import { instance } from '@/instance.js';
import XNote from '@/pages/welcome.timeline.note.vue';
import { misskeyApiGet } from '@/utility/misskey-api.js';

const notes = ref<Misskey.entities.Note[]>([]);
const timelineEl = useTemplateRef('timelineEl');
const scrollState = ref<null | 'intro' | 'loop'>(null);
const notesMainContainerEl = useTemplateRef('notesMainContainerEl');

const limit = 20;
misskeyApiGet('notes/featured', { limit }).catch(() => []).then(async featured => {
	notes.value = featured;
	if (featured.length >= limit || !instance.policies.ltlAvailable || instance.clientOptions.showTimelineForVisitor === false) return;

	const local = await misskeyApiGet('notes/local-timeline', { limit, withRenotes: false }).catch(() => []);
	const ids = new Set(featured.map(note => note.id));
	notes.value = [...featured, ...local.filter(note => note.visibility === 'public' && !ids.has(note.id))].slice(0, limit);
});

function changeScrollState() {
	if (scrollState.value !== 'loop') {
		scrollState.value = 'loop';
	}
}

const resizeObserver = new ResizeObserver(() => {
	if (!timelineEl.value || !notesMainContainerEl.value) return;
	if (notesMainContainerEl.value.offsetHeight > timelineEl.value.clientHeight) {
		scrollState.value ??= 'intro';
	} else {
		scrollState.value = null;
	}
});

onMounted(() => {
	if (timelineEl.value) resizeObserver.observe(timelineEl.value);
	if (notesMainContainerEl.value) resizeObserver.observe(notesMainContainerEl.value);
});

onUnmounted(() => resizeObserver.disconnect());
</script>

<style lang="scss" module>
@keyframes scrollIntro {
	0% {
		transform: translate3d(0, 0, 0);
	}
	100% {
		transform: translate3d(0, calc(calc(-100% - 128px) - var(--MI-margin)), 0);
	}
}

@keyframes scrollConstant {
	0% {
		transform: translate3d(0, -128px, 0);
	}
	100% {
		transform: translate3d(0, calc(calc(-100% - 128px) - var(--MI-margin)), 0);
	}
}

.root {
	text-align: right;
}

.scrollBoxMain {
	&.scrollIntro {
		animation: scrollIntro 30s linear forwards;
	}
	&.scrollLoop {
		animation: scrollConstant 30s linear infinite;
	}
}

.scrollBoxSub {
	&.scrollIntro {
		animation: scrollIntro 30s linear forwards;
	}
	&.scrollLoop {
		animation: scrollConstant 30s linear infinite;
	}
}

.root:has(.note:hover) .scrollBoxMain,
.root:has(.note:hover) .scrollBoxSub {
	animation-play-state: paused;
}
</style>
