<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<article :class="$style.card">
	<MkA :to="to" :title="book.title" :class="$style.link">
		<NovelCover :book="book" :class="$style.cover"/>
		<strong :class="$style.title">{{ book.title }}</strong>
		<span v-if="book.username" :class="$style.author">{{ book.username }}</span>
	</MkA>
	<MkA
		v-if="progress && resumeTo"
		:to="resumeTo"
		:class="$style.resume"
		:title="resumeLabel"
		:aria-label="resumeLabel"
	>
		<i class="ti ti-player-play-filled"></i>{{ Math.round(progress.position / 100) }}%
	</MkA>
</article>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import NovelCover from './NovelCover.vue';
import type { BookSummary } from './books.js';
import { i18n } from '@/i18n.js';

const props = defineProps<{
	book: Pick<BookSummary, 'id' | 'title' | 'username' | 'coverUrl'>;
	to: string;
	resumeTo?: string;
	progress?: { chapterTitle: string; position: number } | null;
}>();

const resumeLabel = computed(() => [i18n.ts._novels.continueReading, props.book.title, props.progress?.chapterTitle].filter(Boolean).join(' · '));
</script>

<style lang="scss" module>
.card {
	position: relative;
	min-width: 0;
}

.link {
	display: block;
	color: inherit;

	&:hover, &:focus-visible {
		text-decoration: none;
		color: var(--MI_THEME-accent);
	}
}

.cover {
	box-shadow: 0 3px 8px rgb(0 0 0 / 12%);
}

.title,
.author {
	display: block;
	overflow: hidden;
	white-space: nowrap;
	text-overflow: ellipsis;
	line-height: 1.5;
}

.title {
	margin-top: 8px;
	font-size: 0.9em;
}

.author {
	color: color-mix(in srgb, var(--MI_THEME-fg) 66%, transparent);
	font-size: 0.8em;
}

.resume {
	position: absolute;
	top: 6px;
	right: 6px;
	display: flex;
	align-items: center;
	gap: 3px;
	padding: 5px 8px;
	border-radius: 999px;
	color: white;
	background: rgb(0 0 0 / 70%);
	font-size: 0.72em;
	font-variant-numeric: tabular-nums;

	&:hover, &:focus-visible {
		background: var(--MI_THEME-accent);
		color: var(--MI_THEME-fgOnAccent);
		text-decoration: none;
	}
}
</style>
