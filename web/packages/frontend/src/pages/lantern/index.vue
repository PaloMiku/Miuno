<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<div :class="$style.wrap">
		<div :class="$style.top">
			<MkA to="/games">‹ {{ i18n.ts._arcade.gamesTitle }}</MkA>
			<button class="_button" @click="help">{{ t.rules }} <i class="ti ti-help"></i></button>
		</div>
		<template v-if="game">
			<Board v-if="!game.finished" :game="game" :best="best" @finish="finish"/>
			<div v-else :class="$style.result">
				<h1>{{ t.result }}</h1>
				<p v-if="game.mode === 'daily'">{{ t.daily }} · {{ game.day }}</p>
				<strong>{{ game.score }}</strong>
				<p v-if="record">{{ t.record }}</p>
				<p>{{ t.combo }} ×{{ game.peak }} · {{ t.lines }} {{ game.total }}</p>
				<p>{{ saved ? t.best + ' ' + best : t.storage }}</p>
				<button class="_button" :disabled="busy" @click="start(game.mode)">{{ t.again }}</button>
				<button class="_button" :disabled="busy" @click="game = null">{{ t.back }}</button>
			</div>
		</template>
		<div v-else :class="$style.street">
			<h1><small>{{ t.season }}</small>{{ t.title }}</h1>
			<img :class="$style.miu" src="/client-assets/lantern/miu.webp" alt="Miu"/>
			<img :class="$style.lumi" src="/client-assets/lantern/lumi.webp" alt="Lumi"/>
			<div :class="$style.actions">
				<button class="_button" :disabled="busy" @click="start('normal')">{{ t.start }}</button>
				<button class="_button" :disabled="busy" @click="start('daily')">{{ t.daily }}</button>
			</div>
		</div>
		<div v-if="$i && (!game || game.finished)" :class="$style.reward" aria-live="polite">
			<MkAvatar :user="$i" :decorations="[{ url: '/client-assets/lantern/frame.svg', angle: 0, flipH: false, offsetX: 0, offsetY: 0 }]" forceShowDecoration style="width: 52px; height: 52px; flex: none;"/>
			<span v-if="!game">{{ t.reward }}</span>
			<span v-else-if="game.claimed && game.owned">{{ t.unlocked }} · <MkA class="_link" to="/settings/avatar-decoration">{{ t.equip }}</MkA></span>
			<span v-else-if="game.claiming">{{ i18n.ts.loading }}</span>
			<button v-else class="_button _link" @click="claim(game)">{{ game.owned ? t.saveFailed : t.claimFailed }}</button>
		</div>
		<section class="_panel" :class="$style.ranks">
			<div :class="$style.heading">
				<i class="ti ti-trophy"></i>
				<b>{{ t.ranking }}</b>
				<button class="_button" :aria-label="i18n.ts.reload" @click="refresh"><i class="ti ti-refresh"></i></button>
			</div>
			<MkButton v-if="rankFailed" @click="refresh">{{ i18n.ts.retry }}</MkButton>
			<MkLoading v-else-if="!ranking"/>
			<div v-else-if="!ranking.length" :class="$style.empty">{{ t.noRanking }}</div>
			<div v-for="(entry, i) in ranking" :key="entry.username" :class="[$style.record, entry.user?.id != null && entry.user.id === $i?.id && $style.mine]">
				<b :class="$style.place">{{ i + 1 }}</b>
				<MkAvatar v-if="entry.user" :link="true" :class="$style.avatar" :user="entry.user"/>
				<MkUserName v-if="entry.user" :user="entry.user" :nowrap="true"/>
				<span v-else>@{{ entry.username }}</span>
				<b :class="$style.score">{{ entry.best.toLocaleString() }}</b>
			</div>
		</section>
	</div>
</PageWithHeader>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue';
import Board from './board.vue';
import { round } from './game.js';
import type { Mode, Round } from './game.js';
import type { OperationOutputs } from '../../../../../../sdk/typescript/src/miuno.js';
import MkButton from '@/components/MkButton.vue';
import { $i } from '@/i.js';
import { miLocalStorage } from '@/local-storage.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { i18n } from '@/i18n.js';
import * as os from '@/os.js';
import { definePage } from '@/page.js';
import { useRouter } from '@/router.js';

const t = i18n.ts._lantern;
const router = useRouter();
const game = ref<Round | null>(null);
const best = ref(0);
const record = ref(false);
const saved = ref(true);
const busy = ref(false);
const ranking = ref<OperationOutputs['miuno/lantern/ranking']>();
const rankFailed = ref(false);
let key: `lantern:${string}`;
let rankRequest = 0;

function beforeUnload(event: BeforeUnloadEvent) {
	if (game.value && !game.value.finished) event.preventDefault();
}

window.addEventListener('beforeunload', beforeUnload);
const previous = router.navHook;
router.navHook = (path, flag) => {
	if (!game.value || game.value.finished) return previous?.(path, flag) ?? false;
	void os.confirm({ type: 'warning', text: i18n.ts.leaveConfirm }).then(({ canceled }) => {
		if (!canceled) {
			game.value = null;
			router.pushByPath(path, flag);
		}
	});
	return true;
};
onUnmounted(() => {
	window.removeEventListener('beforeunload', beforeUnload);
	router.navHook = previous;
});

function help() {
	return os.alert({ title: t.rules, text: t.help + '\n\n' + t.reward });
}

async function start(mode: Mode) {
	if (busy.value || !$i) return;
	busy.value = true;
	try {
		const data = await miunoApi('miuno/lantern/start', { mode });
		key = `lantern:2027:${$i.id}:${mode}:${mode === 'daily' ? data.day : ''}`;
		best.value = Number(miLocalStorage.getItem(key)) || 0;
		game.value = round(mode, data);
	} catch {
		void os.alert({ type: 'error', text: i18n.ts.retry });
	} finally {
		busy.value = false;
	}
}

async function refresh() {
	const id = ++rankRequest;
	try {
		const result = await miunoApi('miuno/lantern/ranking', {});
		if (id === rankRequest) {
			ranking.value = result;
			rankFailed.value = false;
		}
	} catch {
		if (id === rankRequest) rankFailed.value = true;
	}
}

async function claim(current: Round) {
	if (current.claiming || current.claimed) return false;
	current.claiming = true;
	try {
		const { owned } = await miunoApi('miuno/lantern/finish', { ticket: current.ticket, moves: current.moves });
		current.owned = owned;
		current.claimed = true;
		return true;
	} catch {
		return false;
	} finally {
		current.claiming = false;
	}
}

function finish() {
	if (!game.value) return;
	const current = game.value;
	void claim(current).then(ok => {
		if (ok) void refresh();
	});
	const score = game.value.score;
	best.value = Math.max(best.value, Number(miLocalStorage.getItem(key)) || 0);
	record.value = score > best.value;
	best.value = Math.max(best.value, score);
	saved.value = miLocalStorage.setItem(key, String(best.value));
}

onMounted(() => {
	void refresh();
});

definePage(() => ({ title: t.title, icon: 'ti ti-lamp' }));
</script>

<style module lang="scss">
.wrap {
	container-type: inline-size;
	max-width: 1000px;
	margin: auto;
	padding: 0 8px max(12px, env(safe-area-inset-bottom));
	text-align: center;
}
.reward {
	display: flex;
	align-items: center;
	justify-content: center;
	gap: 20px;
	padding: 20px;
	font-size: 14px;
	text-align: start;
}
.ranks {
	max-width: 560px;
	margin: 8px auto 0;
	padding: 16px;
	border-radius: 18px;
	text-align: start;
	font-variant-numeric: tabular-nums;
}
.heading {
	display: flex;
	align-items: center;
	gap: 8px;
	margin-bottom: 12px;
	> i { color: #d04c37; font-size: 1.4em; }
	button { margin-left: auto; padding: 7px; }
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
.avatar { width: 24px; height: 24px; flex: none; }
.score { margin-left: auto; white-space: nowrap; }
.place {
	display: grid;
	place-items: center;
	flex: 0 0 26px;
	height: 26px;
	border-radius: 50%;
}
.mine { background: color-mix(in srgb, #d04c37 14%, transparent); }
.empty {
	display: grid;
	justify-items: center;
	gap: 10px;
	padding: 14px 0;
	font-size: 0.9em;
}
.top {
	display: flex;
	justify-content: space-between;
	padding: 10px 4px;
	font-size: 14px;
}
.street, .result {
	position: relative;
	border-radius: 18px;
	color: #ffe6ae;
	text-shadow: 0 2px 5px #28071a;
	background: linear-gradient(90deg, #250518b0, transparent 65%), url('/client-assets/lantern/street.webp') center / 100% 100%;
	button {
		display: block;
		margin: 0 auto 9px;
		width: min(95%, 260px);
		padding: 10px 0;
		color: #fff2c6;
		font-size: clamp(15px, 2.2cqi, 21px);
		font-weight: bold;
		border: 1px solid #ffdf88;
		border-radius: 30px;
		background: linear-gradient(#cb342a, #881a25);
		box-shadow: 0 3px 0 #5d1825;
		&:first-of-type { background: linear-gradient(#ffeaa3, #f1ab46); color: #671626; }
		&:active { transform: translateY(2px); }
	}
}
.result {
	padding: 28px 0;
	background: linear-gradient(#2a061acf, #510e1df7), url('/client-assets/lantern/street.webp') center / cover;
	strong { font: bold 48px Georgia, serif; }
}
.street {
	aspect-ratio: 16/9;
	h1, img, .actions { position: absolute; }
	h1, .actions { left: 2%; width: 47%; }
	h1 { top: 13%; margin: 0; font: bold 5cqi/1.2 Georgia, serif; }
	h1 small { display: block; font: bold 0.38em/2 sans-serif; letter-spacing: 0.15em; }
}
.miu { width: 38%; right: 15%; bottom: 9%; }
.lumi { width: 17%; right: 3%; bottom: 7%; }
.actions {
	top: 45%;
	small { display: block; font-size: clamp(11px, 1.5cqi, 14px); }
}
@container (max-width: 680px) {
	.street {
		width: min(100%, max(252px, 43dvh));
		margin: auto;
		aspect-ratio: 9/16;
		background: url('/client-assets/lantern/portrait.webp') center / 100% 100%;
		h1, .actions { left: 6%; width: 88%; }
		h1 { top: 6%; font-size: min(8cqi, 34px); }
	}
	.miu { width: 60%; bottom: 37%; right: 27%; }
	.lumi { width: 29%; bottom: 36%; right: 6%; }
	.actions { top: 67%; }
}
@media (max-height: 680px) {
	.street button { padding: 6px 0; margin-bottom: 6px; font-size: 14px; }
	.actions small { font-size: 11px; line-height: 1.25; }
}
@media (max-height: 540px) {
	@container (min-width: 440px) {
		.street {
			width: min(100%, max(440px, calc((100dvh - 132px) * 1.77)));
			margin: auto;
			aspect-ratio: 16/9;
			background: linear-gradient(90deg, #250518b0, transparent 65%), url('/client-assets/lantern/street.webp') center / 100% 100%;
			h1, .actions { left: 2%; width: 47%; }
			h1 { top: 8%; font-size: 22px; }
		}
		.miu { width: 38%; right: 15%; bottom: 9%; }
		.lumi { width: 17%; right: 3%; bottom: 7%; }
		.actions { top: 37%; }
	}
}
</style>
