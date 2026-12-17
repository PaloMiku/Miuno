<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="[$style.arcade, tiles ? $style.orchard : mines ? $style.meadow : $style.night]">
	<section :class="$style.stage" :aria-label="gameTitle(game)">
		<MkButton v-if="failed" @click="play('resume')">{{ i18n.ts.retry }}</MkButton>
		<MkLoading v-else-if="!board"/>
		<template v-else>
			<div :class="$style.dashboard">
				<div :class="$style.meter">
					<span>{{ mines ? t.time : tiles ? i18n.ts._bubbleGame._score.score : t.attempts }}</span>
					<b>{{ format(board.score || elapsed) }}</b>
					<span v-if="gain" :key="board.revision" :class="$style.gain">+{{ gain }}</span>
				</div>
				<img :key="mood" :class="$style.miu" :src="'/client-assets/arcade/miu-' + mood + '.webp'" alt=""/>
				<div :class="$style.meter">
					<span><i class="ti ti-trophy"></i> {{ t.best }}</span>
					<b>{{ board.best ? format(board.best) : '—' }}</b>
				</div>
			</div>
			<div
				:class="$style.grid" :aria-busy="busy"
				@touchstart.passive="touchStart" @touchend="touchEnd" @contextmenu="contextMenu"
			>
				<button
					v-for="(cell, i) in cells" :key="i" type="button"
					class="_button" :class="[$style.cell, cell < 0 && $style.covered, cell === -3 && $style.bomb]"
					:style="cellStyle(cell)" :aria-label="String(i + 1) + ' ' + label(cell)"
					:disabled="!mines && (tiles || finished || cell === -3 || cell >= 0)"
					@click="select(i, flag)" @contextmenu.prevent="select(i, true)"
				>
					<template v-if="tiles">
						<span v-if="cell" :key="cell" :class="$style.fruit">{{ fruit[Math.log2(cell) - 1] }}<b>{{ cell }}</b></span>
					</template>
					<template v-else-if="mines">
						<span v-if="cell === -1 && sprouts.includes(i)" :class="$style.sprout"></span>
						<span v-else :key="cell" :class="$style.face">{{ label(cell, true) }}</span>
					</template>
					<span v-else :class="[$style.card, cell >= 0 && $style.flipped]">
						<span :class="$style.back"><span>☾</span></span>
						<span :class="$style.front">{{ cell >= 0 ? faces[cell] : '' }}</span>
					</span>
				</button>
			</div>
			<div v-if="finished" role="status" :class="$style.result">
				<b>{{ board.status === 'won' ? t.won : t.lost }}</b>
				<button class="_button" :class="$style.action" :disabled="busy" @click="restart">{{ t.restart }} ↻</button>
			</div>
			<template v-else>
				<div v-if="tiles" :class="$style.collection" aria-hidden="true">
					<span v-for="(icon, i) in fruit" :key="icon" :class="2 ** (i + 1) > highest && $style.missing">{{ icon }}</span>
				</div>
				<div v-else-if="mines" :class="$style.field">
					<span>🚩 {{ flags }} / 10</span>
					<progress :value="cleared" max="71" :aria-label="t.safe"></progress>
					<span>{{ cleared }} / 71</span>
				</div>
				<div v-else :class="$style.collection">
					<span v-for="(icon, i) in faces" :key="icon" :class="!matched.has(i) && $style.missing">{{ icon }}</span>
					<b>{{ matched.size }} / 8</b>
				</div>
				<div :class="$style.controls">
					<button class="_button" :class="$style.tool" :aria-label="i18n.ts._bubbleGame.howToPlay" :title="i18n.ts._bubbleGame.howToPlay" @click="showHelp"><i class="ti ti-help-circle"></i></button>
					<div v-if="tiles" :class="$style.directions">
						<button v-for="(arrow, i) in arrows" :key="arrow" class="_button" :class="$style.tool" @click="move(i)">{{ arrow }}</button>
					</div>
					<button v-else-if="mines" class="_button" :class="$style.action" :aria-pressed="flag" @click="flag = !flag">🚩 {{ t.flag }} <span :class="$style.switch"></span></button>
					<span v-else :class="$style.hint">{{ showingPair ? t.tryAgain : t.findPair }}</span>
					<button class="_button" :class="$style.tool" :title="t.restart" :aria-label="t.restart" :disabled="busy" @click="restart"><i class="ti ti-refresh"></i></button>
				</div>
			</template>
		</template>
	</section>
	<section class="_panel" :class="$style.ranks">
		<div :class="$style.heading">
			<i class="ti ti-trophy"></i>
			<b :title="i18n.ts.ranking">{{ t.top }}</b>
			<button class="_button" :aria-label="i18n.ts.reload" @click="refresh"><i class="ti ti-refresh"></i></button>
		</div>
		<MkButton v-if="rankFailed" @click="refresh">{{ i18n.ts.retry }}</MkButton>
		<MkLoading v-else-if="!ranking"/>
		<div v-else-if="!ranking.length" :class="$style.empty">
			<img src="/client-assets/arcade/miu-sleep.webp" alt="" width="80" height="80"/>
			{{ t.first }}
		</div>
		<div v-for="(entry, i) in ranking" :key="entry.username" :class="[$style.record, entry.username === $i?.username && $style.mine]">
			<b :class="$style.place">{{ i + 1 }}</b>
			<MkA :to="'/@' + entry.username">@{{ entry.username }}</MkA>
			<b>{{ format(entry.best) }}</b>
		</div>
	</section>
</div>
</template>

<script lang="ts" setup>
import { computed, onMounted, onUnmounted, ref } from 'vue';
import { useInterval } from '@@/js/use-interval.js';
import { gameTitle } from './arcade.js';
import type { Game } from './arcade.js';
import type { OperationOutputs } from '../../../../../sdk/typescript/src/miuno.js';
import MkButton from '@/components/MkButton.vue';
import { miunoApi } from '@/utility/misskey-api.js';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import * as os from '@/os.js';

const { game } = defineProps<{ game: Game }>();
const t = i18n.ts._arcade;
const tiles = game === '2048';
const mines = game === 'mines';
const arrows = ['←', '↑', '→', '↓'];
const fruit = ['🍒', '🍓', '🍇', '🍊', '🍎', '🍐', '🍑', '🍍', '🥝', '🍈', '🍉'];
const faces = ['🐱', '🐰', '🐳', '🦊', '🐼', '🐸', '🐥', '🐙'];
const sprouts = [2, 7, 10, 15, 22, 27, 34, 39, 47, 53, 59, 64, 69, 76];
const colors = ['#fff3cd', '#ffdfb5', '#f0ceff', '#ffc16c', '#ffaaa1', '#d5ef9a', '#ffaec8', '#ffe06b', '#92e6b4', '#97e3ed', '#ff8896'];
const board = ref<OperationOutputs['miuno/arcade/play']>();
const ranking = ref<OperationOutputs['miuno/arcade/ranking']>();
const busy = ref(false);
const failed = ref(false);
const rankFailed = ref(false);
const flag = ref(false);
const elapsed = ref(0);
const showingPair = ref(false);
const finished = computed(() => board.value?.status !== 'playing');
const cells = computed(() => {
	const state = board.value;
	if (!state) return [];
	if (showingPair.value || !state.mismatch.length) return state.cells;
	return state.cells.map((v, i) => state.mismatch.includes(i) ? -1 : v);
});
const gain = ref(0);
const highest = computed(() => Math.max(...cells.value));
const cleared = computed(() => cells.value.filter(cell => cell >= 0).length);
const matched = computed(() => new Set(cells.value.filter((cell, i, list) => cell >= 0 && list.indexOf(cell) !== i)));
const mood = computed(() => {
	if (board.value && finished.value) return board.value.status;
	if (showingPair.value) return 'lost';
	return game;
});
const flags = computed(() => cells.value.filter(cell => cell === -2).length);
let started = 0;
let hidePair: number | undefined;
let touch: Touch | undefined;
let rankRequest = 0;
let pendingMove: number | undefined;
let refreshTimer: number | undefined;
let disposed = false;
let dialogOpen = false;

async function showHelp() {
	dialogOpen = true;
	await os.alert({
		type: 'info',
		title: gameTitle(game),
		text: tiles ? t.tilesHelp : mines ? t.minesHelp : t.memoryHelp,
	}).finally(() => {
		dialogOpen = false;
	});
}

function format(value: number) {
	return mines ? (value / 1000).toFixed(3) + ' ' + t.seconds : value.toLocaleString();
}

function label(cell: number, display = false) {
	if (tiles) return String(cell);
	if (cell === -1) return display ? '' : t.hidden;
	if (cell === -2) return '🚩';
	if (cell === -3) return '💣';
	if (!mines) return faces[cell];
	return !cell && display ? '' : String(cell);
}

function cellStyle(cell: number) {
	if (tiles && cell) return { '--fruit': colors[Math.log2(cell) - 1] };
	if (mines && cell > 0) return { color: ['#25509d', '#196237', '#a72930', '#6935a9'][cell - 1] ?? '#933456' };
	return {};
}

async function refresh() {
	const id = ++rankRequest;
	try {
		const result = await miunoApi('miuno/arcade/ranking', { game });
		if (id === rankRequest) {
			ranking.value = result;
			rankFailed.value = false;
		}
	} catch {
		if (id === rankRequest) rankFailed.value = true;
	}
}

async function play(command: 'resume' | 'start' | 'move', action?: number) {
	if (busy.value) return;
	busy.value = true;
	try {
		const state = await miunoApi('miuno/arcade/play', { game, command, revision: board.value?.revision, action });
		if (disposed) return;
		const improved = state.best !== board.value?.best;
		gain.value = tiles && command === 'move' ? Math.max(0, state.score - (board.value?.score ?? 0)) : 0;
		board.value = state;
		failed.value = false;
		elapsed.value = state.elapsed;
		started = performance.now() - state.elapsed;
		if (command === 'start') flag.value = false;
		window.clearTimeout(hidePair);
		showingPair.value = state.mismatch.length > 0;
		if (showingPair.value) hidePair = window.setTimeout(() => {
			showingPair.value = false;
		}, 750);
		if (finished.value || command !== 'move') {
			window.clearTimeout(refreshTimer);
			void refresh();
		} else if (improved && tiles) {
			window.clearTimeout(refreshTimer);
			refreshTimer = window.setTimeout(refresh, 1000);
		}
	} catch {
		failed.value = true;
	} finally {
		busy.value = false;
		const next = pendingMove;
		pendingMove = undefined;
		if (!disposed && next != null) move(next);
	}
}

function move(action: number) {
	if (finished.value || failed.value || showingPair.value) return;
	if (busy.value) {
		pendingMove = action;
		return;
	}
	void play('move', action);
}

async function restart() {
	if (!finished.value) {
		dialogOpen = true;
		const { canceled } = await os.confirm({ type: 'question', text: i18n.ts.areYouSure }).finally(() => {
			dialogOpen = false;
		});
		if (canceled || disposed) return;
	}
	await play('start');
}

function contextMenu(event: MouseEvent) {
	if (!mines) return;
	event.preventDefault();
}

function select(index: number, mark: boolean) {
	if (tiles || (mark && !mines)) return;
	if (mines && cells.value[index] >= 0) return;
	move(mark ? index + 81 : index);
}

function keydown(event: KeyboardEvent) {
	if (dialogOpen || event.defaultPrevented || event.altKey || event.metaKey || event.ctrlKey || finished.value) return;
	if (event.target instanceof HTMLElement && (event.target.isContentEditable || event.target.matches('input, textarea, select'))) return;
	const direction = ['ArrowLeft', 'ArrowUp', 'ArrowRight', 'ArrowDown'].indexOf(event.key);
	if (direction < 0) return;
	event.preventDefault();
	move(direction);
}

function touchStart(event: TouchEvent) {
	if (tiles) touch = event.touches[0];
}

function touchEnd(event: TouchEvent) {
	if (!touch) return;
	const dx = event.changedTouches[0].clientX - touch.clientX;
	const dy = event.changedTouches[0].clientY - touch.clientY;
	touch = undefined;
	if (Math.max(Math.abs(dx), Math.abs(dy)) < 20) return;
	move(Math.abs(dx) > Math.abs(dy) ? (dx < 0 ? 0 : 2) : (dy < 0 ? 1 : 3));
}

if (mines) {
	useInterval(() => {
		if (board.value?.elapsed) elapsed.value = Math.round(performance.now() - started);
	}, 100, { immediate: false, afterMounted: true });
}

onMounted(() => {
	void play('resume');
	if (tiles) window.addEventListener('keydown', keydown);
});

onUnmounted(() => {
	disposed = true;
	window.clearTimeout(refreshTimer);
	window.removeEventListener('keydown', keydown);
	window.clearTimeout(hidePair);
});
</script>

<style module lang="scss">
.arcade {
	display: grid;
	gap: 20px;
	align-items: start;
	margin: auto;
	max-width: 466px;
	font-variant-numeric: tabular-nums;
}

@container (min-width: 700px) {
	.arcade {
		max-width: none;
		grid-template-columns: minmax(0, 1.6fr) minmax(0, 1fr);
	}
}

.orchard {
	--paper: #fff1cf;
	--ink: #633723;
	--trim: #b96c37;
	--rim: #844925;
	--light: #fffaf0;
	--pattern: repeating-linear-gradient(90deg, #e79c3914 0 12px, transparent 12px 24px),
		repeating-linear-gradient(#e79c3914 0 12px, transparent 12px 24px);
}

.meadow {
	--paper: #e5f6d4;
	--ink: #214f3d;
	--trim: #569367;
	--rim: #346446;
	--light: #f6ffea;
	--pattern: radial-gradient(#609c4e26 1.5px, transparent 2px) 0 0 / 16px 16px;
}

.night {
	--paper: #423460;
	--ink: #fff1cd;
	--trim: #9b7ec9;
	--rim: #302449;
	--light: #5d4a80;
	--pattern: radial-gradient(#fff8cc66 1px, transparent 1.5px) 0 0 / 41px 41px,
		radial-gradient(#d5baff55 1px, transparent 2px) 12px 9px / 67px 67px;
}

.stage {
	container-type: inline-size;
	background: var(--pattern), var(--paper);
	border-radius: 28px;
	border: 2px solid var(--trim);
	box-shadow: inset 0 0 0 4px #ffffff35, 0 4px var(--rim);
	padding: clamp(9px, 2cqi, 16px);
	color: var(--ink);
	min-width: 0;
}

.dashboard {
	display: grid;
	align-items: center;
	grid-template-columns: 1fr 26% 1fr;
	gap: 2%;
	margin-bottom: -2cqi;
}

.meter {
	position: relative;
	display: grid;
	text-align: center;
	background: var(--light);
	border-radius: 16px;
	padding: 1.8cqi 0;
	box-shadow: 0 2px var(--trim);
	font-size: clamp(11px, 3.3cqi, 14px);
	font-weight: bold;
	line-height: 1.35;

	b { font-size: 5.4cqi; overflow-wrap: anywhere; }
}

.miu {
	display: block;
	width: 100%;
	position: relative;
	z-index: 1;
	filter: drop-shadow(0 2px 1px #37203930);
}

.grid {
	position: relative;
	display: grid;
	grid-template-columns: repeat(4, minmax(0, 1fr));
	gap: 1.65cqi;
	user-select: none;
	touch-action: manipulation;
	border-radius: 4cqi;
}

.cell {
	position: relative;
	display: grid;
	place-items: center;
	width: 100%;
	min-width: 0;
	aspect-ratio: 1;
	line-height: 1;
	font-weight: 800;
	border-radius: 2.5cqi;
	-webkit-tap-highlight-color: transparent;
	&:focus-visible { outline: 3px solid #ff9145; z-index: 2; }
}

.orchard .grid {
	touch-action: none;
	padding: 2.6cqi;
	background: repeating-linear-gradient(0deg, #ffffff09 0 3px, transparent 3px 9px), #bf7845;
	box-shadow: inset 0 3px #e79e61, 0 4px var(--rim);
}

.orchard .cell {
	background: #9e5b35;
	box-shadow: inset 0 3px #71381955;
}

.fruit {
	position: absolute;
	inset: 0 0 3px;
	display: grid;
	place-content: center;
	gap: 0.8cqi;
	font-size: 10.5cqi;
	background: var(--fruit);
	border-radius: inherit;
	box-shadow: inset 0 3px #ffffff75, 0 3px color-mix(in srgb, var(--fruit) 70%, #814432);
	b { font-size: 5cqi; }
}

.meadow .grid {
	grid-template-columns: repeat(9, minmax(0, 1fr));
	background: #e8cd9b;
	gap: 0;
	padding: 1.2cqi;
	border: 1.35cqi solid var(--rim);
	box-shadow: 0 3px #24412d;
}

.meadow .cell {
	font-size: 5.4cqi;
	border-radius: 1.25cqi;
	&:nth-child(even) { background: #f5ddb4; }
	&.covered {
		background: #9dd86b;
		box-shadow: inset 0 -1cqi #539953, inset 0 0.6cqi #ffffff42;
		border: 0.3cqi solid #478340;
		&:nth-child(even) { background: #84c661; }
	}
	&.bomb { background: #ff9882; }
}

.sprout {
	display: flex;
	&::before, &::after {
		content: '';
		width: 1.7cqi;
		height: 2.2cqi;
		border-radius: 0 100%;
		background: #548f4188;
	}
	&::after { transform: scaleX(-1) translateY(-0.7cqi); }
}

.night .grid {
	padding: 2cqi;
	background: #2c214a;
	box-shadow: inset 0 0 0 2px #bc97de88;
}

.night .cell { perspective: 550px; }
.card, .front, .back {
	position: absolute;
	inset: 0;
	display: grid;
	place-items: center;
	border-radius: inherit;
}

.card {
	transform-style: preserve-3d;
	&.flipped { transform: rotateY(180deg); }
}

.front, .back {
	backface-visibility: hidden;
	border: 0.55cqi solid #f9daac;
}

.back {
	background: radial-gradient(circle, #926bbd, #694798);
	color: #ffe5ad;
	font-size: 11cqi;
	box-shadow: inset 0 0 0 0.8cqi #745295, inset 0 0 0 1.05cqi #e5bfff;
	span { transform: rotate(-35deg); }
	&::before, &::after {
		content: '✦';
		position: absolute;
		font-size: 3.6cqi;
	}
	&::before { top: 11%; right: 13%; }
	&::after { bottom: 11%; left: 13%; }
}

.front {
	transform: rotateY(180deg);
	background: #fff4df;
	font-size: 12cqi;
}

.controls, .directions, .collection, .field, .result, .heading, .record, .action {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 1.6cqi;
}

.collection, .field {
	margin: 4.5cqi 1cqi 3cqi;
	min-height: 7cqi;
	font-size: 5.5cqi;
	font-weight: bold;
	b { font-size: 4cqi; }
}

.missing {
	filter: grayscale(1);
	opacity: 0.45;
	transform: scale(0.82);
}

.field {
	font-size: 4cqi;
	progress { flex: 1; width: 0; accent-color: #418854; }
}

.tool, .action {
	display: inline-flex;
	justify-content: center;
	align-items: center;
	min-height: max(36px, 10cqi);
	background: var(--light);
	color: var(--ink);
	box-shadow: 0 3px var(--trim);
	font-weight: bold;
	&:active { transform: translateY(2px); box-shadow: none; }
}

.tool {
	border-radius: 50%;
	width: max(36px, 10cqi);
	font-size: max(18px, 5cqi);
}

.directions .tool {
	border-radius: 3cqi;
	width: 12.5cqi;
	font-size: 6cqi;
}

.action {
	padding: 0 4cqi;
	border-radius: 24px;
	font-size: 4cqi;
}

.switch {
	border-radius: 20px;
	width: 8cqi;
	background: #c1cbbf;
	padding: 0.6cqi;
	&::after {
		content: '';
		display: block;
		background: white;
		width: 4cqi;
		height: 4cqi;
		border-radius: 50%;
	}
}

.action[aria-pressed=true] {
	background: var(--rim);
	color: white;
	.switch { background: #8ace61; }
	.switch::after { transform: translateX(100%); }
}

.hint { font-size: 4cqi; }
.result { margin: 5cqi 2cqi 1cqi; font-size: 5cqi; }

.ranks {
	container-type: inline-size;
	padding: 16px;
	border-radius: 20px;
}

.heading {
	gap: 8px;
	margin-bottom: 12px;
	> i { color: var(--trim); font-size: 1.4em; }
	button { margin-left: auto; padding: 7px; }
}

.record {
	padding: 9px 6px;
	gap: 10px;
	border-radius: 12px;
	font-size: 0.92em;

	a {
		margin-right: auto;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	> b { white-space: nowrap; }
	&:nth-child(2) .place { background: #ffdc75; color: #74430b; }
	&:nth-child(3) .place { background: #d7deea; color: #43546b; }
	&:nth-child(4) .place { background: #fac5a2; color: #773818; }
}

.place {
	display: grid;
	place-items: center;
	flex: 0 0 26px;
	height: 26px;
	border-radius: 50%;
}

.mine { background: color-mix(in srgb, var(--trim) 14%, transparent); }
.empty {
	display: grid;
	justify-items: center;
	gap: 10px;
	padding: 14px 0;
	font-size: 0.9em;
}

.gain {
	position: absolute;
	right: 0;
	top: 20%;
	background: var(--ink);
	color: var(--paper);
	border-radius: 15px;
	padding: 2px 8px;
	opacity: 0;
}

@media (hover: hover) {
	.cell:not(:disabled):hover, .action:hover, .tool:hover { filter: brightness(1.08); }
}

@media (prefers-reduced-motion: no-preference) {
	.card { transition: transform 220ms ease; }
	.switch::after { transition: transform 150ms; }
	.face, .fruit, .miu, .result { animation: appear 210ms ease-out; }
	.gain { animation: float 650ms ease-out; }
}

@keyframes appear {
	from { transform: scale(0.78); }
	65% { transform: scale(1.06); }
}

@keyframes float {
	from { opacity: 1; }
	to { transform: translateY(-25px); opacity: 0; }
}
</style>
