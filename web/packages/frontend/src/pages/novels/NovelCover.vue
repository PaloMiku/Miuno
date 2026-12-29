<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<span :class="[$style.cover, $style[size]]" :style="paletteStyle">
	<span v-if="!imageReady" :class="$style.placeholder">
		<span :class="$style.coverTitle">{{ book.title }}</span>
		<small v-if="size !== 'mini' && author" :class="$style.coverAuthor">{{ author }}</small>
	</span>
	<img
		v-if="showImage"
		:src="book.coverUrl ?? undefined"
		:class="[$style.coverImage, { [$style.loaded]: imageReady }]"
		alt=""
		loading="lazy"
		decoding="async"
		@load="imageReady = true"
		@error="onImageError"
	>
</span>
</template>

<script lang="ts" setup>
import { computed, ref, watch } from 'vue';
import type { BookSummary } from './books.js';

type CoverBook = Pick<BookSummary, 'id' | 'title' | 'username' | 'coverUrl'>;

type CoverPalette = {
	base: string;
	edge: string;
	ink: string;
	muted: string;
};

const COVER_PALETTES: readonly CoverPalette[] = [
	{ base: '#34577a', edge: '#1d3349', ink: '#f7f4ed', muted: '#d7d3cb' },
	{ base: '#6e476f', edge: '#3d2940', ink: '#f8f2ee', muted: '#ded2dc' },
	{ base: '#3d6958', edge: '#223f33', ink: '#f4f7f2', muted: '#cfdad4' },
	{ base: '#8a5142', edge: '#512e25', ink: '#faf3ec', muted: '#e2d2c5' },
	{ base: '#4d5b8b', edge: '#2b3559', ink: '#f4f5fb', muted: '#d3d6e5' },
	{ base: '#6b5c3b', edge: '#3d3421', ink: '#f8f4e8', muted: '#ddd4bf' },
	{ base: '#37656e', edge: '#1e3d44', ink: '#f2f7f7', muted: '#cedddf' },
	{ base: '#7a4258', edge: '#462431', ink: '#f9f1f4', muted: '#e0cfd6' },
];

const props = withDefaults(defineProps<{
	book: CoverBook;
	size?: 'card' | 'mini';
}>(), {
	size: 'card',
});

const coverFailed = ref(false);
const imageReady = ref(false);
const showImage = computed(() => Boolean(props.book.coverUrl) && !coverFailed.value);
const author = computed(() => props.book.username.trim());

function paletteIndexFor(id: string): number {
	let hash = 2166136261;
	for (let i = 0; i < id.length; i++) {
		hash ^= id.charCodeAt(i);
		hash = Math.imul(hash, 16777619);
	}
	return (hash >>> 0) % COVER_PALETTES.length;
}

const paletteStyle = computed(() => {
	const palette = COVER_PALETTES[paletteIndexFor(props.book.id)];
	return {
		'--cover-base': palette.base,
		'--cover-edge': palette.edge,
		'--cover-ink': palette.ink,
		'--cover-muted': palette.muted,
	};
});

function onImageError(): void {
	coverFailed.value = true;
	imageReady.value = false;
}

watch([() => props.book.id, () => props.book.coverUrl], () => {
	coverFailed.value = false;
	imageReady.value = false;
});
</script>

<style lang="scss" module>
.cover {
	position: relative;
	container-type: inline-size;
	display: block;
	box-sizing: border-box;
	width: 100%;
	aspect-ratio: 2 / 3;
	min-width: 0;
	overflow: hidden;
	border: solid 1px color-mix(in srgb, var(--MI_THEME-fg) 11%, transparent);
	border-radius: 4px 7px 7px 4px;
	background: linear-gradient(155deg, var(--cover-base), var(--cover-edge));
}

.mini {
	border-radius: 2px 4px 4px 2px;
}

.placeholder {
	position: absolute;
	inset: 0;
	display: flex;
	flex-direction: column;
	gap: clamp(4px, 5cqi, 9px);
	box-sizing: border-box;
	width: 100%;
	height: 100%;
	padding: 12% 11% 11%;
	color: var(--cover-ink);
	background: linear-gradient(155deg, var(--cover-base) 0%, var(--cover-edge) 100%);
	text-align: left;
}

.coverTitle {
	display: -webkit-box;
	max-width: 100%;
	overflow: hidden;
	color: var(--cover-ink);
	font-size: clamp(0.65rem, 12cqi, 0.95rem);
	font-weight: 700;
	line-height: 1.4;
	letter-spacing: 0.01em;
	overflow-wrap: anywhere;
	word-break: break-word;
	-webkit-box-orient: vertical;
	-webkit-line-clamp: 4;
}

.coverAuthor {
	margin-top: auto;
	max-width: 100%;
	overflow: hidden;
	color: var(--cover-muted);
	font-size: clamp(0.5rem, 8cqi, 0.68rem);
	line-height: 1.4;
	text-overflow: ellipsis;
	white-space: nowrap;
}

.mini .placeholder {
	gap: 2px;
	padding: 6px;
}

.mini .coverTitle {
	font-size: 0.56rem;
	line-height: 1.3;
	-webkit-line-clamp: 3;
}

.coverImage {
	position: absolute;
	inset: 0;
	display: block;
	width: 100%;
	height: 100%;
	object-fit: cover;
	opacity: 0;
}

.coverImage.loaded {
	opacity: 1;
}
</style>
