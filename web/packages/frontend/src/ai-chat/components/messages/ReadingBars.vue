<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<svg
	ref="svgRef"
	:class="[styles.bars, playing ? styles.playing : styles.loading]"
	width="16"
	height="16"
	viewBox="0 0 16 16"
	aria-hidden="true"
>
	<template v-for="(x, index) in BAR_XS" :key="index">
		<rect :class="styles.bar" :x="x" :y="barY(index)" width="2" :height="barHeight(index)" rx="1">
			<template v-if="playing && !reducedMotion">
				<animate
					attributeName="height"
					values="14;4;14"
					keyTimes="0;0.5;1"
					calcMode="spline"
					:keySplines="`${EASE_IN_OUT};${EASE_IN_OUT}`"
					dur="1.6s"
					:begin="WAVE_BEGINS[index]"
					repeatCount="indefinite"
				/>
				<animate
					attributeName="y"
					values="1;6;1"
					keyTimes="0;0.5;1"
					calcMode="spline"
					:keySplines="`${EASE_IN_OUT};${EASE_IN_OUT}`"
					dur="1.6s"
					:begin="WAVE_BEGINS[index]"
					repeatCount="indefinite"
				/>
			</template>
		</rect>
		<rect
			v-if="!playing"
			:class="[styles.sweep, SWEEP_CLASSES[index]]"
			:x="x"
			:y="barY(index)"
			width="2"
			:height="barHeight(index)"
			rx="1"
		/>
	</template>
</svg>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import styles from './ReadingBars.module.css';

const BAR_XS = [1, 5, 9, 13];
const WAVE_BEGINS = ['0s', '-1.2s', '-0.8s', '-0.4s'];
const STATIC_PLAYING_HEIGHTS = [7, 14, 4, 10];
const EASE_IN_OUT = '0.42 0 0.58 1';
const SWEEP_CLASSES = [styles.sweep1, styles.sweep2, styles.sweep3, styles.sweep4];

const props = defineProps<{ mode: 'loading' | 'playing' }>();
const playing = computed(() => props.mode === 'playing');

const svgRef = ref<SVGSVGElement | null>(null);
onMounted(() => {
	// 显式启动 SMIL 时间轴，支持容器初始处于暂停状态的 WebKit。
	svgRef.value?.unpauseAnimations();
});

const REDUCED_MOTION_QUERY = '(prefers-reduced-motion: reduce)';
const reducedMotion = ref(window.matchMedia(REDUCED_MOTION_QUERY).matches);
const queryList = window.matchMedia(REDUCED_MOTION_QUERY);
const listener = ({ matches }: { matches: boolean }) => {
	reducedMotion.value = matches;
};
queryList.addListener(listener);
onBeforeUnmount(() => queryList.removeListener(listener));

const barHeight = (index: number) =>
	playing.value ? (reducedMotion.value ? STATIC_PLAYING_HEIGHTS[index] : 14) : 4;
const barY = (index: number) => (16 - barHeight(index)) / 2;
</script>
