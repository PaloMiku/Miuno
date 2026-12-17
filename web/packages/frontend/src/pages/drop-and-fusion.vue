<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<Transition
	:enterActiveClass="$style.transition_zoom_enterActive"
	:leaveActiveClass="$style.transition_zoom_leaveActive"
	:enterFromClass="$style.transition_zoom_enterFrom"
	:leaveToClass="$style.transition_zoom_leaveTo"
	:moveClass="$style.transition_zoom_move"
	mode="out-in"
>
	<div v-if="!gameStarted" :class="$style.lobby">
		<section :class="$style.stage">
			<img src="/client-assets/drop-and-fusion/logo.png" :alt="i18n.ts.bubbleGame" width="1000" height="500"/>
		</section>
		<div :class="$style.columns">
			<section :class="$style.panel">
				<div :class="$style.heading">
					<i class="ti ti-device-gamepad"></i>
					<b>{{ i18n.ts.bubbleGame }}</b>
				</div>
				<div :class="$style.modes" role="radiogroup">
					<button
						v-for="mode in gameModeDef" :key="mode.value" type="button"
						class="_button" :class="[$style.mode, gameMode === mode.value && $style.active]"
						role="radio" :aria-checked="gameMode === mode.value"
						@click="gameMode = mode.value"
					>
						{{ mode.label }}
					</button>
				</div>
				<button type="button" class="_button" :class="$style.start" @click="start">
					<i class="ti ti-player-play"></i>
					{{ i18n.ts.start }}
				</button>
				<div :class="$style.sound">
					<div><i class="ti ti-music"></i> {{ i18n.ts.soundWillBePlayed }}</div>
					<button
						type="button" class="_button" :class="$style.toggle"
						:aria-pressed="mute" @click="mute = !mute"
					>
						<span :class="$style.switch"></span>
						{{ i18n.ts.mute }}
					</button>
				</div>
			</section>

			<section :class="$style.panel">
				<div :class="$style.heading">
					<i class="ti ti-trophy"></i>
					<b>{{ i18n.tsx.lastNDays({ n: 7 }) }} {{ i18n.ts.ranking }}</b>
					<span :class="$style.tag">{{ gameMode.toUpperCase() }}</span>
				</div>
				<div v-if="ranking" :class="$style.records">
					<div v-if="!ranking.length" :class="$style.empty">
						<img src="/client-assets/arcade/miu-sleep.webp" alt="" width="80" height="80"/>
					</div>
					<div v-for="(r, i) in ranking" :key="r.id" :class="$style.record">
						<b :class="$style.place">{{ i + 1 }}</b>
						<MkAvatar v-if="r.user" :link="true" :class="$style.avatar" :user="r.user"/>
						<MkUserName v-if="r.user" :user="r.user" :nowrap="true"/>
						<b :class="$style.score">{{ r.score.toLocaleString() }} {{ getScoreUnit(gameMode) }}</b>
					</div>
				</div>
				<div v-else :class="$style.empty">{{ i18n.ts.loading }}</div>
			</section>

			<section :class="$style.panel">
				<div :class="$style.heading">
					<i class="ti ti-help-circle"></i>
					<b>{{ i18n.ts._bubbleGame.howToPlay }}</b>
				</div>
				<ol :class="$style.help">
					<li>{{ i18n.ts._bubbleGame._howToPlay.section1 }}</li>
					<li>{{ i18n.ts._bubbleGame._howToPlay.section2 }}</li>
					<li>{{ i18n.ts._bubbleGame._howToPlay.section3 }}</li>
				</ol>
			</section>

			<section :class="[$style.panel, $style.credit]">
				<div :class="$style.heading">
					<i class="ti ti-heart"></i>
					<b>Credit</b>
				</div>
				<div>Ai-chan illustration: @poteriri@misskey.io</div>
				<div>BGM: @ys@misskey.design</div>
			</section>
		</div>
	</div>
	<XGame v-else :gameMode="gameMode" :mute="mute" @end="onGameEnd"/>
</Transition>
</template>

<script lang="ts" setup>
import { ref, watch } from 'vue';
import * as Misskey from 'misskey-js';
import XGame from './drop-and-fusion.game.vue';
import { definePage } from '@/page.js';
import { i18n } from '@/i18n.js';
import { useMkSelect } from '@/composables/use-mkselect.js';
import { misskeyApiGet } from '@/utility/misskey-api.js';

const {
	model: gameMode,
	def: gameModeDef,
} = useMkSelect({
	items: [
		{ label: 'NORMAL', value: 'normal' },
		{ label: 'SQUARE', value: 'square' },
		{ label: 'YEN', value: 'yen' },
		{ label: 'SWEETS', value: 'sweets' },
		//{ label: 'SPACE', value: 'space' },
	],
	initialValue: 'normal',
});
const gameStarted = ref(false);
const mute = ref(false);
const ranking = ref<Misskey.entities.BubbleGameRankingResponse | null>(null);

watch(gameMode, async () => {
	ranking.value = await misskeyApiGet('bubble-game/ranking', { gameMode: gameMode.value });
}, { immediate: true });

function getScoreUnit(gameMode: string) {
	return gameMode === 'normal' ? 'pt' :
		gameMode === 'square' ? 'pt' :
		gameMode === 'yen' ? '円' :
		gameMode === 'sweets' ? 'kcal' :
		gameMode === 'space' ? 'pt' :
		'' as never;
}

async function start() {
	gameStarted.value = true;
}

function onGameEnd() {
	gameStarted.value = false;
}

definePage(() => ({
	title: i18n.ts.bubbleGame,
	icon: 'ti ti-device-gamepad',
}));
</script>

<style lang="scss" module>
.transition_zoom_move,
.transition_zoom_enterActive,
.transition_zoom_leaveActive {
	transition: opacity 0.5s cubic-bezier(0,.5,.5,1), transform 0.5s cubic-bezier(0,.5,.5,1) !important;
}
.transition_zoom_enterFrom,
.transition_zoom_leaveTo {
	opacity: 0;
	transform: scale(0.8);
}

.lobby {
	--paper: #e8f5ff;
	--ink: #204a6b;
	--trim: #4b9bc9;
	--rim: #2f6e98;
	--light: #f7fcff;
	--pattern: radial-gradient(circle, #ffffff80 29%, #79c6ec33 30% 33%, transparent 34%) 0 0 / 46px 46px,
		radial-gradient(circle, #8fd2f04d 15%, transparent 16%) 18px 20px / 46px 46px;
	container-type: inline-size;
	max-width: 720px;
	margin: auto;
	color: var(--ink);
	font-variant-numeric: tabular-nums;
	user-select: none;
}

.stage {
	display: grid;
	place-items: center;
	padding: clamp(12px, 4cqi, 26px);
	border-radius: 24px;
	border: 2px solid var(--trim);
	background: var(--pattern), var(--paper);
	box-shadow: inset 0 0 0 4px #ffffff55;

	img {
		display: block;
		width: min(100%, 420px);
		height: auto;
	}
}

.columns {
	display: grid;
	gap: 16px;
	margin-top: 16px;
}

@container (min-width: 560px) {
	.columns {
		grid-template-columns: repeat(2, minmax(0, 1fr));
		align-items: start;
	}
}

.panel {
	padding: 16px;
	border-radius: 20px;
	border: 2px solid color-mix(in srgb, var(--trim) 62%, var(--paper));
	background: var(--pattern), var(--paper);
	box-shadow: inset 0 0 0 3px #ffffff66;
}

.heading {
	display: flex;
	align-items: center;
	gap: 8px;
	margin-bottom: 12px;
	font-size: 1.05em;

	i { color: var(--trim); font-size: 1.3em; }
}

.tag {
	margin-left: auto;
	padding: 3px 9px;
	border-radius: 999px;
	background: var(--trim);
	color: white;
	font-size: 0.75em;
	font-weight: bold;
}

.modes {
	display: grid;
	grid-template-columns: repeat(2, minmax(0, 1fr));
	gap: 8px;
	margin-bottom: 12px;
}

.mode {
	min-height: max(36px, 8cqi);
	padding: 6px 12px;
	border-radius: 14px;
	background: var(--light);
	color: var(--ink);
	font-weight: bold;
	font-size: 0.9em;
	box-shadow: 0 3px var(--trim);
	&:active { transform: translateY(2px); box-shadow: none; }
}

.active {
	background: var(--trim);
	color: white;
	box-shadow: 0 3px var(--rim);
}

.start {
	display: flex;
	justify-content: center;
	align-items: center;
	gap: 8px;
	width: 100%;
	min-height: max(42px, 10cqi);
	border-radius: 999px;
	background: var(--trim);
	color: white;
	font-size: 1.05em;
	font-weight: bold;
	box-shadow: 0 3px var(--rim);
	&:active { transform: translateY(2px); box-shadow: none; }
	i { font-size: 1.2em; }
}

.sound {
	display: flex;
	justify-content: space-between;
	align-items: center;
	flex-wrap: wrap;
	gap: 8px;
	margin-top: 14px;
	padding-top: 12px;
	border-top: 2px dashed color-mix(in srgb, var(--trim) 35%, transparent);
	font-size: 0.88em;
}

.toggle {
	display: inline-flex;
	align-items: center;
	gap: 8px;
	padding: 6px 10px;
	border-radius: 999px;
	background: var(--light);
	color: var(--ink);
	font-weight: bold;
	box-shadow: 0 3px var(--trim);
	&:active { transform: translateY(2px); box-shadow: none; }
}

.switch {
	position: relative;
	display: block;
	width: 8cqi;
	min-width: 30px;
	max-width: 40px;
	height: 4cqi;
	min-height: 16px;
	max-height: 20px;
	border-radius: 999px;
	background: #c1cbbf;
	padding: 0.6cqi;
	&::after {
		content: '';
		display: block;
		background: white;
		width: calc(50% - 0.3cqi);
		aspect-ratio: 1;
		border-radius: 50%;
	}
}

.toggle[aria-pressed=true] {
	.switch { background: var(--trim); }
	.switch::after { transform: translateX(100%); }
}

.records {
	display: grid;
	gap: 2px;
}

.record {
	display: flex;
	align-items: center;
	gap: 10px;
	padding: 7px 6px;
	border-radius: 12px;
	font-size: 0.92em;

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
	background: var(--light);
}

.avatar {
	width: 24px;
	height: 24px;
	flex: none;
}

.score {
	margin-left: auto;
	white-space: nowrap;
}

.empty {
	display: grid;
	justify-items: center;
	gap: 8px;
	padding: 12px 0;
	font-size: 0.9em;
}

.help {
	margin: 0;
	padding-left: 1.4em;
	line-height: 1.55;
	font-size: 0.92em;
	li + li { margin-top: 4px; }
}

.credit {
	font-size: 0.85em;
	line-height: 1.6;
}

@media (hover: hover) {
	.mode:hover, .start:hover, .toggle:hover { filter: brightness(1.05); }
}

@media (prefers-reduced-motion: no-preference) {
	.switch::after { transition: transform 150ms; }
}
</style>
