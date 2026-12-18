<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="miu" :class="{ session }">
	<input
		type="range"
		:aria-label="t('miuPosition')"
		:value="position"
		@pointerdown.left="press"
		@pointercancel="pressed = null"
		@input="move"
		@change="save"
		@pointerup="release"
		@keydown.enter.prevent="play"
		@keydown.space.prevent="play"
	/>
	<svg ref="face" class="face" :class="mood" :style="{ left: position + '%', translate: -position + '% 0' }" aria-hidden="true" viewBox="0 0 160 128">
		<defs>
			<linearGradient :id="`${id}-hair`" x2="0" y2="1">
				<stop stop-color="#f7edff"/>
				<stop offset=".5" stop-color="#d8c4fa"/>
				<stop offset="1" stop-color="#a28aca"/>
			</linearGradient>
			<linearGradient :id="`${id}-iris`" x2="0" y2="1">
				<stop stop-color="#392249"/>
				<stop offset=".6" stop-color="#8753b1"/>
				<stop offset="1" stop-color="#f4bafa"/>
			</linearGradient>
			<path :id="`${id}-star`" fill="#ffdc88" stroke-width="2" d="M0-9 3-3 10-2 5 3 6 10 0 6-6 10-5 3-10-2-3-3Z"/>
			<g :id="`${id}-arm`">
				<path fill="#46365c" d="M60 116H16Q18 98 39 96Z"/>
				<path fill="#fff8ff" d="M30 118Q24 98 47 102L61 111V118Z"/>
				<path fill="#e3d8f4" d="M39 118Q37 108 45 103L54 106 49 119Z"/>
				<path fill="#fff0e7" d="M47 116C47 101 69 101 70 116Q71 125 59 125T47 116Z"/>
				<path stroke="#edb5af" stroke-width="2" d="M54 121v-3m7 4v-3"/>
			</g>
		</defs>
		<g v-if="mood === 'sleeping'" class="snore" stroke="#684b8d" stroke-width="5" stroke-linejoin="round" stroke-linecap="round" fill="none">
			<path d="M124 26h10l-10 11h10M139 6h14l-14 14h14"/>
		</g>
		<g v-else-if="mood === 'thinking'" fill="#a179d5" stroke="#fff" stroke-width="1.5">
			<circle v-for="i in 3" :key="i" class="dot" :style="{ animationDelay: i * 160 + 'ms' }" :cx="102 + i * 16" cy="19" r="6"/>
		</g>
		<g stroke="#452e51" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round">
			<path :fill="`url(#${id}-hair)`" d="M28 68C27 101-9 91 8 116Q6 110 14 108Q7 123 47 116H120Q148 123 146 107Q154 110 151 117C169 97 131 96 132 66Z"/>
			<path fill="#4e386a" d="M27 117Q80 72 133 117Z"/>
			<path fill="#fff0e7" d="M27 70C27 26 132 26 132 70Q132 111 80 111T27 70Z"/>
			<g v-for="x in [55, 105]" :key="x" :transform="`translate(${x} 82)`">
				<g :transform="x === 55 ? undefined : 'scale(-1 1)'">
					<ellipse cx="-12" cy="12" rx="9" ry="4.5" fill="#ffacb3" stroke="none"/>
					<path d="M-14 10l-2 4m7-4-2 4" stroke="#f48497" stroke-width="1.5"/>
				</g>
				<path v-if="mood === 'sleeping'" d="M-11 2Q0 12 11 2" stroke-width="5" fill="none"/>
				<path v-else-if="reaction === 'joy' || (reaction === 'wink' && x === 55)" d="M-10 3Q0-12 10 3" stroke-width="5" fill="none"/>
				<g v-else :class="{ blink: !reaction }">
					<ellipse rx="13" ry="15" fill="white" stroke="none"/>
					<g class="pupil">
						<ellipse :rx="reaction === 'surprise' ? 6 : 9" :ry="reaction === 'surprise' ? 8 : 12" :fill="`url(#${id}-iris)`" stroke-width="2"/>
						<g fill="white" stroke="none">
							<circle cx="-3" cy="-5" r="3.6"/>
							<circle cx="4" cy="5" r="2"/>
						</g>
					</g>
					<path :transform="x === 55 ? undefined : 'scale(-1 1)'" d="M-12-8Q-2-19 12-9Q0-14-10-3L-16-11Z" fill="#432944"/>
				</g>
			</g>
			<ellipse v-if="mood === 'sleeping'" cx="80" cy="98" rx="3" ry="3.5" fill="#f6adac" stroke-width="2"/>
			<path v-else-if="mood === 'thinking'" d="M76 96Q81 93 86 96" fill="none" stroke-width="3"/>
			<ellipse v-else-if="reaction === 'surprise'" cx="80" cy="97" rx="4" ry="5" fill="#fa98a6" stroke-width="2.5"/>
			<path v-else-if="reaction || mood === 'replying'" class="smile" d="M71 92Q80 94 89 92Q80 113 71 92Z" fill="#ff939e" stroke-width="2.5"/>
			<path v-else d="M73 94Q76 99 80 94Q84 99 87 94" fill="none" stroke-width="2.6"/>
			<path :fill="`url(#${id}-hair)`" d="M74 26C31-2 118-7 103 17C103 3 54 9 81 25C121 19 146 54 128 86Q128 99 115 105Q125 91 119 65Q114 72 105 72Q110 59 99 48Q99 62 87 70Q88 62 81 56Q77 65 82 72Q61 66 62 48Q55 64 42 68L43 60Q29 84 44 105Q26 99 26 82L19 87Q14 28 74 26Z"/>
			<path d="M33 48Q48 30 68 32M85 31Q102 30 113 42" stroke="#fff9ff" stroke-width="5" fill="none"/>
			<path d="M72 36Q66 47 74 59M86 37Q94 44 92 54" stroke="#b09ad3" stroke-width="2" fill="none"/>
			<path d="M34 51l13 6m-16 1 13 6" stroke-width="5"/>
			<path d="M34 51l13 6m-16 1 13 6" stroke="#fff" stroke-width="2"/>
			<g :fill="`url(#${id}-hair)`" stroke-width="2.5">
				<path d="M113 35Q132 38 128 55Q114 52 113 35Z"/>
				<path d="M128 48Q142 60 127 71Q120 58 128 48Z"/>
				<path d="M120 61Q139 67 130 80Q116 76 120 61Z"/>
			</g>
			<path fill="#624280" d="M130 79Q163 56 149 88L155 100Q143 101 131 89L137 107 121 99Z"/>
			<use :href="`#${id}-star`" transform="translate(130 83) scale(.8)"/>
			<use :href="`#${id}-star`" transform="translate(80 112) scale(.85)"/>
			<use :href="`#${id}-arm`"/>
			<use :href="`#${id}-arm`" transform="translate(160) scale(-1 1)"/>
		</g>
	</svg>
</div>
</template>

<script lang="ts" setup>
import { computed, onMounted, onUnmounted, ref, useId, watch } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { setMiuPosition, useSettings } from '../../services/settings.js';

const props = defineProps<{ session: boolean, phase?: 'thinking' | 'replying' | null }>();
const id = useId();
const t = useTranslate();
const face = ref<SVGSVGElement>();
const saved = useSettings((state) => state.miuPosition);
const draft = ref<number | null>(null);
const position = computed(() => draft.value ?? saved.value ?? (props.session ? 95 : 50));
let pressed: number | null = null;

function press(event: PointerEvent) {
	pressed = event.pointerId;
}

function release(event: PointerEvent) {
	if (pressed !== event.pointerId) return;
	pressed = null;
	play();
}

function move(event: Event) {
	pressed = null;
	draft.value = (event.currentTarget as HTMLInputElement).valueAsNumber;
}

function save(event: Event) {
	reset();
	setMiuPosition((event.currentTarget as HTMLInputElement).valueAsNumber);
	draft.value = null;
}

const reactions = ['wink', 'joy', 'surprise'] as const;
const reaction = ref<typeof reactions[number] | null>(null);
const sleeping = ref(false);
const mood = computed(() => reaction.value ?? props.phase ?? (sleeping.value ? 'sleeping' : null));
const idleDelay = 90_000;
let sleepTimer: number | undefined;

function wake() {
	sleeping.value = false;
	window.clearTimeout(sleepTimer);
	if (props.phase) return;
	sleepTimer = window.setTimeout(() => {
		sleeping.value = true;
	}, idleDelay);
}

watch(() => props.phase, wake);

let next = 0;
let timer: number | undefined;

function play() {
	reaction.value = reactions[next];
	next = (next + 1) % reactions.length;
	window.clearTimeout(timer);
	timer = window.setTimeout(() => {
		reaction.value = null;
	}, 1100);
}

function follow(event: PointerEvent) {
	wake();
	if (!face.value || event.pointerType === 'touch') return;
	const rect = face.value.getBoundingClientRect();
	const dx = event.clientX - rect.left - rect.width / 2;
	const dy = event.clientY - rect.top - rect.height * 82 / 128;
	const distance = Math.max(40, Math.hypot(dx, dy));
	face.value.style.setProperty('--gaze', `${3.5 * dx / distance}px ${2.5 * dy / distance}px`);
}

function reset() {
	face.value?.style.removeProperty('--gaze');
}

const activityEvents = ['keydown', 'pointerdown', 'wheel', 'touchmove', 'input'] as const;

onMounted(() => {
	wake();
	for (const event of activityEvents) {
		window.addEventListener(event, wake, { passive: true, capture: true });
	}
	window.addEventListener('pointermove', follow);
	window.addEventListener('blur', reset);
	window.document.addEventListener('pointerleave', reset);
});

onUnmounted(() => {
	window.clearTimeout(sleepTimer);
	for (const event of activityEvents) {
		window.removeEventListener(event, wake, true);
	}
	window.clearTimeout(timer);
	window.removeEventListener('pointermove', follow);
	window.removeEventListener('blur', reset);
	window.document.removeEventListener('pointerleave', reset);
});
</script>

<style scoped>
.miu {
	--size: 108px;
	position: relative;
	z-index: 1;
	flex: none;
	width: 100%;
	height: calc(var(--size) * 0.8);
	margin-bottom: calc(var(--size) / -16);
	pointer-events: none;
}

.session { --size: 76px; }

@media (max-height: 540px) {
	.miu { --size: 60px; }
}

input {
	appearance: none;
	direction: ltr;
	width: 100%;
	height: 100%;
	margin: 0;
	padding: 0;
	border: none;
	background: transparent;
	touch-action: pan-y;
}

@media (pointer: coarse) {
	input {
		pointer-events: auto;
		touch-action: none;
	}
}

input::-webkit-slider-thumb {
	appearance: none;
	width: var(--size);
	height: calc(var(--size) * 0.8);
	background: transparent;
	pointer-events: auto;
	cursor: grab;
}

input::-moz-range-thumb {
	width: var(--size);
	height: calc(var(--size) * 0.8);
	border: none;
	background: transparent;
	pointer-events: auto;
	cursor: grab;
}

.face {
	position: absolute;
	top: 0;
	width: var(--size);
	transform-origin: 50% 92%;
}

.pupil { translate: var(--gaze, 0 0); }

.thinking .pupil { translate: 2px -2.5px; }
.sleeping { transform: scaleY(.78); }
.replying .smile { transform-origin: 80px 93px; }

@media (prefers-reduced-motion: no-preference) {
	.thinking { animation: ponder 3s ease-in-out infinite; }
	.dot { animation: pulse 1.3s ease-in-out infinite; }
	.replying { animation: nod 1.6s ease-in-out infinite; }
	.replying .smile { animation: talk .65s ease-in-out infinite; }
	.sleeping { animation: breathe 3.8s ease-in-out infinite; }
	.snore { animation: drift 3.8s ease-in-out infinite; }
	.pupil { transition: translate 90ms ease-out; }
	.blink { animation: blink 5s infinite; }
	.wink { animation: tilt 850ms ease-in-out; }
	.joy { animation: bounce 750ms ease-out; }
	.surprise { animation: shiver 550ms ease-out; }
}

@keyframes blink {
	0%, 92%, 96%, 100% { transform: scaleY(1); }
	94% { transform: scaleY(.08); }
}

@keyframes tilt {
	35%, 65% { transform: rotate(-10deg); }
}

@keyframes bounce {
	15%, 60% { transform: scale(1.04, .92); }
	38% { transform: translateY(-15%); }
	80% { transform: translateY(-6%); }
}

@keyframes shiver {
	20%, 60% { transform: rotate(5deg) scale(1.08); }
	40%, 80% { transform: rotate(-5deg); }
}
@keyframes ponder {
	50% { transform: rotate(-6deg); }
}

@keyframes pulse {
	50% { opacity: .3; transform: translateY(-5px); }
}

@keyframes nod {
	50% { transform: scaleY(.96); }
}

@keyframes talk {
	25%, 75% { transform: scaleY(.3); }
	50% { transform: scaleY(.85); }
}

@keyframes breathe {
	50% { transform: scaleY(.82); }
}

@keyframes drift {
	50% { opacity: .45; transform: translateY(-6px); }
}
</style>
