<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="$style.panel">
	<nav :class="$style.tabs" role="tablist">
		<button
			type="button"
			role="tab"
			class="_button"
			:class="[$style.tab, tab === 'chapter' && $style.tabActive]"
			:aria-selected="tab === 'chapter'"
			@click="tab = 'chapter'"
		>
			{{ t.commentChapterTab }}
		</button>
		<button
			type="button"
			role="tab"
			class="_button"
			:class="[$style.tab, tab === 'paragraph' && $style.tabActive]"
			:aria-selected="tab === 'paragraph'"
			@click="tab = 'paragraph'"
		>
			{{ t.commentParagraphTab }}
		</button>
		<button
			type="button"
			role="tab"
			class="_button"
			:class="[$style.tab, tab === 'book' && $style.tabActive]"
			:aria-selected="tab === 'book'"
			@click="tab = 'book'"
		>
			{{ t.commentBookTab }}
		</button>
	</nav>
	<div :key="scope" ref="listEl" :class="$style.body">
		<section :class="$style.section">
			<div v-if="tab === 'paragraph' && selectedParagraph != null" :class="$style.paragraphLabel">
				{{ t.commentParagraph.replace('{n}', String(selectedParagraph + 1)) }}
			</div>
			<div v-if="!hasTarget" :class="$style.stateBox">
				<i class="ti ti-message"></i>
				<span>{{ t.commentSelectParagraph }}</span>
			</div>
			<div v-else :class="$style.list">
				<NovelCommentItem
					v-for="comment in comments"
					:key="comment.id"
					:data-comment-id="comment.id"
					:class="{ [$style.focused]: comment.id === props.focusId }"
					:comment="comment"
					@deleted="onDeleted"
					@reply="startReply"
					@liked="(liked, count) => updateLike(comment, liked, count)"
				/>
				<div v-if="loadFailed" :class="$style.stateBox">
					<span :class="$style.error">{{ t.commentLoadFailed }}</span>
					<MkButton small @click="load(comments.length === 0)">{{ t.commentRetry }}</MkButton>
				</div>
				<div v-else-if="loading" :class="$style.stateBox">
					<MkLoading mini/>
					<span>{{ t.commentLoading }}</span>
				</div>
				<div v-else-if="comments.length === 0" :class="$style.stateBox">{{ t.commentEmpty }}</div>
				<MkButton v-else-if="hasMore" small :class="$style.moreButton" @click="load(false)">
					{{ t.commentLoadMore }}
				</MkButton>
			</div>
		</section>
	</div>
	<footer v-if="hasTarget" :class="$style.footer">
		<div v-if="!$i" :class="$style.loginHint">
			<span>{{ t.commentLoginRequired }}</span>
			<MkA to="/signin" :class="$style.loginLink">{{ i18n.ts.login }}</MkA>
		</div>
		<form v-else :class="$style.composer" @submit.prevent="submit">
			<div v-if="draft.reply" :class="$style.replyTarget">
				<span><i class="ti ti-arrow-back-up"></i> {{ i18n.ts.reply }} @{{ draft.reply.username }}</span>
				<button type="button" class="_button" :aria-label="i18n.ts.cancel" @click="draft.reply = null">
					<i class="ti ti-x"></i>
				</button>
			</div>
			<div :class="$style.composerField">
				<textarea
					ref="inputEl"
					v-model="draft.body"
					:class="$style.textarea"
					rows="1"
					maxlength="2000"
					:disabled="draft.saving"
					:placeholder="t.commentPlaceholder"
				></textarea>
				<MkButton
					type="submit"
					primary rounded iconOnly
					:aria-label="draft.reply ? i18n.ts.reply : t.commentSubmit"
					:title="draft.reply ? i18n.ts.reply : t.commentSubmit"
					:disabled="draft.saving || draft.body.trim() === ''"
					:wait="draft.saving"
				>
					<i class="ti ti-send" aria-hidden="true"></i>
				</MkButton>
			</div>
			<span v-if="draft.failed" role="alert" :class="$style.error">{{ t.commentFailed }}</span>
		</form>
	</footer>
</div>
</template>

<script lang="ts" setup>
import { computed, nextTick, onBeforeUnmount, reactive, ref, useTemplateRef, watch } from 'vue';
import NovelCommentItem from './NovelCommentItem.vue';
import {
	createBookComment,
	createChapterComment,
	createParagraphComment,
	fetchBookComments,
	fetchChapterComments,
	fetchParagraphComments,
	replyToComment,
} from './books.js';
import type { NovelComment } from './books.js';
import MkA from '@/components/global/MkA.vue';
import MkLoading from '@/components/global/MkLoading.vue';
import MkButton from '@/components/MkButton.vue';
import { i18n } from '@/i18n.js';
import { $i } from '@/i.js';

export type CommentTab = 'chapter' | 'paragraph' | 'book';

const PAGE_SIZE = 30;
const props = defineProps<{ bookId: string; chapterId: string; focusId?: string }>();
const emit = defineEmits<{ (ev: 'refreshCounts'): void }>();
const tab = defineModel<CommentTab>('tab', { required: true });
const selectedParagraph = defineModel<number | null>('selectedParagraph', { required: true });
const t = i18n.ts._novels;
const hasTarget = computed(() => tab.value !== 'paragraph' || selectedParagraph.value != null);
const scope = computed(() => tab.value === 'paragraph' ? 'paragraph-' + selectedParagraph.value : tab.value);
const listEl = useTemplateRef('listEl');
const inputEl = useTemplateRef('inputEl');
const comments = ref<NovelComment[]>([]);
const loading = ref(false);
const loadFailed = ref(false);
const hasMore = ref(false);
let request: AbortController | null = null;

function newDraft() {
	return { body: '', reply: null as NovelComment | null, saving: false, failed: false };
}

const drafts = reactive({ chapter: newDraft(), paragraph: newDraft(), book: newDraft() });
const draft = computed(() => drafts[tab.value]);

function fetchPage(signal: AbortSignal, untilId?: string, commentId?: string) {
	if (tab.value === 'book') return fetchBookComments(props.bookId, untilId, signal, commentId);
	if (tab.value === 'paragraph' && selectedParagraph.value != null) {
		return fetchParagraphComments(props.chapterId, selectedParagraph.value, untilId, signal, commentId);
	}
	return fetchChapterComments(props.chapterId, untilId, signal, commentId);
}

let cursor: string | undefined;

async function load(reset: boolean): Promise<void> {
	if (reset) {
		request?.abort();
		comments.value = [];
		cursor = undefined;
		hasMore.value = false;
		if (listEl.value) listEl.value.scrollTop = 0;
	} else if (loading.value) {
		return;
	}
	if (!hasTarget.value) return;
	const current = new AbortController();
	request = current;
	loading.value = true;
	loadFailed.value = false;
	try {
		const items = await fetchPage(current.signal, cursor);
		const focus = reset ? props.focusId : undefined;
		const extraTarget = focus != null && !items.some(item => item.id === focus)
			? (await fetchPage(current.signal, undefined, focus))[0]
			: undefined;
		if (current.signal.aborted) return;
		const known = new Set(comments.value.map(item => item.id));
		const incoming = items.filter(item => !known.has(item.id));
		if (extraTarget && !known.has(extraTarget.id)) incoming.push(extraTarget);
		comments.value.push(...incoming);
		comments.value.sort((a, b) => a.id < b.id ? 1 : a.id > b.id ? -1 : 0);
		cursor = items.at(-1)?.id;
		hasMore.value = items.length === PAGE_SIZE;
	} catch {
		if (!current.signal.aborted) loadFailed.value = true;
	} finally {
		if (!current.signal.aborted) loading.value = false;
	}
}

function startReply(comment: NovelComment): void {
	if (draft.value.saving) return;
	draft.value.reply = comment;
	draft.value.failed = false;
	inputEl.value?.focus();
}

function updateLike(comment: NovelComment, liked: boolean, count: number): void {
	comment.liked = liked;
	comment.likeCount = count;
}

function onDeleted(id: string): void {
	comments.value = comments.value.filter(comment => comment.id !== id);
	for (const comment of comments.value) {
		if (comment.replyId === id) {
			comment.replyId = null;
			comment.replyUsername = null;
		}
	}
	if (draft.value.reply?.id === id) draft.value.reply = null;
	if (tab.value === 'paragraph') emit('refreshCounts');
	if (!comments.value.length && hasMore.value) void load(true);
}

async function submit(): Promise<void> {
	const current = draft.value;
	const body = current.body.trim();
	if (current.saving || !body || !hasTarget.value) return;
	const target = tab.value;
	current.failed = false;
	current.saving = true;
	try {
		if (current.reply) {
			await replyToComment(current.reply.id, body);
		} else if (target === 'book') {
			await createBookComment(props.bookId, body);
		} else if (target === 'paragraph' && selectedParagraph.value != null) {
			await createParagraphComment(props.chapterId, selectedParagraph.value, body);
		} else {
			await createChapterComment(props.chapterId, body);
		}
		current.body = '';
		current.reply = null;
		if (target === 'paragraph') emit('refreshCounts');
		if (current === draft.value) void load(true);
	} catch {
		current.failed = true;
	} finally {
		current.saving = false;
	}
}

watch(selectedParagraph, () => {
	drafts.paragraph = newDraft();
});
watch([scope, () => props.focusId], async () => {
	const focus = props.focusId;
	await load(true);
	if (!focus || focus !== props.focusId || loading.value) return;
	await nextTick();
	listEl.value?.querySelector(`[data-comment-id="${focus}"]`)?.scrollIntoView({ block: 'center' });
}, { immediate: true });
onBeforeUnmount(() => request?.abort());
</script>

<style lang="scss" module>
.focused {
	background: color-mix(in srgb, var(--MI_THEME-accent) 9%, transparent);
}

.panel {
	display: flex;
	flex-direction: column;
	flex: 1;
	min-height: 0;
}

.tabs {
	display: flex;
	flex-shrink: 0;
	padding: 0 12px;
	border-bottom: 1px solid var(--MI_THEME-divider);
}

.tab {
	flex: 1 1 auto;
	min-width: 0;
	padding: 14px 4px;
	border-bottom: 2px solid transparent;
	color: color-mix(in srgb, var(--MI_THEME-fg) 68%, transparent);
	font-size: 0.84em;
	line-height: 1.4;
	overflow-wrap: anywhere;
	transition: color 0.15s, border-color 0.15s;

	&:hover {
		color: var(--MI_THEME-fg);
	}
}

.tabActive {
	border-bottom-color: var(--MI_THEME-accent);
	color: var(--MI_THEME-accent);
	font-weight: 600;
}

.body {
	flex: 1;
	min-height: 0;
	overflow-y: auto;
	overscroll-behavior: contain;
}

.section {
	padding: 0 16px 12px;
}

.footer {
	flex-shrink: 0;
	padding: 10px 16px calc(10px + env(safe-area-inset-bottom, 0px));
	border-top: 1px solid var(--MI_THEME-divider);
}

.composer {
	display: grid;
	gap: 6px;
	margin: 0;
}

.composerField {
	display: grid;
	grid-template-columns: minmax(0, 1fr) auto;
	align-items: center;
	gap: 6px;
	padding: 4px 4px 4px 12px;
	border: solid 1px var(--MI_THEME-panel);
	border-radius: 6px;
	background: var(--MI_THEME-panel);
	transition: border-color 0.1s ease-out;

	&:hover {
		border-color: var(--MI_THEME-inputBorderHover);
	}

	&:focus-within {
		border-color: var(--MI_THEME-accent);
	}
}

.replyTarget {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 8px;
	font-size: 0.82em;
	color: var(--MI_THEME-accent);

	span {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	button {
		flex-shrink: 0;
		width: 28px;
		height: 28px;
	}
}

.textarea {
	box-sizing: border-box;
	width: 100%;
	min-width: 0;
	field-sizing: content;
	min-height: calc(1lh + 10px);
	max-height: min(calc(6lh + 10px), 30dvh);
	padding: 5px 0;
	resize: none;
	border: 0;
	outline: none;
	background: transparent;
	color: var(--MI_THEME-fg);
	font: inherit;
	font-size: 0.9em;
	line-height: 1.5;
	overscroll-behavior: contain;

	&:placeholder-shown {
		height: calc(1lh + 10px);
	}

	&::placeholder {
		white-space: nowrap;
		text-overflow: ellipsis;
	}
}

.error {
	margin-right: auto;
	color: var(--MI_THEME-error, #e5484d);
	font-size: 0.74em;
	line-height: 1.4;
}

.loginHint {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 6px 10px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 58%, transparent);
	font-size: 0.78em;
}

.loginLink {
	color: var(--MI_THEME-accent);
	font-weight: 600;
}

.paragraphLabel {
	padding-top: 14px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 62%, transparent);
	font-size: 0.76em;
	font-weight: 600;
}

.stateBox {
	display: flex;
	flex-direction: column;
	align-items: center;
	gap: 8px;
	padding: 20px 12px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 52%, transparent);
	font-size: 0.78em;
	line-height: 1.5;
	text-align: center;

	i {
		font-size: 1.5em;
		opacity: 0.6;
	}
}

.list {
	display: flex;
	flex-direction: column;
}

.moreButton {
	align-self: center;
	margin-top: 2px;
}
</style>
