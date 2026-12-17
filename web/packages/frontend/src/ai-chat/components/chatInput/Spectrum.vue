<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div ref="rootRef" :class="styles.spectrum" aria-hidden="true">
	<span v-for="index in count" :key="index" :class="styles.bar"></span>
</div>
</template>

<script lang="ts" setup>
import { onBeforeUnmount, onMounted, ref, watch } from 'vue';
import styles from './Spectrum.module.css';

/** 与设计稿一致：2px 宽、3px 间距，静止 5px，最高 36px */
const BAR_WIDTH = 2;
const BAR_GAP = 3;
const BAR_MIN = 5;
const BAR_MAX = 36;
const MAX_BARS = 60;
/** 人声频段，按对数分布到各柱 */
const FREQ_LOW = 100;
const FREQ_HIGH = 4000;
/** 低于底噪不起跳，避免环境噪声让柱子常亮 */
const DB_FLOOR = -80;
const DB_CEIL = -25;

/** 人声高频能量自然衰减，按倍频程补偿，避免右侧常年贴底 */
const TILT_DB_PER_OCTAVE = 4;

type Range = { from: number; to: number; center: number };

/** 把 [FREQ_LOW, FREQ_HIGH] 按对数切成 n 段，返回每段的 bin 区间及中心位置（以 bin 为单位） */
const buildRanges = (n: number, binWidth: number, binCount: number) => {
	const ranges: Range[] = [];
	const ratio = FREQ_HIGH / FREQ_LOW;
	for (let index = 0; index < n; index += 1) {
		const low = FREQ_LOW * ratio ** (index / n);
		const high = FREQ_LOW * ratio ** ((index + 1) / n);
		const from = Math.min(binCount - 1, Math.floor(low / binWidth));
		const to = Math.min(binCount, Math.max(from + 1, Math.ceil(high / binWidth)));
		ranges.push({ from, to, center: Math.sqrt(low * high) / binWidth });
	}
	return ranges;
};

const props = defineProps<{ getAnalyser: () => AnalyserNode | null }>();

const rootRef = ref<HTMLDivElement | null>(null);
const count = ref(0);

onMounted(() => {
	const root = rootRef.value;
	if (!root) {
		return;
	}
	const observer = new ResizeObserver(([entry]) => {
		const fit = Math.floor((entry.contentRect.width + BAR_GAP) / (BAR_WIDTH + BAR_GAP));
		count.value = Math.min(MAX_BARS, fit);
	});
	observer.observe(root);
	onBeforeUnmount(() => observer.disconnect());
});

watch(
	count,
	(currentCount, _previous, onCleanup) => {
		const root = rootRef.value;
		if (!root || currentCount < 1) {
			return;
		}
		const bars = Array.from(root.children) as HTMLElement[];
		const levels = new Float32Array(currentCount);
		const targets = new Float32Array(currentCount);
		const tilts = new Float32Array(currentCount);
		for (let index = 0; index < currentCount; index += 1) {
			tilts[index] = TILT_DB_PER_OCTAVE * Math.log2(FREQ_HIGH / FREQ_LOW) * (index / currentCount);
		}
		let data = new Float32Array(0);
		let ranges: Range[] = [];
		let rangeKey = '';
		let frame = 0;

		const draw = () => {
			frame = requestAnimationFrame(draw);
			const analyser = props.getAnalyser();
			if (analyser) {
				if (data.length !== analyser.frequencyBinCount) {
					data = new Float32Array(analyser.frequencyBinCount);
				}
				const key = `${analyser.context.sampleRate}:${analyser.fftSize}`;
				if (key !== rangeKey) {
					rangeKey = key;
					ranges = buildRanges(currentCount, analyser.context.sampleRate / analyser.fftSize, data.length);
				}
				analyser.getFloatFrequencyData(data);
			}
			for (let index = 0; index < currentCount; index += 1) {
				let target = 0;
				if (analyser) {
					const { from, to, center } = ranges[index];
					let peak = -Infinity;
					if (to - from <= 1) {
						// 频段窄于一个 bin：在相邻 bin 之间线性插值，避免低频几根柱子完全同步
						const base = Math.min(data.length - 2, Math.floor(center));
						const weight = center - base;
						peak = data[base] * (1 - weight) + data[base + 1] * weight;
					} else {
						for (let bin = from; bin < to; bin += 1) {
							peak = Math.max(peak, data[bin]);
						}
					}
					const db = peak + tilts[index];
					target = Math.min(1, Math.max(0, (db - DB_FLOOR) / (DB_CEIL - DB_FLOOR)));
				}
				targets[index] = target;
			}
			for (let index = 0; index < currentCount; index += 1) {
				// 和相邻频段做加权平均，填平谐波之间的空隙
				const prev = targets[Math.max(0, index - 1)];
				const next = targets[Math.min(currentCount - 1, index + 1)];
				const target = (prev + targets[index] * 2 + next) / 4;
				// 起几乎即时，落稍缓，避免闪烁又不拖尾
				levels[index] += (target - levels[index]) * (target > levels[index] ? 0.8 : 0.35);
				const height = BAR_MIN + (BAR_MAX - BAR_MIN) * levels[index];
				bars[index].style.transform = `scaleY(${height / BAR_MIN})`;
			}
		};

		frame = requestAnimationFrame(draw);
		onCleanup(() => cancelAnimationFrame(frame));
	},
	{ flush: 'post' },
);
</script>
