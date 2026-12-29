<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<div class="_spacer" style="--MI_SPACER-w: 860px;">
		<div :class="$style.marquee">
			<div :class="$style.banner">
				<img :src="lobbyImage" :alt="i18n.ts._arcade.gamesTitle" width="1000" height="500" @error="onLobbyImageError"/>
			</div>
		</div>
		<div :class="$style.toolbar">
			<h2><i class="ti ti-device-gamepad"></i> {{ lobby.title }}</h2>
			<button class="_button" :class="$style.dice" @click="playRandom">
				<i class="ti ti-dice"></i> {{ lobby.random }}
			</button>
		</div>
		<div :class="$style.shelf">
			<MkA v-for="game in shelfGames" :key="game.path" :to="game.path" :class="$style.game" :data-game="game.id">
				<div :class="$style.art">
					<div :class="$style.cover">
						<img :src="game.cover" alt="" width="1000" height="500"/>
					</div>
					<div v-if="game.id === 'lantern'" :class="$style.frameReward">
						<img src="/client-assets/lantern/frame.svg" alt=""/>
						{{ lantern.entranceReward }}
					</div>
				</div>
				<div :class="$style.caption">
					<div>
						<strong>{{ game.title }}</strong>
						<span v-if="game.badge" :class="$style.badge">{{ game.badge }}</span>
						<span :class="$style.description">{{ game.description }}</span>
					</div>
				</div>
			</MkA>
		</div>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { ref } from 'vue';
import { arcadeGames, gameTitle } from './arcade.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { useRouter } from '@/router.js';

const router = useRouter();
const lobby = i18n.ts._arcade._lobby;
const lobbyImage = ref('/client-assets/arcade/lobby.webp');
const onLobbyImageError = () => {
	lobbyImage.value = '/client-assets/miuno/brand/wordmark.svg';
};
const games = [
	...arcadeGames.map(id => ({
		id,
		path: '/games/' + id,
		cover: '/client-assets/arcade/' + id + '.webp',
		title: gameTitle(id),
		description: id === '2048' ? lobby.tiles : lobby[id],
		badge: '',
	})),
	{
		id: 'bubble',
		path: '/bubble-game',
		cover: '/client-assets/drop-and-fusion/logo.png',
		title: i18n.ts.bubbleGame,
		description: lobby.bubble,
		badge: '',
	},
	{
		id: 'reversi',
		path: '/reversi',
		cover: '/client-assets/reversi/logo.png',
		title: i18n.ts._reversi.reversi,
		description: lobby.reversi,
		badge: '',
	},
];

const lantern = i18n.ts._lantern;
const shelfGames = [{
	id: 'lantern',
	path: '/games/lantern',
	cover: '/client-assets/arcade/lantern.webp',
	title: lantern.title,
	description: lantern.help,
	badge: lantern.season,
}, ...games];

function playRandom() {
	router.pushByPath(games[Math.floor(Math.random() * games.length)].path);
}

definePage(() => ({
	title: i18n.ts._arcade.gamesTitle,
	icon: 'ti ti-device-gamepad',
}));
</script>

<style module lang="scss">
.marquee {
	display: grid;
	place-items: center;
	border-radius: clamp(18px, 4cqi, 28px);
	background:
		linear-gradient(#af8fd51a 1px, transparent 1px) center / 20px 20px,
		linear-gradient(90deg, #af8fd51a 1px, transparent 1px) center / 20px 20px,
		color-mix(in srgb, #c9abff 23%, var(--MI_THEME-panel));

	.banner {
		--tag-y: 23%;
		--tag-x: 10%;
		width: clamp(214px, 48%, 364px);
		max-width: 94%;
		margin: 6px 0;
	}
}

.banner, .cover {
	position: relative;
	aspect-ratio: 2;

	img {
		display: block;
		width: 100%;
		height: 100%;
		object-fit: contain;
	}
}

.toolbar, .toolbar h2, .dice, .caption {
	display: flex;
	align-items: center;
	gap: 8px;
}

.toolbar {
	justify-content: space-between;
	flex-wrap: wrap;
	margin: clamp(18px, 3cqi, 26px) 0 16px;

	h2 {
		font-size: clamp(16px, 3.6cqi, 21px);
		margin: 0;

		i { font-size: 1.3em; color: #a27ad7; }
	}
}

.dice {
	font-size: 0.88em;
	font-weight: bold;
	background: #7351aa;
	color: white;
	border-radius: 24px;
	padding: 9px 16px;
	box-shadow: 0 3px #51387c;

	i { font-size: 1.25em; }
	&:active { transform: translateY(2px); box-shadow: none; }
}

.frameReward {
	position: absolute;
	left: 50%;
	bottom: 7px;
	transform: translateX(-50%);
	display: flex;
	align-items: center;
	gap: 6px;
	padding: 2px 10px;
	border-radius: 999px;
	background: #fff7e3e6;
	color: #932834;
	font-size: .72em;
	font-weight: bold;
	line-height: 1.35;
	white-space: nowrap;

	img {
		width: 22px;
		height: 22px;
		flex: none;
		transform: scale(1.35);
	}
}

.shelf {
	display: grid;
	grid-template-columns: repeat(6, minmax(0, 1fr));
	gap: clamp(14px, 2.4cqi, 20px);
	padding-bottom: 5px;
}

.game {
	display: flex;
	flex-direction: column;
	grid-column: span 2;
	border-radius: 21px;
	background: var(--MI_THEME-panel);
	border: 2px solid color-mix(in srgb, var(--ink) 48%, var(--MI_THEME-panel));
	overflow: hidden;

	&:focus-visible {
		outline: 3px solid var(--MI_THEME-accent);
		outline-offset: 4px;
	}

	&[data-game="lantern"] {
		--ink: #ac283a;
		--paper: #ffe7cc;
		--pattern: radial-gradient(circle, #fff9dc 1.5px, transparent 2px) 0 0 / 22px 22px,
			linear-gradient(120deg, #ffd67a88, transparent 52%, #ff8c833d);
		border-color: #e7a340;
		box-shadow: 0 3px 12px #d77c2426;

		.caption > div {
			display: flex;
			flex-wrap: wrap;
			align-items: center;
			gap: 0 8px;
		}

		.caption .badge {
			width: fit-content;
			margin-top: 0;
			padding: 3px 9px;
			background: var(--ink);
			color: #fff0b8;
			border-radius: 12px;
			font-size: .76em;
			font-weight: bold;
			opacity: 1;

			&::before { content: '✦ '; }
		}

		.caption .description { flex-basis: 100%; }
	}

	&[data-game="lantern"] ~ .game {
		grid-column: span 2;
	}

	&[data-game="2048"] {
		--ink: #ae5926;
		--paper: #ffebc5;
		--pattern: repeating-linear-gradient(90deg, #e9982414 0 12px, transparent 12px 24px),
			repeating-linear-gradient(#e9982414 0 12px, transparent 12px 24px);
	}

	&[data-game="mines"] {
		--ink: #427746;
		--tag-y: 16%;
		--paper: #ddf3c4;
		--pattern: radial-gradient(#6fa04d40 1.6px, transparent 2px) 0 0 / 15px 15px;
	}

	&[data-game="tower"] {
		--ink: #8761bd;
		--paper: #e8daff;
		--pattern: radial-gradient(#fff 1.7px, transparent 2px) 0 0 / 24px 24px,
			radial-gradient(#ad8beb55 1px, transparent 2px) 12px 12px / 24px 24px;
	}

	&[data-game="bubble"] {
		grid-column: span 3;
		--ink: #31769c;
		--paper: #cfeeff;
		--pattern: radial-gradient(circle, #ffffff26 29%, #fffa 30% 33%, transparent 34%) 0 0 / 65px 65px,
			radial-gradient(circle, #fff8 15%, transparent 16%) 25px 28px / 65px 65px;
	}

	&[data-game="reversi"] {
		grid-column: span 3;
		--ink: #377667;
		--paper: #ceeedd;
		--pattern: conic-gradient(#5daa8721 25%, transparent 0 50%, #5daa8721 0 75%, transparent 0) 0 0 / 42px 42px;
	}
}

.art {
	position: relative;
	display: grid;
	place-items: center;
	height: clamp(114px, 17.5cqi, 154px);
	background: var(--pattern), var(--paper);
}

.cover {
	width: min(93%, 31cqi, 280px);
}

.caption {
	padding: 13px 15px;
	flex: 1;
	justify-content: space-between;

	strong, span { display: block; }
	strong { font-size: 1.08em; }
	span { opacity: 0.8; font-size: 0.84em; margin-top: 4px; }
}

@container (max-width: 620px) {
	.shelf { display: flex; flex-direction: column; }
	.game { flex-direction: row; border-radius: 16px; }
	.art { width: 44%; height: auto; min-height: 86px; }
	.caption {
		font-size: 0.94em;
		padding: 10px;
	}
	.cover { width: 96%; }
	.dice { padding: 8px 12px; }
}

@media (prefers-reduced-motion: no-preference) {
	.game, .cover, .dice i { transition: transform 180ms ease-out; }
	@media (hover: hover) {
		.game:hover { transform: translateY(-3px); }
		.game:hover .cover { transform: scale(1.045) rotate(-2deg); }
		.dice:hover i { transform: rotate(45deg); }
	}
}
</style>
