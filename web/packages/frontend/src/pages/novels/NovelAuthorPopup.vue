<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkModal
	ref="modal"
	v-slot="{ maxHeight }"
	:anchorElement="anchorElement"
	:transparentBg="true"
	:zPriority="'high'"
	@click="modal?.close()"
	@closed="emit('closed')"
	@esc="modal?.close()"
>
	<div class="_popup _shadow" :class="$style.popup" :style="{ maxHeight: maxHeight ? maxHeight + 'px' : '' }">
		<div :class="$style.summary">
			<MkA :to="bookPath(book.id)" :aria-label="book.title" tabindex="-1" @click.passive="modal?.close()">
				<NovelCover :book="detail ?? { ...book, coverUrl: null }" size="mini"/>
			</MkA>
			<div :class="$style.info">
				<MkA :class="$style.title" :to="bookPath(book.id)" @click.passive="modal?.close()">
					{{ book.title }} <i class="ti ti-chevron-right" aria-hidden="true"></i>
				</MkA>
				<NovelAuthor :class="$style.author" :username="book.username" @click.passive="modal?.close()"/>
				<small v-if="detail">{{ i18n.tsx._novels.totalChapters({ n: detail.chapterCount }) }}</small>
			</div>
		</div>
		<p v-if="book.description" :class="$style.description">{{ book.description }}</p>
		<div :class="$style.chapter">
			<i class="ti ti-book" aria-hidden="true"></i>
			<span>{{ chapterTitle }}</span>
			<strong>{{ length.toLocaleString() }} {{ i18n.ts._novels.characters }}</strong>
		</div>
	</div>
</MkModal>
</template>

<script lang="ts" setup>
import { onMounted, onUnmounted, shallowRef, useTemplateRef } from 'vue';
import NovelAuthor from './NovelAuthor.vue';
import NovelCover from './NovelCover.vue';
import { bookPath, fetchBook } from './books.js';
import type { BookDetail, ChapterContext } from './books.js';
import MkModal from '@/components/MkModal.vue';
import { i18n } from '@/i18n.js';

const props = defineProps<{
	book: ChapterContext['book'];
	chapterTitle: string;
	length: number;
	anchorElement: HTMLElement | null;
}>();

const emit = defineEmits<{
	(ev: 'closed'): void;
}>();

const modal = useTemplateRef('modal');
const detail = shallowRef<BookDetail | null>(null);
const controller = new AbortController();
onMounted(async () => {
	detail.value = await fetchBook(props.book.id, controller.signal).catch(() => null);
});
onUnmounted(() => controller.abort());
</script>

<style lang="scss" module>
.popup {
	box-sizing: border-box;
	width: min(340px, calc(100vw - 32px));
	padding: 16px;
	overflow: auto;
	overflow-wrap: anywhere;
	font-size: 0.9em;
}

.summary {
	display: grid;
	grid-template-columns: 64px minmax(0, 1fr);
	align-items: center;
	gap: 14px;
}

.info {
	display: flex;
	flex-direction: column;
	align-items: flex-start;
	gap: 8px;

	small {
		opacity: 0.7;
	}
}

.title {
	font-size: 1.15em;
	font-weight: bold;

	i {
		font-size: 0.75em;
		opacity: 0.6;
	}
}

.author {
	--novel-author-avatar: 22px;
}

.description {
	display: -webkit-box;
	-webkit-box-orient: vertical;
	-webkit-line-clamp: 3;
	overflow: hidden;
	margin: 12px 0 0;
	line-height: 1.6;
	opacity: 0.75;
}

.chapter {
	display: flex;
	align-items: center;
	gap: 8px;
	margin-top: 14px;
	padding-top: 12px;
	border-top: 1px solid var(--MI_THEME-divider);
	font-weight: 600;

	i, strong {
		color: var(--MI_THEME-accent);
	}

	strong {
		margin-left: auto;
		white-space: nowrap;
	}
}
</style>
