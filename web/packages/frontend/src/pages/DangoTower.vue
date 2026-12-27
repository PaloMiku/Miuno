<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<button type="button" :class="$style.scene" :aria-label="i18n.ts._arcade.drop" :aria-disabled="busy || finished" @click="release">
	<svg viewBox="0 0 220 260" xmlns="http://www.w3.org/2000/svg">
		<DangoLandscape :score="score"/>
		<g :class="$style.stack" :style="{ transform: 'translateY(' + cameraY + 'px)' }">
			<g v-if="score < 7">
				<ellipse cx="110" cy="254" rx="52" ry="5" fill="#432842" opacity=".26"/>
				<path fill="#633a49" d="M60 240H160Q153 254 110 254T60 240"/>
				<path fill="none" stroke="#f6bf7b" d="M64 245Q110 257 156 245"/>
				<ellipse cx="110" cy="240" rx="50" ry="5" fill="#9f5250" stroke="#ffda8d" stroke-width="1.5"/>
			</g>
			<g v-for="(pose, index) in poses" :key="base + index" :transform="pose">
				<DangoPiece :level="base + index" :scared="finished || index === cells.length" :class="index === cells.length - 1 && $style.bounce"/>
			</g>
		</g>
		<template v-if="!finished && !dropping">
			<path :d="'M' + (position + 30) + ' 47V' + target" stroke="#fffae6" stroke-width="1.1" stroke-dasharray="2 5"/>
			<g :transform="'translate(' + (position + 30) + ' 26)'">
				<DangoPiece :level="score"/>
			</g>
		</template>
		<text v-if="combo && !finished" :key="score" :class="$style.perfect" x="110" :y="target + 4" text-anchor="middle">✦ Perfect ×{{ combo }}</text>
	</svg>
</button>
</template>

<script lang="ts" setup>
import { computed, onActivated, onDeactivated, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue';
import DangoLandscape from './DangoLandscape.vue';
import { createTower } from './dango-physics.js';
import DangoPiece from './DangoPiece.vue';
import { i18n } from '@/i18n.js';

const { score, cells, busy, finished } = defineProps<{
	score: number;
	cells: number[];
	busy: boolean;
	finished: boolean;
}>();
const emit = defineEmits<{ drop: [position: number] }>();
const physics = createTower(cells, score);
const poses = shallowRef(physics.poses());
const base = computed(() => score - cells.length);
const cameraY = computed(() => Math.max(0, score - 5) * 31);
const target = computed(() => 225 - Math.min(5, score) * 31);
const position = ref(0);
const dropping = ref(false);
const combo = ref(0);
let frame = 0;
let phase = 0;
let last = 0;
let accumulated = 0;
let submitted = false;
let collapseTime = 0;

function release() {
	if (busy || finished || dropping.value) return;
	dropping.value = true;
	submitted = false;
	physics.release(position.value, score);
}

function tick(now: number) {
	const dt = Math.min(50, now - last);
	last = now;
	if (!busy) {
		accumulated += dt;
		while (accumulated >= 1000 / 120) {
			accumulated -= 1000 / 120;
			if (physics.step() && !submitted && dropping.value) {
				submitted = true;
				emit('drop', position.value);
				break;
			}
		}
		poses.value = physics.poses();
		if (!dropping.value && !finished) {
			phase += dt * Math.min(0.004, 0.0015 + score * 0.00006);
			position.value = Math.round(80 - 80 * Math.cos(phase));
		}
		if (finished) collapseTime += dt;
	}
	frame = collapseTime < 1800 ? requestAnimationFrame(tick) : 0;
}

watch(() => busy, () => {
	if (busy || !submitted || !dropping.value) return;
	physics.settle(position.value, score - 1, finished);
	poses.value = physics.poses();
	dropping.value = false;
	if (finished) return;
	const hit = Math.abs(position.value - (cells.at(-2) ?? 80)) <= 4;
	combo.value = hit ? combo.value + 1 : 0;
	phase = position.value < 80 ? Math.PI : 0;
	position.value = phase ? 160 : 0;
});

function start() {
	if (frame || finished) return;
	last = performance.now();
	frame = requestAnimationFrame(tick);
}

function stop() {
	cancelAnimationFrame(frame);
	frame = 0;
}

onMounted(start);
onActivated(start);
onDeactivated(stop);
onUnmounted(stop);
</script>

<style module lang="scss">
.scene {
	display: block;
	width: 100%;
	border: none;
	padding: 0;
	border-radius: 5%;
	overflow: hidden;
	touch-action: manipulation;
	cursor: pointer;
	svg { display: block; width: 100%; }
}

.stack { transition: transform .3s ease-out; }
.perfect {
	fill: #9d493b;
	stroke: #fff7ce;
	stroke-width: 3;
	paint-order: stroke;
	font: bold 12px sans-serif;
	animation: rise .85s forwards;
}
@keyframes rise { to { transform: translateY(-32px); opacity: 0; } }

@media (prefers-reduced-motion: no-preference) {
	.bounce { animation: squash .32s ease-out; }
}
@keyframes squash {
	35% { transform: scale(1.13, .79); }
	70% { transform: scale(.96, 1.06); }
}
</style>
