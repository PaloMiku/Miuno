<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="$style.play">
	<div :class="$style.stats">
		<span>{{ game.mode === 'daily' ? t.daily : t.score }} <b>{{ game.score }}</b></span>
		<strong v-if="game.combo" :key="game.total">×{{ game.combo }}</strong>
		<span>{{ t.best }} {{ best }}</span>
	</div>
	<div :class="$style.frame">
		<div ref="grid" :class="$style.grid">
			<button v-for="(color, i) in game.cells" :key="i" class="_button" :class="[$style.cell, hint?.cleared.includes(i) && $style.lit]" :aria-label="String(i + 1)" @click="drop(i % 8, Math.floor(i / 8))">
				<span v-if="color || hint?.indices.includes(i)" :class="[$style.light, !color && $style.ghost]" :data-color="color || selected?.color"></span>
			</button>
			<span v-for="spark in sparks" :key="spark.id" :class="$style.spark" :style="{ left: (spark.index % 8) * 12.5 + '%', top: Math.floor(spark.index / 8) * 12.5 + '%', animationDelay: spark.delay + 'ms' }" @animationend="remove(spark.id)"></span>
			<div v-if="celebrate" :key="game.total" :class="$style.cheer" @animationend.self="celebrate = 0">
				<img src="/client-assets/lantern/miu.webp" alt="Miu"/>
				<img src="/client-assets/lantern/lumi.webp" alt="Lumi"/>
				<span v-if="celebrate >= 3">✳</span>
			</div>
		</div>
	</div>
	<div :class="$style.tray">
		<button v-for="(piece, i) in game.hand" :key="i" class="_button" :disabled="!piece" :aria-label="String(i + 1)" :aria-pressed="slot === i" @pointerdown="begin($event, i)" @pointermove="track" @pointerup="release" @pointercancel="reset" @click.prevent="keyboard($event, i)">
			<span v-if="piece" :class="$style.shape" :style="{ width: piece.width * 20 + '%', height: piece.height * 20 + '%' }">
				<span v-for="p in piece.points" :key="p.y * 8 + p.x" :class="$style.light" :data-color="piece.color" :style="{ left: p.x * 100 / piece.width + '%', top: p.y * 100 / piece.height + '%', width: 100 / piece.width + '%', height: 100 / piece.height + '%' }"></span>
			</span>
		</button>
	</div>
	<Teleport to="body">
	<div v-if="drag && selected" :class="$style.drag" :style="{ left: drag.left + 'px', top: drag.top + 'px' }">
		<span v-for="p in selected.points" :key="p.y * 8 + p.x" :class="$style.light" :data-color="selected.color" :style="{ left: p.x * drag.size + 'px', top: p.y * drag.size + 'px', width: drag.size + 'px', height: drag.size + 'px' }"></span>
	</div>
	</Teleport>
</div>
</template>

<script lang="ts" setup>
import { computed, onMounted, onUnmounted, ref } from 'vue';
import { move, preview } from './game.js';
import type { Round } from './game.js';
import { prefer } from '@/preferences.js';
import { i18n } from '@/i18n.js';

const props = defineProps<{ game: Round; best: number }>();
const emit = defineEmits<{ finish: [] }>();
const t = i18n.ts._lantern;

function animate() {
	return prefer.s.animation && !window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

const grid = ref<HTMLElement>();
const slot = ref(-1);
const selected = computed(() => props.game.hand[slot.value]);
const drag = ref<{ x: number; y: number; size: number; left: number; top: number }>();
const hint = computed(() => drag.value && selected.value && preview(props.game.cells, selected.value, drag.value.x, drag.value.y));
const sparks = ref<{ id: number; index: number; delay: number }[]>([]);
const celebrate = ref(0);
let serial = 0;
let origin: PointerEvent | undefined;

function remove(id: number) {
	sparks.value = sparks.value.filter(s => s.id !== id);
}

function reset() {
	origin = undefined;
	slot.value = -1;
	drag.value = undefined;
}

function begin(event: PointerEvent, i: number) {
	if (origin || event.button !== 0) return;
	(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
	origin = event;
	slot.value = i;
}

function keyboard(event: MouseEvent, i: number) {
	if (event.detail === 0) slot.value = i;
}

function track(event: PointerEvent) {
	const piece = selected.value;
	if (origin?.pointerId !== event.pointerId || !piece || !grid.value) return;
	if (!drag.value && Math.hypot(event.clientX - origin.clientX, event.clientY - origin.clientY) < 5) return;
	const box = grid.value.getBoundingClientRect();
	const size = box.width / 8;
	const left = event.clientX - piece.width * size / 2;
	const top = event.clientY - piece.height * size / 2 - (event.pointerType === 'touch' ? size : 0);
	drag.value = { left, top, size, x: Math.round((left - box.left) / size), y: Math.round((top - box.top) / size) };
}

function release(event: PointerEvent) {
	if (origin?.pointerId !== event.pointerId) return;
	track(event);
	origin = undefined;
	if (!drag.value) return;
	const { x, y, left, top, size } = drag.value;
	const piece = selected.value;
	if (piece && !drop(x, y)) {
		const el = event.currentTarget as HTMLElement;
		const box = el.getBoundingClientRect();
		const dx = left + piece.width * size / 2 - box.left - box.width / 2;
		const dy = top + piece.height * size / 2 - box.top - box.height / 2;
		if (animate()) el.firstElementChild?.animate([{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'none' }], 160);
		reset();
	}
}

function drop(x: number, y: number) {
	const result = move(props.game, slot.value, x, y);
	if (!result) return false;
	reset();
	if (props.game.finished) {
		emit('finish');
	} else if (result.count && animate()) {
		result.cleared.forEach((index, n) => sparks.value.push({ id: ++serial, index, delay: n % 8 * 32 }));
		celebrate.value = result.count > 1 ? result.count : 0;
	}
	return true;
}

onMounted(() => window.addEventListener('blur', reset));
onUnmounted(() => window.removeEventListener('blur', reset));
</script>

<style module lang="scss">
.play {
	width: min(100%, 510px, max(230px, calc((100dvh - 188px) * .77)));
	margin: auto;
	color: #ffe5aa;
	background: linear-gradient(#370f27cb, #370f27eb), url('/client-assets/lantern/street.webp') center / cover;
	padding: 8px;
	box-sizing: border-box;
	border-radius: 16px;
	user-select: none;
}
.stats {
	display: flex;
	justify-content: space-between;
	align-items: center;
	padding: 0 4px 7px;
	font-size: clamp(12px, 4cqi, 17px);
	b { font: bold 1.35em Georgia, serif; }
	strong { color: #ffb845; }
}
.frame {
	padding: 5px;
	border: 2px solid #d99550;
	border-radius: 8px;
	background: repeating-linear-gradient(4deg, #732821, #943828 3px, #651423 5px);
}
.grid {
	position: relative;
	display: grid;
	grid-template-columns: repeat(8, 1fr);
	grid-template-rows: repeat(8, 1fr);
	aspect-ratio: 1;
}
.cell {
	border: 1px solid #8b4636;
	background: #321425;
	box-shadow: inset 0 0 5px #21050e;
}
.lit { background: #f8b550; }
.light {
	display: block;
	position: relative;
	width: 100%;
	height: 100%;
	box-sizing: border-box;
	border: 1px solid #561727;
	border-radius: 42%;
	background: radial-gradient(ellipse at 50% 35%, #ffac70, #ec3624 55%, #880f23 85%);
	box-shadow: inset 0 0 0 1px #ffd385a6;
	&[data-color="2"] { background: radial-gradient(ellipse at 50% 35%, #fff6ac, #ffbd29 55%, #b54309 85%); }
	&[data-color="3"] { background: radial-gradient(ellipse at 50% 35%, #f7c9ff, #b968ec 55%, #541880 85%); }
	&::before, &::after {
		content: '';
		position: absolute;
		inset: 0 28%;
		border-block: clamp(1px, .6cqi, 3px) solid #ffdc85;
	}
	&::after { border: 1px solid #fff2b766; border-radius: 50%; }
}
.ghost { opacity: .6; }
.tray {
	display: flex;
	justify-content: space-around;
	margin-top: 8px;
	button {
		display: grid;
		place-items: center;
		aspect-ratio: 1;
		width: 29%;
		touch-action: none;
		background: #1c081c80;
		border-radius: 10px;
		&[aria-pressed=true] { outline: 2px solid #ffcf76; }
	}
}
.shape { position: relative; }
.drag, .shape { .light { position: absolute; } }
.drag { position: fixed; z-index: 100000; pointer-events: none; opacity: .86; }
.spark, .cheer {
	position: absolute;
	pointer-events: none;
}
.spark {
	width: 12.5%;
	height: 12.5%;
	border-radius: 45%;
	background: #fff5ab;
	box-shadow: 0 0 15px #ffbf29;
	animation: ignite .35s both;
}
.cheer {
	inset: 0;
	animation: peek 1.1s both;
	img { position: absolute; width: 27%; bottom: 0; left: 0; transform-origin: bottom; animation: wave .38s alternate 2; }
	img + img { width: 20%; right: 0; left: auto; animation: none; }
	span { font-size: 22cqi; color: #ffda62; display: block; animation: ignite .75s reverse; }
}
@keyframes peek {
	0%, 100% { opacity: 0; transform: translateY(10%); }
	25%, 75% { opacity: 1; transform: none; }
}
@keyframes wave { to { transform: rotate(-18deg); } }
@keyframes ignite {
	0% { opacity: 0; }
	30% { opacity: 1; }
	100% { opacity: 0; transform: translateY(-50%) scale(.2); }
}
@media (max-height: 510px) {
	@container (min-width: 420px) {
		.play {
			width: min(100%, max(310px, calc((100dvh - 150px) * 1.35)));
			display: grid;
			grid-template-columns: 70% 30%;
		}
		.stats { grid-column: span 2; }
		.tray {
			flex-direction: column;
			align-items: center;
			margin: 0;
			button { width: 70%; }
		}
	}
}
</style>
