<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="$style.shell">
	<div :class="$style.root">
		<div v-if="!gameLoaded" :class="$style.loadingScreen">
			<div>{{ i18n.ts.loading }}<MkEllipsis/></div>
		</div>
		<!-- ↓に対してTransitionコンポーネントを使うと何故かkeyを指定していてもキャッシュが効かず様々なコンポーネントが都度再評価されてパフォーマンスが低下する -->
		<div v-show="gameLoaded" :class="$style.board">
			<div v-if="readyGo === 'ready'" :class="$style.readyGo_bg"></div>
			<Transition
				:enterActiveClass="$style.transition_zoom_enterActive"
				:leaveActiveClass="$style.transition_zoom_leaveActive"
				:enterFromClass="$style.transition_zoom_enterFrom"
				:leaveToClass="$style.transition_zoom_leaveTo"
				:moveClass="$style.transition_zoom_move"
				mode="default"
			>
				<div v-if="readyGo === 'ready'" :class="$style.readyGo_ready">
					<img src="/client-assets/drop-and-fusion/ready.png" :class="$style.readyGo_img"/>
				</div>
				<div v-else-if="readyGo === 'go'" :class="$style.readyGo_go">
					<img src="/client-assets/drop-and-fusion/go.png" :class="$style.readyGo_img"/>
				</div>
			</Transition>

			<div :class="$style.title">
				<i class="ti ti-device-gamepad"></i>
				<b>{{ i18n.ts.bubbleGame }}</b>
				<span :class="$style.tag">{{ gameMode.toUpperCase() }}</span>
			</div>

			<section :class="$style.stage">
				<div :class="$style.dashboard">
					<div :class="$style.meter">
						<span>{{ i18n.ts._bubbleGame._score.score }}</span>
						<b><MkNumber :value="score"/>{{ getScoreUnit(gameMode) }}</b>
						<span v-if="gameMode === 'yen'">
							{{ i18n.ts._bubbleGame._score.scoreYen }}:
							<I18n :src="i18n.ts._bubbleGame._score.yen" tag="b">
								<template #yen><MkNumber :value="yenTotal ?? score"/></template>
							</I18n>
						</span>
					</div>
					<div :class="$style.stockBox">
						<img :class="$style.miu" :src="'/client-assets/arcade/miu-' + (isGameOver && !replaying ? 'lost' : combo > 1 ? 'won' : 'bubble') + '.webp'" alt=""/>
						<div :class="$style.stock">
							<TransitionGroup
								:enterActiveClass="$style.transition_stock_enterActive"
								:leaveActiveClass="$style.transition_stock_leaveActive"
								:enterFromClass="$style.transition_stock_enterFrom"
								:leaveToClass="$style.transition_stock_leaveTo"
								:moveClass="$style.transition_stock_move"
							>
								<img v-for="x in stock" :key="x.id" :src="getTextureImageUrl(x.mono)"/>
							</TransitionGroup>
						</div>
					</div>
					<div :class="$style.meter">
						<span><i class="ti ti-trophy"></i> {{ i18n.ts._bubbleGame._score.highScore }}</span>
						<b v-if="highScore"><MkNumber :value="highScore"/>{{ getScoreUnit(gameMode) }}</b>
						<b v-else>-</b>
					</div>
				</div>

				<div :class="[$style.gameContainer, { [$style.gameOver]: isGameOver && !replaying }]" @contextmenu.stop.prevent @click.stop.prevent="drop($event.clientX)" @touchmove.stop.prevent="moveDropper($event.touches[0].clientX)" @touchend.prevent="drop($event.changedTouches[0].clientX)" @mousemove="moveDropper($event.clientX)">
					<img src="/client-assets/drop-and-fusion/frame-miuno.svg" :class="$style.mainFrameImg" alt=""/>
					<canvas ref="canvasEl" :class="$style.canvas"></canvas>
					<Transition
						:enterActiveClass="$style.transition_combo_enterActive"
						:leaveActiveClass="$style.transition_combo_leaveActive"
						:enterFromClass="$style.transition_combo_enterFrom"
						:leaveToClass="$style.transition_combo_leaveTo"
						:moveClass="$style.transition_combo_move"
					>
						<div v-show="combo > 1" :class="$style.combo" :style="{ fontSize: `${100 + ((comboPrev - 2) * 15)}%` }">{{ comboPrev }} Chain!</div>
					</Transition>
					<div v-if="!isGameOver && !replaying && readyGo !== 'ready'" :class="$style.dropperContainer" :style="{ left: `${dropperX / game.GAME_WIDTH * 100}%` }">
						<Transition
							:enterActiveClass="$style.transition_picked_enterActive"
							:leaveActiveClass="$style.transition_picked_leaveActive"
							:enterFromClass="$style.transition_picked_enterFrom"
							:leaveToClass="$style.transition_picked_leaveTo"
							:moveClass="$style.transition_picked_move"
							mode="out-in"
						>
							<img v-if="currentPick" :key="currentPick.id" :src="getTextureImageUrl(currentPick.mono)" :class="$style.currentMono" :style="{ width: `${currentPick.mono.sizeX / game.GAME_WIDTH * 100}%` }"/>
						</Transition>
						<template v-if="dropReady && currentPick">
							<img src="/client-assets/drop-and-fusion/drop-arrow.svg" :class="$style.currentMonoArrow"/>
							<div :class="$style.dropGuide"></div>
						</template>
					</div>
					<div v-if="isGameOver && !replaying" :class="$style.gameOverLabel">
						<div :class="$style.gameOverInner">
							<img src="/client-assets/drop-and-fusion/gameover.png" :class="$style.gameOverImg"/>
							<div>{{ i18n.ts._bubbleGame._score.score }}: <MkNumber :value="score"/>{{ getScoreUnit(gameMode) }}</div>
							<div>{{ i18n.ts._bubbleGame._score.maxChain }}: <MkNumber :value="maxCombo"/></div>
							<div v-if="gameMode === 'yen'">
								{{ i18n.ts._bubbleGame._score.scoreYen }}:
								<I18n :src="i18n.ts._bubbleGame._score.yen" tag="b">
									<template #yen><MkNumber :value="yenTotal ?? score"/></template>
								</I18n>
							</div>
							<I18n v-if="gameMode === 'sweets'" :src="i18n.ts._bubbleGame._score.scoreSweets" tag="div">
								<template #onigiriQtyWithUnit>
									<I18n :src="i18n.ts._bubbleGame._score.estimatedQty" tag="b">
										<template #qty><MkNumber :value="score / 130"/></template>
									</I18n>
								</template>
							</I18n>
						</div>
					</div>
					<div v-if="replaying" :class="$style.replayIndicator"><span :class="$style.replayIndicatorText"><i class="ti ti-player-play"></i> {{ i18n.ts.replaying }}</span></div>
				</div>
				<div :class="$style.recipe">
					<img v-for="mono in recipe" :key="mono.id" :src="getTextureImageUrl(mono)" alt=""/>
				</div>
				<div :class="$style.controls">
					<button type="button" class="_button" :class="$style.tool" :aria-label="i18n.ts.settings" :title="i18n.ts.settings" :aria-expanded="showConfig" @click="showConfig = !showConfig">
						<i class="ti ti-settings"></i>
					</button>
					<button v-if="!isGameOver && !replaying" type="button" class="_button" :class="[$style.action, $style.hold]" @click="hold">
						<img v-if="holdingStock" :src="getTextureImageUrl(holdingStock.mono)" alt=""/>
						<i v-else class="ti ti-hand-grab"></i>
						{{ i18n.ts._bubbleGame.hold }}
					</button>
					<button v-if="!isGameOver && !replaying" type="button" class="_button" :class="[$style.action, $style.danger]" @click="surrender">{{ i18n.ts.surrender }}</button>
					<button v-else type="button" class="_button" :class="$style.action" @click="restart"><i class="ti ti-refresh"></i> {{ i18n.ts.gameRetry }}</button>
				</div>
			</section>

			<div v-if="replaying" :class="$style.panel">
				<div :class="$style.progress">
					<div :style="{ width: `${(currentFrame / endedAtFrame) * 100}%` }"></div>
				</div>
				<div :class="$style.actions">
					<button type="button" class="_button" :class="$style.action" @click="endReplay"><i class="ti ti-player-stop"></i> {{ i18n.ts.endReplay }}</button>
					<button type="button" class="_button" :class="[$style.action, replayPlaybackRate === 4 && $style.on]" @click="replayPlaybackRate = replayPlaybackRate === 4 ? 1 : 4"><i class="ti ti-player-track-next"></i> x4</button>
					<button type="button" class="_button" :class="[$style.action, replayPlaybackRate === 16 && $style.on]" @click="replayPlaybackRate = replayPlaybackRate === 16 ? 1 : 16"><i class="ti ti-player-track-next"></i> x16</button>
				</div>
			</div>

			<section v-if="isGameOver" :class="$style.panel">
				<div :class="$style.actions">
					<button type="button" class="_button" :class="$style.action" @click="backToTitle">{{ i18n.ts.backToTitle }}</button>
					<button type="button" class="_button" :class="[$style.action, $style.primary]" @click="replay">{{ i18n.ts.showReplay }}</button>
					<button type="button" class="_button" :class="[$style.action, $style.primary]" @click="share">{{ i18n.ts.share }}</button>
					<button type="button" class="_button" :class="$style.action" @click="exportLog">{{ i18n.ts.copyReplayData }}</button>
				</div>
			</section>

			<section v-if="showConfig" :class="$style.panel">
				<div :class="$style.heading"><i class="ti ti-settings"></i><b>{{ i18n.ts.settings }}</b></div>
				<div :class="$style.settings">
					<MkRange v-model="bgmVolume" :min="0" :max="1" :step="0.01" :textConverter="(v) => `${Math.floor(v * 100)}%`" :continuousUpdate="true" @dragEnded="(v) => updateSettings('bgmVolume', v)">
						<template #label>BGM {{ i18n.ts.volume }}</template>
					</MkRange>
					<MkRange v-model="sfxVolume" :min="0" :max="1" :step="0.01" :textConverter="(v) => `${Math.floor(v * 100)}%`" :continuousUpdate="true" @dragEnded="(v) => updateSettings('sfxVolume', v)">
						<template #label>{{ i18n.ts.sfx }} {{ i18n.ts.volume }}</template>
					</MkRange>
				</div>
			</section>
			<footer :class="$style.credits">
				<div>Misskey Bubble Game © syuilo and misskey-project</div>
				<div>AGPL-3.0-only</div>
				<div>Ai-chan illustration: @poteriri@misskey.io</div>
				<div>BGM: @ys@misskey.design</div>
			</footer>
		</div>
	</div>
</div>
</template>

<script lang="ts" setup>
import { computed, onDeactivated, onMounted, onUnmounted, ref, shallowRef, watch, useTemplateRef } from 'vue';
import * as Matter from 'matter-js';
import * as Misskey from 'misskey-js';
import { DropAndFusionGame } from 'misskey-bubble-game';
import { url } from '@@/js/config.js';
import { MIUNO_API_BASE, operations } from '../../../../../sdk/typescript/src/miuno.js';
import type { Mono } from 'misskey-bubble-game';
import { definePage } from '@/page.js';
import MkRippleEffect from '@/components/MkRippleEffect.vue';
import * as os from '@/os.js';
import MkNumber from '@/components/MkNumber.vue';
import MkPlusOneEffect from '@/components/MkPlusOneEffect.vue';
import { claimAchievement } from '@/utility/achievements.js';
import { misskeyApi } from '@/utility/misskey-api.js';
import { i18n } from '@/i18n.js';
import { $i } from '@/i.js';
import * as sound from '@/utility/sound.js';
import MkRange from '@/components/MkRange.vue';
import { copyToClipboard } from '@/utility/copy-to-clipboard.js';
import { prefer } from '@/preferences.js';

type FrontendMonoDefinition = {
	id: string;
	img: string;
	imgSizeX: number;
	imgSizeY: number;
	spriteScale: number;
	sfxPitch: number;
};

const NORAML_MONOS: FrontendMonoDefinition[] = [{
	id: '9377076d-c980-4d83-bdaf-175bc58275b7',
	sfxPitch: 0.25,
	img: '/client-assets/drop-and-fusion/normal_monos/exploding_head.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: 'be9f38d2-b267-4b1a-b420-904e22e80568',
	sfxPitch: 0.5,
	img: '/client-assets/drop-and-fusion/normal_monos/face_with_symbols_on_mouth.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: 'beb30459-b064-4888-926b-f572e4e72e0c',
	sfxPitch: 0.75,
	img: '/client-assets/drop-and-fusion/normal_monos/cold_face.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: 'feab6426-d9d8-49ae-849c-048cdbb6cdf0',
	sfxPitch: 1,
	img: '/client-assets/drop-and-fusion/normal_monos/zany_face.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: 'd6d8fed6-6d18-4726-81a1-6cf2c974df8a',
	sfxPitch: 1.5,
	img: '/client-assets/drop-and-fusion/normal_monos/pleading_face.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: '249c728e-230f-4332-bbbf-281c271c75b2',
	sfxPitch: 2,
	img: '/client-assets/drop-and-fusion/normal_monos/face_with_open_mouth.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: '23d67613-d484-4a93-b71e-3e81b19d6186',
	sfxPitch: 2.5,
	img: '/client-assets/drop-and-fusion/normal_monos/smiling_face_with_sunglasses.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: '3cbd0add-ad7d-4685-bad0-29f6dddc0b99',
	sfxPitch: 3,
	img: '/client-assets/drop-and-fusion/normal_monos/grinning_squinting_face.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: '8f86d4f4-ee02-41bf-ad38-1ce0ae457fb5',
	sfxPitch: 3.5,
	img: '/client-assets/drop-and-fusion/normal_monos/smiling_face_with_hearts.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: '64ec4add-ce39-42b4-96cb-33908f3f118d',
	sfxPitch: 4,
	img: '/client-assets/drop-and-fusion/normal_monos/heart_suit.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}];

const YEN_MONOS: FrontendMonoDefinition[] = [{
	id: '880f9bd9-802f-4135-a7e1-fd0e0331f726',
	sfxPitch: 0.25,
	img: '/client-assets/drop-and-fusion/yen_monos/10000yen.png',
	imgSizeX: 512,
	imgSizeY: 256,
	spriteScale: 0.97,
}, {
	id: 'e807beb6-374a-4314-9cc2-aa5f17d96b6b',
	sfxPitch: 0.5,
	img: '/client-assets/drop-and-fusion/yen_monos/5000yen.png',
	imgSizeX: 512,
	imgSizeY: 256,
	spriteScale: 0.97,
}, {
	id: '033445b7-8f90-4fc9-beca-71a9e87cb530',
	sfxPitch: 0.75,
	img: '/client-assets/drop-and-fusion/yen_monos/2000yen.png',
	imgSizeX: 512,
	imgSizeY: 256,
	spriteScale: 0.97,
}, {
	id: '410a09ec-5f7f-46f6-b26f-cbca4ccbd091',
	sfxPitch: 1,
	img: '/client-assets/drop-and-fusion/yen_monos/1000yen.png',
	imgSizeX: 512,
	imgSizeY: 256,
	spriteScale: 0.97,
}, {
	id: '2aae82bc-3fa4-49ad-a6b5-94d888e809f5',
	sfxPitch: 1.5,
	img: '/client-assets/drop-and-fusion/yen_monos/500yen.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 0.97,
}, {
	id: 'a619bd67-d08f-4cc0-8c7e-c8072a4950cd',
	sfxPitch: 2,
	img: '/client-assets/drop-and-fusion/yen_monos/100yen.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 0.97,
}, {
	id: 'c1c5d8e4-17d6-4455-befd-12154d731faa',
	sfxPitch: 2.5,
	img: '/client-assets/drop-and-fusion/yen_monos/50yen.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 0.97,
}, {
	id: '7082648c-e428-44c4-887a-25c07a8ebdd5',
	sfxPitch: 3,
	img: '/client-assets/drop-and-fusion/yen_monos/10yen.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 0.97,
}, {
	id: '0d8d40d5-e6e0-4d26-8a95-b8d842363379',
	sfxPitch: 3.5,
	img: '/client-assets/drop-and-fusion/yen_monos/5yen.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 0.97,
}, {
	id: '9dec1b38-d99d-40de-8288-37367b983d0d',
	sfxPitch: 4,
	img: '/client-assets/drop-and-fusion/yen_monos/1yen.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 0.97,
}];

const SQUARE_MONOS: FrontendMonoDefinition[] = [{
	id: 'f75fd0ba-d3d4-40a4-9712-b470e45b0525',
	sfxPitch: 0.25,
	img: '/client-assets/drop-and-fusion/square_monos/keycap_10.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: '7b70f4af-1c01-45fd-af72-61b1f01e03d1',
	sfxPitch: 0.5,
	img: '/client-assets/drop-and-fusion/square_monos/keycap_9.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: '41607ef3-b6d6-4829-95b6-3737bf8bb956',
	sfxPitch: 0.75,
	img: '/client-assets/drop-and-fusion/square_monos/keycap_8.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: '8a8310d2-0374-460f-bb50-ca9cd3ee3416',
	sfxPitch: 1,
	img: '/client-assets/drop-and-fusion/square_monos/keycap_7.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: '1092e069-fe1a-450b-be97-b5d477ec398c',
	sfxPitch: 1.5,
	img: '/client-assets/drop-and-fusion/square_monos/keycap_6.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: '2294734d-7bb8-4781-bb7b-ef3820abf3d0',
	sfxPitch: 2,
	img: '/client-assets/drop-and-fusion/square_monos/keycap_5.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: 'ea8a61af-e350-45f7-ba6a-366fcd65692a',
	sfxPitch: 2.5,
	img: '/client-assets/drop-and-fusion/square_monos/keycap_4.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: 'd0c74815-fc1c-4fbe-9953-c92e4b20f919',
	sfxPitch: 3,
	img: '/client-assets/drop-and-fusion/square_monos/keycap_3.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: 'd8fbd70e-611d-402d-87da-1a7fd8cd2c8d',
	sfxPitch: 3.5,
	img: '/client-assets/drop-and-fusion/square_monos/keycap_2.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}, {
	id: '35e476ee-44bd-4711-ad42-87be245d3efd',
	sfxPitch: 4,
	img: '/client-assets/drop-and-fusion/square_monos/keycap_1.png',
	imgSizeX: 256,
	imgSizeY: 256,
	spriteScale: 1.12,
}];

const SWEETS_MONOS: FrontendMonoDefinition[] = [{
	id: '77f724c0-88be-4aeb-8e1a-a00ed18e3844',
	sfxPitch: 0.25,
	img: '/client-assets/drop-and-fusion/sweets_monos/shortcake_color.svg',
	imgSizeX: 32,
	imgSizeY: 32,
	spriteScale: 1,
}, {
	id: 'f3468ef4-2e1e-4906-8795-f147f39f7e1f',
	sfxPitch: 0.5,
	img: '/client-assets/drop-and-fusion/sweets_monos/pancakes_color.svg',
	imgSizeX: 32,
	imgSizeY: 32,
	spriteScale: 1,
}, {
	id: 'bcb41129-6f2d-44ee-89d3-86eb2df564ba',
	sfxPitch: 0.75,
	img: '/client-assets/drop-and-fusion/sweets_monos/shaved_ice_color.svg',
	imgSizeX: 32,
	imgSizeY: 32,
	spriteScale: 1,
}, {
	id: 'f058e1ad-1981-409b-b3a7-302de0a43744',
	sfxPitch: 1,
	img: '/client-assets/drop-and-fusion/sweets_monos/soft_ice_cream_color.svg',
	imgSizeX: 32,
	imgSizeY: 32,
	spriteScale: 1,
}, {
	id: 'd22cfe38-5a3b-4b9c-a1a6-907930a3d732',
	sfxPitch: 1.5,
	img: '/client-assets/drop-and-fusion/sweets_monos/doughnut_color.svg',
	imgSizeX: 32,
	imgSizeY: 32,
	spriteScale: 1,
}, {
	id: '79867083-a073-427e-ae82-07a70d9f3b4f',
	sfxPitch: 2,
	img: '/client-assets/drop-and-fusion/sweets_monos/custard_color.svg',
	imgSizeX: 32,
	imgSizeY: 32,
	spriteScale: 1,
}, {
	id: '2e152a12-a567-4100-b4d4-d15d81ba47b1',
	sfxPitch: 2.5,
	img: '/client-assets/drop-and-fusion/sweets_monos/chocolate_bar_color.svg',
	imgSizeX: 32,
	imgSizeY: 32,
	spriteScale: 1,
}, {
	id: '12250376-2258-4716-8eec-b3a7239461fc',
	sfxPitch: 3,
	img: '/client-assets/drop-and-fusion/sweets_monos/lollipop_color.svg',
	imgSizeX: 32,
	imgSizeY: 32,
	spriteScale: 1,
}, {
	id: '4d4f2668-4be7-44a3-aa3a-856df6e25aa6',
	sfxPitch: 3.5,
	img: '/client-assets/drop-and-fusion/sweets_monos/candy_color.svg',
	imgSizeX: 32,
	imgSizeY: 32,
	spriteScale: 1,
}, {
	id: 'c9984b40-4045-44c3-b260-d47b7b4625b2',
	sfxPitch: 4,
	img: '/client-assets/drop-and-fusion/sweets_monos/cookie_color.svg',
	imgSizeX: 32,
	imgSizeY: 32,
	spriteScale: 1,
}];

const props = defineProps<{
	gameMode: 'normal' | 'square' | 'yen' | 'sweets' | 'space';
	mute: boolean;
}>();

const emit = defineEmits<{
	(ev: 'end'): void;
}>();

const monoDefinitions = computed(() => {
	return props.gameMode === 'normal' ? NORAML_MONOS :
		props.gameMode === 'square' ? SQUARE_MONOS :
		props.gameMode === 'yen' ? YEN_MONOS :
		props.gameMode === 'sweets' ? SWEETS_MONOS :
		props.gameMode === 'space' ? NORAML_MONOS :
		[] as never;
});

function getScoreUnit(gameMode: string) {
	return gameMode === 'normal' ? 'pt' :
		gameMode === 'square' ? 'pt' :
		gameMode === 'yen' ? '円' :
		gameMode === 'sweets' ? 'kcal' :
		'' as never;
}

function getMonoRenderOptions(mono: Mono) {
	const def = monoDefinitions.value.find(x => x.id === mono.id)!;
	return {

		sprite: {
			texture: def.img,
			xScale: (mono.sizeX / def.imgSizeX) * def.spriteScale,
			yScale: (mono.sizeY / def.imgSizeY) * def.spriteScale,
		},

	};
}

let seed: string = Date.now().toString();
let logs: ReturnType<DropAndFusionGame['getLogs']> | null = null;
let endedAtFrame = 0;
let bgmNodes: ReturnType<typeof sound.createSourceNode> | null = null;
let renderer: Matter.Render | null = null;
let monoTextures: Record<string, Blob> = {};
let monoTextureUrls: Record<string, string> = {};
let tickRaf: number | null = null;
let game = new DropAndFusionGame({
	seed: seed,
	gameMode: props.gameMode,
	getMonoRenderOptions,
});
attachGameEvents();
const recipe = [...game.monoDefinitions].sort((a, b) => a.level - b.level);

const canvasEl = useTemplateRef('canvasEl');
const aimX = ref(game.GAME_WIDTH / 2);
const currentPick = shallowRef<{ id: string; mono: Mono } | null>(null);
const dropperX = computed(() => {
	const inset = game.PLAYAREA_MARGIN + (currentPick.value?.mono.sizeX ?? 0) / 2;
	return Math.min(game.GAME_WIDTH - inset, Math.max(inset, aimX.value));
});
const stock = shallowRef<{ id: string; mono: Mono }[]>([]);
const holdingStock = shallowRef<{ id: string; mono: Mono } | null>(null);
const score = ref(0);
const combo = ref(0);
const comboPrev = ref(0);
const maxCombo = ref(0);
const dropReady = ref(true);
const isGameOver = ref(false);
const gameLoaded = ref(false);
const readyGo = ref<'ready' | 'go' | null>('ready');
const highScore = ref<number | null>(null);
const yenTotal = ref<number | null>(null);
const showConfig = ref(false);
const replaying = ref(false);
const replayPlaybackRate = ref(1);
const currentFrame = ref(0);
const bgmVolume = ref(prefer.s['game.dropAndFusion'].bgmVolume);
const sfxVolume = ref(prefer.s['game.dropAndFusion'].sfxVolume);

watch(replayPlaybackRate, (newValue) => {
	game.replayPlaybackRate = newValue;
});

watch(bgmVolume, (newValue) => {
	if (bgmNodes) {
		bgmNodes.gainNode.gain.value = props.mute ? 0 : newValue;
	}
});

function createRendererInstance(game: DropAndFusionGame) {
	return Matter.Render.create({
		engine: game.engine,
		canvas: canvasEl.value!,
		options: {
			width: game.GAME_WIDTH,
			height: game.GAME_HEIGHT,
			background: 'transparent', // transparent to hide
			wireframeBackground: 'transparent', // transparent to hide
			wireframes: false,
			showSleeping: false,
			pixelRatio: Math.max(2, window.devicePixelRatio),
		},
	});
}

function loadMonoTextures() {
	async function loadSingleMonoTexture(mono: FrontendMonoDefinition) {
		if (renderer == null) return;

		// Matter-js内にキャッシュがある場合はスキップ
		if (renderer.textures[mono.img]) return;

		let src = mono.img;

		if (monoTextureUrls[mono.img]) {
			src = monoTextureUrls[mono.img];
			// eslint-disable-next-line @typescript-eslint/no-unnecessary-condition
		} else if (monoTextures[mono.img]) {
			src = URL.createObjectURL(monoTextures[mono.img]);
			monoTextureUrls[mono.img] = src;
		} else {
			const res = await window.fetch(mono.img);
			const blob = await res.blob();
			monoTextures[mono.img] = blob;
			src = URL.createObjectURL(blob);
			monoTextureUrls[mono.img] = src;
		}

		const image = new Image();
		image.src = src;
		renderer.textures[mono.img] = image;
	}

	return Promise.all(monoDefinitions.value.map(x => loadSingleMonoTexture(x)));
}

function getTextureImageUrl(mono: Mono) {
	const def = monoDefinitions.value.find(x => x.id === mono.id)!;

	if (monoTextureUrls[def.img]) {
		return monoTextureUrls[def.img];

		// eslint-disable-next-line @typescript-eslint/no-unnecessary-condition
	} else if (monoTextures[def.img]) {
		// Gameクラス内にキャッシュがある場合はそれを使う
		const out = URL.createObjectURL(monoTextures[def.img]);
		monoTextureUrls[def.img] = out;
		return out;
	} else {
		return def.img;
	}
}

function tick() {
	const hasNextTick = game.tick();
	if (hasNextTick) {
		tickRaf = window.requestAnimationFrame(tick);
	} else {
		tickRaf = null;
	}
}

function tickReplay() {
	let hasNextTick;
	for (let i = 0; i < replayPlaybackRate.value; i++) {
		const log = logs!.find(x => x.frame === game.frame);
		if (log) {
			switch (log.operation) {
				case 'drop': {
					game.drop(log.x);
					break;
				}
				case 'hold': {
					game.hold();
					break;
				}
				case 'surrender': {
					game.surrender();
					break;
				}
				default:
					break;
			}
		}

		hasNextTick = game.tick();
		currentFrame.value = game.frame;
		if (!hasNextTick) break;
	}

	if (hasNextTick) {
		tickRaf = window.requestAnimationFrame(tickReplay);
	} else {
		tickRaf = null;
	}
}

async function start() {
	renderer = createRendererInstance(game);
	await loadMonoTextures();
	Matter.Render.lookAt(renderer, {
		min: { x: 0, y: 0 },
		max: { x: game.GAME_WIDTH, y: game.GAME_HEIGHT },
	});
	Matter.Render.run(renderer);
	game.start();
	window.requestAnimationFrame(tick);

	gameLoaded.value = true;

	window.setTimeout(() => {
		readyGo.value = 'go';
		window.setTimeout(() => {
			readyGo.value = null;
		}, 1000);
	}, 1500);
}

function moveDropper(clientX: number) {
	const rect = canvasEl.value?.getBoundingClientRect();
	if (!rect?.width || replaying.value || isGameOver.value) return;
	aimX.value = Math.round((clientX - rect.left) * game.GAME_WIDTH / rect.width);
}

function drop(clientX: number) {
	if (replaying.value || isGameOver.value || readyGo.value === 'ready') return;
	moveDropper(clientX);
	game.drop(aimX.value);
}

function hold() {
	game.hold();
}

async function surrender() {
	const { canceled } = await os.confirm({
		type: 'warning',
		text: i18n.ts.areYouSure,
	});
	if (canceled) return;
	game.surrender();
}

async function restart() {
	reset();
	game = new DropAndFusionGame({
		seed: seed,
		gameMode: props.gameMode,
		getMonoRenderOptions,
	});
	attachGameEvents();
	await start();
}

function reset() {
	dispose();
	seed = Date.now().toString();
	isGameOver.value = false;
	replaying.value = false;
	replayPlaybackRate.value = 1;
	currentPick.value = null;
	dropReady.value = true;
	stock.value = [];
	holdingStock.value = null;
	score.value = 0;
	combo.value = 0;
	comboPrev.value = 0;
	maxCombo.value = 0;
	gameLoaded.value = false;
	readyGo.value = null;
}

function dispose() {
	game.dispose();
	if (renderer) Matter.Render.stop(renderer);
	if (tickRaf) {
		window.cancelAnimationFrame(tickRaf);
	}
}

function backToTitle() {
	emit('end');
}

function replay() {
	replaying.value = true;
	dispose();
	game = new DropAndFusionGame({
		seed: seed,
		gameMode: props.gameMode,
		getMonoRenderOptions,
	});
	attachGameEvents();
	os.promiseDialog(loadMonoTextures(), async () => {
		renderer = createRendererInstance(game);
		Matter.Render.lookAt(renderer, {
			min: { x: 0, y: 0 },
			max: { x: game.GAME_WIDTH, y: game.GAME_HEIGHT },
		});
		Matter.Render.run(renderer);
		game.start();
		window.requestAnimationFrame(tickReplay);
	});
}

function endReplay() {
	replaying.value = false;
	dispose();
}

function exportLog() {
	if (!logs) return;
	const data = JSON.stringify({
		v: game.GAME_VERSION,
		m: props.gameMode,
		s: seed,
		d: new Date().toISOString(),
		l: DropAndFusionGame.serializeLogs(logs),
	});
	copyToClipboard(data);
}

function updateSettings<
	K extends keyof typeof prefer.s['game.dropAndFusion'],
	V extends typeof prefer.s['game.dropAndFusion'][K],
>(key: K, value: V) {
	const changes: { [P in K]?: V } = {};
	changes[key] = value;
	prefer.commit('game.dropAndFusion', {
		...prefer.s['game.dropAndFusion'],
		...changes,
	});
}

function loadImage(url: string) {
	return new Promise<HTMLImageElement>(res => {
		const img = new Image();
		img.src = url;
		img.addEventListener('load', () => {
			res(img);
		});
	});
}

function getGameImageDriveFile() {
	return new Promise<Misskey.entities.DriveFile | null>(res => {
		const dcanvas = window.document.createElement('canvas');
		dcanvas.width = game.GAME_WIDTH;
		dcanvas.height = game.GAME_HEIGHT;
		const ctx = dcanvas.getContext('2d');
		if (!ctx || !canvasEl.value) return res(null);
		Promise.all([
			loadImage('/client-assets/drop-and-fusion/frame-miuno.svg'),
			loadImage('/client-assets/drop-and-fusion/logo.png'),
		]).then((images) => {
			const [frame, logo] = images;
			ctx.fillStyle = '#fff';
			ctx.fillRect(0, 0, game.GAME_WIDTH, game.GAME_HEIGHT);

			ctx.drawImage(frame, 0, 0, game.GAME_WIDTH, game.GAME_HEIGHT);
			ctx.drawImage(canvasEl.value!, 0, 0, game.GAME_WIDTH, game.GAME_HEIGHT);

			ctx.fillStyle = '#000';
			ctx.font = '16px bold sans-serif';
			ctx.textBaseline = 'top';
			ctx.fillText(`SCORE: ${score.value.toLocaleString()}${getScoreUnit(props.gameMode)}`, 10, 10);

			ctx.globalAlpha = 0.7;
			ctx.drawImage(logo, game.GAME_WIDTH * 0.55, 6, game.GAME_WIDTH * 0.45, game.GAME_WIDTH * 0.45 * (logo.height / logo.width));
			ctx.globalAlpha = 1;

			dcanvas.toBlob(blob => {
				if (!blob) return res(null);
				if ($i == null) return res(null);
				const formData = new FormData();
				formData.append('file', blob);
				formData.append('name', `bubble-game-${Date.now()}.png`);
				formData.append('isSensitive', 'false');
				if (prefer.s.uploadFolder) {
					formData.append('folderId', prefer.s.uploadFolder);
				}

				const operation = operations['drive/files/create'];
				window.fetch(`${url.replace(/\/+$/, '')}${MIUNO_API_BASE}${operation.path}`, {
					method: operation.method,
					headers: {
						Accept: 'application/json',
						Authorization: `Bearer ${$i.token}`,
					},
					credentials: 'omit',
					body: formData,
				})
					.then(response => response.json())
					.then(f => {
						res(f);
					});
			}, 'image/png');

			dcanvas.remove();
		});
	});
}

async function share() {
	const uploading = getGameImageDriveFile();
	os.promiseDialog(uploading);
	const file = await uploading;
	if (!file) return;
	os.post({
		initialText: `#BubbleGame (${props.gameMode})
SCORE: ${score.value.toLocaleString()}${getScoreUnit(props.gameMode)}`,
		initialFiles: [file],
		instant: true,
	});
}

function attachGameEvents() {
	game.addListener('changeScore', value => {
		score.value = value;
	});

	game.addListener('changeCombo', value => {
		if (value === 0) {
			comboPrev.value = combo.value;
		} else {
			comboPrev.value = value;
		}
		maxCombo.value = Math.max(maxCombo.value, value);
		combo.value = value;
	});

	game.addListener('changeStock', value => {
		currentPick.value = JSON.parse(JSON.stringify(value[0]));
		stock.value = JSON.parse(JSON.stringify(value.slice(1)));
	});

	game.addListener('changeHolding', value => {
		holdingStock.value = value;

		if (!props.mute) {
			sound.playUrl('/client-assets/drop-and-fusion/hold.mp3', {
				volume: 0.5 * sfxVolume.value,
				playbackRate: replayPlaybackRate.value,
			});
		}
	});

	game.addListener('dropped', (x) => {
		if (!props.mute) {
			const panV = x - game.PLAYAREA_MARGIN;
			const panW = game.GAME_WIDTH - game.PLAYAREA_MARGIN - game.PLAYAREA_MARGIN;
			const pan = ((panV / panW) - 0.5) * 2;
			if (props.gameMode === 'yen') {
				sound.playUrl('/client-assets/drop-and-fusion/drop_yen.mp3', {
					volume: sfxVolume.value,
					pan,
					playbackRate: replayPlaybackRate.value,
				});
			} else {
				sound.playUrl('/client-assets/drop-and-fusion/drop.mp3', {
					volume: sfxVolume.value,
					pan,
					playbackRate: replayPlaybackRate.value,
				});
			}
		}

		if (replaying.value) return;

		dropReady.value = false;
		window.setTimeout(() => {
			if (!isGameOver.value) {
				dropReady.value = true;
			}
		}, game.frameToMs(game.DROP_COOLTIME));
	});

	game.addListener('fusioned', (x, y, nextMono, scoreDelta) => {
		if (!canvasEl.value) return;

		const rect = canvasEl.value.getBoundingClientRect();
		const domX = rect.left + x * rect.width / game.GAME_WIDTH;
		const domY = rect.top + y * rect.height / game.GAME_HEIGHT;
		const scoreUnit = getScoreUnit(props.gameMode);

		{
			const { dispose } = os.popup(MkRippleEffect, { x: domX, y: domY }, {
				end: () => dispose(),
			});
		}

		{
			const { dispose } = os.popup(MkPlusOneEffect, { x: domX, y: domY, value: scoreDelta + (scoreUnit === 'pt' ? '' : scoreUnit) }, {
				end: () => dispose(),
			});
		}

		if (nextMono) {
			const def = monoDefinitions.value.find(x => x.id === nextMono.id)!;
			if (!props.mute) {
				const panV = x - game.PLAYAREA_MARGIN;
				const panW = game.GAME_WIDTH - game.PLAYAREA_MARGIN - game.PLAYAREA_MARGIN;
				const pan = ((panV / panW) - 0.5) * 2;
				const pitch = def.sfxPitch;
				if (props.gameMode === 'yen') {
					sound.playUrl('/client-assets/drop-and-fusion/fusion_yen.mp3', {
						volume: 0.25 * sfxVolume.value,
						pan: pan,
						playbackRate: (pitch / 4) * replayPlaybackRate.value,
					});
				} else {
					sound.playUrl('/client-assets/drop-and-fusion/fusion.mp3', {
						volume: sfxVolume.value,
						pan: pan,
						playbackRate: pitch * replayPlaybackRate.value,
					});
				}
			}
		} else {
			if (!props.mute) {
				// TODO: 融合後のモノがない場合でも何らかの効果音を再生
			}
		}
	});

	const minCollisionEnergyForSound = 2.5;
	const maxCollisionEnergyForSound = 9;
	const soundPitchMax = 4;
	const soundPitchMin = 0.5;

	game.addListener('collision', (energy, bodyA, bodyB) => {
		if (!props.mute && (energy > minCollisionEnergyForSound)) {
			const volume = (Math.min(maxCollisionEnergyForSound, energy - minCollisionEnergyForSound) / maxCollisionEnergyForSound) / 4;
			const panV =
				bodyA.label === '_wall_' ? bodyB.position.x - game.PLAYAREA_MARGIN :
				bodyB.label === '_wall_' ? bodyA.position.x - game.PLAYAREA_MARGIN :
				((bodyA.position.x + bodyB.position.x) / 2) - game.PLAYAREA_MARGIN;
			const panW = game.GAME_WIDTH - game.PLAYAREA_MARGIN - game.PLAYAREA_MARGIN;
			const pan = ((panV / panW) - 0.5) * 2;
			const pitch = soundPitchMin + ((soundPitchMax - soundPitchMin) * (1 - (Math.min(10, energy) / 10)));

			if (props.gameMode === 'yen') {
				sound.playUrl('/client-assets/drop-and-fusion/collision_yen.mp3', {
					volume: volume * sfxVolume.value,
					pan: pan,
					playbackRate: Math.max(1, pitch) * replayPlaybackRate.value,
				});
			} else {
				sound.playUrl('/client-assets/drop-and-fusion/collision.mp3', {
					volume: volume * sfxVolume.value,
					pan: pan,
					playbackRate: pitch * replayPlaybackRate.value,
				});
			}
		}
	});

	game.addListener('monoAdded', (mono) => {
		if (replaying.value) return;

		// 実績関連
		if (mono.level === 10) {
			claimAchievement('bubbleGameExplodingHead');

			const monos = game.getActiveMonos();
			if (monos.filter(x => x.level === 10).length >= 2) {
				claimAchievement('bubbleGameDoubleExplodingHead');
			}
		}
	});

	game.addListener('gameOver', () => {
		if (!props.mute) {
			if (props.gameMode === 'yen') {
				sound.playUrl('/client-assets/drop-and-fusion/gameover_yen.mp3', {
					volume: 0.5 * sfxVolume.value,
				});
			} else {
				sound.playUrl('/client-assets/drop-and-fusion/gameover.mp3', {
					volume: sfxVolume.value,
				});
			}
		}

		if (replaying.value) {
			endReplay();
			return;
		}

		logs = game.getLogs();
		endedAtFrame = game.frame;
		currentPick.value = null;
		dropReady.value = false;
		isGameOver.value = true;

		misskeyApi('bubble-game/register', {
			seed,
			score: score.value,
			gameMode: props.gameMode,
			gameVersion: game.GAME_VERSION,
			logs: DropAndFusionGame.serializeLogs(logs),
		});

		if (props.gameMode === 'yen') {
			yenTotal.value = (yenTotal.value ?? 0) + score.value;
			misskeyApi('i/registry/set', {
				scope: ['dropAndFusionGame'],
				key: 'yenTotal',
				value: yenTotal.value,
			});
		}

		if (score.value > (highScore.value ?? 0)) {
			highScore.value = score.value;

			misskeyApi('i/registry/set', {
				scope: ['dropAndFusionGame'],
				key: 'highScore:' + props.gameMode,
				value: highScore.value,
			});
		}
	});
}

onMounted(async () => {
	try {
		highScore.value = await misskeyApi('i/registry/get', {
			scope: ['dropAndFusionGame'],
			key: 'highScore:' + props.gameMode,
		});
	} catch (err) {
		highScore.value = null;
	}

	if (props.gameMode === 'yen') {
		try {
			yenTotal.value = await misskeyApi('i/registry/get', {
				scope: ['dropAndFusionGame'],
				key: 'yenTotal',
			});
		} catch (err: any) {
			if (err.code === 'NO_SUCH_KEY') {
				// nop
			} else {
				os.alert({
					type: 'error',
					text: i18n.ts.cannotLoad,
				});
				return;
			}
		}
	}

	/*
	const getVerticesFromSvg = async (path: string) => {
		const svgDoc = await fetch(path)
			.then((response) => response.text())
			.then((svgString) => {
				const parser = new DOMParser();
				return parser.parseFromString(svgString, 'image/svg+xml');
			});
		const pathDatas = svgDoc.querySelectorAll('path');
		if (!pathDatas) return;
		const vertices = Array.from(pathDatas).map((pathData) => {
			return Matter.Svg.pathToVertices(pathData);
		});
		return vertices;
	};

	getVerticesFromSvg('/client-assets/drop-and-fusion/sweets_monos/verts/doughnut_color.svg').then((vertices) => {
		console.log('doughnut_color', vertices);
	});
	*/

	await start();

	const bgmBuffer = await sound.loadAudio('/client-assets/drop-and-fusion/bgm_1.mp3');
	if (!bgmBuffer) return;
	bgmNodes = sound.createSourceNode(bgmBuffer, {
		volume: props.mute ? 0 : bgmVolume.value,
	});
	if (!bgmNodes) return;
	bgmNodes.soundSource.loop = true;
	bgmNodes.soundSource.start();
});

onUnmounted(() => {
	dispose();
	bgmNodes?.soundSource.stop();
});

onDeactivated(() => {
	dispose();
	bgmNodes?.soundSource.stop();
});

definePage(() => ({
	title: i18n.ts.bubbleGame,
	icon: 'ti ti-apple',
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

.transition_stock_move,
.transition_stock_enterActive,
.transition_stock_leaveActive {
	transition: opacity 0.4s cubic-bezier(0,.5,.5,1), transform 0.4s cubic-bezier(0,.5,.5,1) !important;
}
.transition_stock_enterFrom,
.transition_stock_leaveTo {
	opacity: 0;
	transform: scale(0.7);
}
.transition_stock_leaveActive {
	position: absolute;
}

.transition_picked_move,
.transition_picked_enterActive {
	transition: opacity 0.5s cubic-bezier(0,.5,.5,1), transform 0.5s cubic-bezier(0,.5,.5,1) !important;
}
.transition_picked_leaveActive {
	transition: all 0s !important;
}
.transition_picked_enterFrom,
.transition_picked_leaveTo {
	opacity: 0;
	transform: translateY(-50px);
}
.transition_picked_leaveActive {
	position: absolute;
}

.transition_combo_move,
.transition_combo_enterActive {
	transition: all 0s !important;
}
.transition_combo_leaveActive {
	transition: opacity 0.4s cubic-bezier(0,.5,.5,1), transform 0.4s cubic-bezier(0,.5,.5,1) !important;
}
.transition_combo_enterFrom,
.transition_combo_leaveTo {
	opacity: 0;
	transform: scale(0.7);
}
.transition_combo_leaveActive {
	position: absolute;
}

.shell {
	--paper: #e8f5ff;
	--ink: #204a6b;
	--trim: #4b9bc9;
	--rim: #2f6e98;
	--light: #f7fcff;
	--pattern: radial-gradient(circle, #ffffff80 29%, #79c6ec33 30% 33%, transparent 34%) 0 0 / 46px 46px,
		radial-gradient(circle, #8fd2f04d 15%, transparent 16%) 18px 20px / 46px 46px;
	container-type: inline-size;
}

.root {
	// The 3:4 canvas shares the page height with the score, title and controls.
	width: min(100% - 16px, clamp(280px, 75cqh - 164px, 600px));
	padding: 10px 0;
	container-type: inline-size;
	margin: 0 auto;
	color: var(--ink);
	font-variant-numeric: tabular-nums;
	user-select: none;

	* {
		user-select: none;
	}
}

.board {
	display: grid;
	grid-template-columns: minmax(0, 1fr);
	gap: 10px;
}

.credits {
	margin: 8px 0;
	color: var(--MI_THEME-fg);
	font-size: 0.8em;
	line-height: 1.6;
	text-align: center;
	overflow-wrap: anywhere;
	opacity: 0.8;
}

.loadingScreen {
	text-align: center;
	padding: 32px;
}

.readyGo_bg {
	position: absolute;
	top: 0;
	right: 0;
	bottom: 0;
	left: 0;
	z-index: 100;
	backdrop-filter: blur(4px);
}

.readyGo_ready,
.readyGo_go {
	position: absolute;
	top: 0;
	right: 0;
	bottom: 0;
	left: 0;
	display: flex;
	align-items: center;
	justify-content: center;
	z-index: 101;
	pointer-events: none;
}

.readyGo_img {
	display: block;
	width: 250px;
	max-width: 100%;
}

.title {
	color: var(--MI_THEME-fg);
	display: flex;
	align-items: center;
	gap: 8px;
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

.stage {
	container-type: inline-size;
	padding: clamp(9px, 2cqi, 16px);
	border-radius: 28px;
	background: var(--pattern), var(--paper);
	border: 2px solid var(--trim);
	box-shadow: inset 0 0 0 4px #ffffff35, 0 4px var(--rim);
}

.dashboard {
	display: grid;
	align-items: center;
	grid-template-columns: 1fr 26% 1fr;
	gap: 2%;
}

.meter {
	display: grid;
	text-align: center;
	background: var(--light);
	border-radius: 16px;
	padding: 1.8cqi 0;
	box-shadow: 0 2px var(--trim);
	font-size: clamp(11px, 3.3cqi, 14px);
	font-weight: bold;
	line-height: 1.35;

	b { font-size: clamp(15px, 5.4cqi, 22px); overflow-wrap: anywhere; }
}

.stockBox {
	display: grid;
	justify-items: center;
}

.miu {
	display: block;
	width: 70%;
	filter: drop-shadow(0 2px 1px #37203930);
}

.hold img {
	width: 6cqi;
	height: 6cqi;
	object-fit: contain;
}

.stock {
	position: relative;
	display: flex;
	align-items: flex-end;
	justify-content: center;
	gap: 1cqi;
	min-height: 7cqi;
	pointer-events: none;

	img { display: block; width: min(7cqi, 28px); height: auto; }
}

.canvas {
	position: relative;
	display: block;
	z-index: 1;
	width: 100% !important;
	height: auto !important;
	border-radius: 16px;
	pointer-events: none;
	user-select: none;
}

.mainFrameImg {
	position: absolute;
	top: 0;
	left: 0;
	display: block;
	width: 100%;
	height: 100%;
	pointer-events: none;
	user-select: none;
}

.gameContainer {
	position: relative;
	margin-top: -4cqi;
	overflow: hidden;
}

.combo {
	position: absolute;
	z-index: 3;
	top: 50%;
	width: 100%;
	text-align: center;
	font-weight: bold;
	font-style: oblique;
	color: #fff;
	-webkit-text-stroke: 1px rgb(255, 145, 0);
	text-shadow: 0 0 6px #0005;
	pointer-events: none;
	user-select: none;
}

.dropperContainer {
	width: 100%;
	position: absolute;
	top: 0;
	height: 100%;
	z-index: 2;
	pointer-events: none;
	user-select: none;
	will-change: left;
}

.currentMono {
	position: absolute;
	display: block;
	top: 12%;
	translate: -50% -50%;
	z-index: 2;
	filter: drop-shadow(0 6px 16px #0007);
}

.currentMonoArrow {
	position: absolute;
	bottom: 80%;
	left: -10px;
	z-index: 3;
	width: 20px;
	animation: currentMonoArrow 2s ease infinite;
}

.dropGuide {
	position: absolute;
	z-index: 3;
	top: 15%;
	bottom: calc(100% * 25 / 600);
	width: 2px;
	margin-left: -1px;
	background: #f002;
}

.gameOverLabel {
	translate: 0 -50%;
	position: absolute;
	z-index: 10;
	top: 50%;
	left: 0;
	right: 0;
	width: calc(100% - 50px);
	max-width: 320px;
	margin: auto;
	padding: 16px;
	box-sizing: border-box;
	border-radius: 16px;
	background: #0007;
	color: #fff;
	text-align: center;
	font-weight: bold;
}

.gameOverInner {
	display: grid;
	gap: 4px;
}

.gameOverImg {
	display: block;
	width: 200px;
	max-width: 100%;
	margin: 0 auto -5px;
}

.gameOver {
	.canvas {
		filter: grayscale(1);
	}
}

.replayIndicator {
	position: absolute;
	z-index: 10;
	bottom: 10px;
	left: 10px;
	padding: 6px 8px;
	border-radius: 6px;
	background: #0008;
	color: #f00;
	font-weight: bold;
	pointer-events: none;
}

.replayIndicatorText {
	animation: replayIndicator-blink 2s infinite;
}

.panel {
	padding: 14px 16px;
	border-radius: 20px;
	border: 2px solid color-mix(in srgb, var(--trim) 62%, var(--paper));
	background: var(--pattern), var(--paper);
	box-shadow: inset 0 0 0 3px #ffffff66;
}

.heading {
	display: flex;
	align-items: center;
	gap: 8px;
	margin-bottom: 10px;
	font-size: 1.05em;
	i { color: var(--trim); font-size: 1.3em; }
}

.recipe {
	display: flex;
	align-items: center;
	justify-content: space-between;
	margin: 0 1cqi 3cqi;

	img { width: 6.5cqi; height: 6.5cqi; object-fit: contain; }
}

.settings {
	display: grid;
	gap: 10px;
}

.controls, .actions {
	display: flex;
	align-items: center;
	gap: 8px;
	flex-wrap: wrap;
}

.controls { justify-content: space-between; }

.tool, .action {
	display: inline-flex;
	justify-content: center;
	align-items: center;
	gap: 6px;
	min-height: max(36px, 10cqi);
	border-radius: 999px;
	background: var(--light);
	color: var(--ink);
	font-weight: bold;
	box-shadow: 0 3px var(--trim);
	&:active { transform: translateY(2px); box-shadow: none; }
}

.tool {
	width: max(36px, 10cqi);
	border-radius: 50%;
	font-size: max(18px, 5cqi);
}

.action {
	padding: 0 4cqi;
	font-size: clamp(12px, 4cqi, 16px);
	i { font-size: 1.1em; }
}

.primary {
	background: var(--trim);
	color: white;
	box-shadow: 0 3px var(--rim);
}

.danger {
	background: #d96b6b;
	color: white;
	box-shadow: 0 3px #a74343;
}

.on {
	background: var(--rim);
	color: white;
	box-shadow: 0 3px #1f4d6d;
}

.progress {
	height: 10px;
	margin-bottom: 10px;
	border-radius: 999px;
	background: #0002;
	overflow: hidden;
	div {
		height: 100%;
		background: var(--trim);
		will-change: width;
	}
}

@keyframes replayIndicator-blink {
	0% { opacity: 1; }
	50% { opacity: 0; }
	100% { opacity: 1; }
}

@keyframes currentMonoArrow {
	0% { transform: translateY(0); }
	25% { transform: translateY(-8px); }
	50% { transform: translateY(0); }
	75% { transform: translateY(-8px); }
	100% { transform: translateY(0); }
}

@media (hover: hover) {
	.action:hover, .tool:hover, .hold:hover { filter: brightness(1.06); }
}

@media (prefers-reduced-motion: no-preference) {
	.combo { animation: appear 210ms ease-out; }
}

@keyframes appear {
	from { transform: scale(0.78); }
	65% { transform: scale(1.06); }
}
</style>
