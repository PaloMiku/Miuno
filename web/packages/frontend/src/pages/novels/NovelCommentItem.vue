<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<article :class="$style.root">
	<div :class="$style.article">
		<MkA :to="'/@' + comment.username" :class="$style.avatarLink" :aria-label="'@' + comment.username">
			<MkAvatar v-if="user" :class="$style.avatar" :user="user"/>
			<span v-else :class="$style.avatarFallback">{{ comment.username.slice(0, 1).toUpperCase() }}</span>
		</MkA>
		<div :class="$style.main">
			<header :class="$style.header">
				<MkA :to="'/@' + comment.username" :class="$style.username">@{{ comment.username }}</MkA>
				<MkTime :time="comment.createdAt" :class="$style.time"/>
			</header>
			<div v-if="comment.kind === 'review' && comment.rating != null" :class="$style.rating" :aria-label="`${comment.rating} / 5`">
				<span aria-hidden="true">{{ '★'.repeat(comment.rating) }}{{ '☆'.repeat(5 - comment.rating) }}</span>
				<strong>{{ comment.rating }}.0</strong>
			</div>
			<div v-if="comment.body !== ''" :class="$style.body">
				<MkMfm :text="comment.body"/>
			</div>
			<footer v-if="comment.canDelete" :class="$style.footer">
				<button
					type="button"
					class="_button"
					:class="$style.deleteButton"
					:disabled="deleting"
					:aria-label="t.commentDelete"
					:title="t.commentDelete"
					@click="remove"
				>
					<i class="ti ti-trash"></i>
				</button>
			</footer>
		</div>
	</div>
</article>
</template>

<script lang="ts" setup>
import { ref, watch } from 'vue';
import * as Misskey from 'misskey-js';
import { deleteNovelComment } from './books.js';
import MkAvatar from '@/components/global/MkAvatar.vue';
import MkA from '@/components/global/MkA.vue';
import MkMfm from '@/components/global/MkMfm.js';
import MkTime from '@/components/global/MkTime.vue';
import { i18n } from '@/i18n.js';
import { misskeyApi } from '@/utility/misskey-api.js';

export type NovelCommentItemData = {
	id: string;
	userId: string;
	username: string;
	bookId: string;
	chapterId: string | null;
	kind: string;
	paragraphIndex: number | null;
	rating: number | null;
	body: string;
	createdAt: string;
	canDelete: boolean;
};

const props = defineProps<{
	comment: NovelCommentItemData;
}>();

const emit = defineEmits<{
	(ev: 'deleted', id: string): void;
}>();

const t = i18n.ts._novels;
const users = new Map<string, Promise<Misskey.entities.UserDetailed | null>>();
const user = ref<Misskey.entities.UserDetailed | null>(null);
const deleting = ref(false);

function loadUser(username: string): Promise<Misskey.entities.UserDetailed | null> {
	let promise = users.get(username);
	if (promise == null) {
		promise = misskeyApi<Misskey.entities.UserDetailed>('users/show', { username })
			.then(value => value)
			.catch(() => {
				users.delete(username);
				return null;
			});
		users.set(username, promise);
	}
	return promise;
}

watch(() => props.comment.username, async (username) => {
	user.value = null;
	const loaded = await loadUser(username);
	if (props.comment.username === username) user.value = loaded;
}, { immediate: true });

async function remove(): Promise<void> {
	if (deleting.value) return;
	if (!window.confirm(t.commentDeleteConfirm)) return;
	deleting.value = true;
	try {
		await deleteNovelComment(props.comment.id);
		emit('deleted', props.comment.id);
	} catch {
		window.alert(t.commentDeleteFailed);
	} finally {
		deleting.value = false;
	}
}
</script>

<style lang="scss" module>
.root {
	min-width: 0;
	padding: 10px 12px;
	border: solid 0.5px color-mix(in srgb, var(--MI_THEME-fg) 10%, transparent);
	border-radius: 10px;
	background: color-mix(in srgb, var(--MI_THEME-panel, var(--MI_THEME-bg)) 55%, var(--MI_THEME-bg));
}

.article {
	display: grid;
	grid-template-columns: 34px minmax(0, 1fr);
	gap: 9px;
	align-items: start;
}

.avatarLink {
	flex-shrink: 0;
	width: 34px;
	height: 34px;
	border-radius: 999px;
	overflow: clip;
}

.avatar {
	width: 100%;
	height: 100%;
}

.avatarFallback {
	display: grid;
	width: 100%;
	height: 100%;
	place-items: center;
	border-radius: 999px;
	background: var(--MI_THEME-accentedBg);
	color: var(--MI_THEME-accent);
	font-size: 0.9em;
	font-weight: 700;
}

.main {
	min-width: 0;
}

.header {
	display: flex;
	align-items: baseline;
	flex-wrap: wrap;
	gap: 2px 8px;
	min-width: 0;
	line-height: 1.4;
}

.username {
	min-width: 0;
	overflow: hidden;
	color: var(--MI_THEME-fg);
	font-size: 0.84em;
	font-weight: 700;
	text-overflow: ellipsis;
	white-space: nowrap;

	&:hover {
		color: var(--MI_THEME-accent);
		text-decoration: none;
	}
}

.time {
	flex-shrink: 0;
	color: color-mix(in srgb, var(--MI_THEME-fg) 48%, transparent);
	font-size: 0.7em;
}

.rating {
	display: flex;
	align-items: center;
	gap: 5px;
	margin-top: 4px;
	color: #f59e0b;
	font-size: 0.78em;
	letter-spacing: 0.04em;

	strong {
		color: color-mix(in srgb, var(--MI_THEME-fg) 68%, transparent);
		font-size: 0.88em;
		font-variant-numeric: tabular-nums;
		letter-spacing: 0;
	}
}

.body {
	margin-top: 6px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 90%, transparent);
	font-size: 0.86em;
	line-height: 1.65;
	overflow-wrap: anywhere;

	:global(pre),
	:global(.mfm-math-block) {
		max-width: 100%;
		overflow-x: auto;
	}
}

.footer {
	display: flex;
	justify-content: flex-end;
	margin-top: 4px;
}

.deleteButton {
	display: grid;
	place-items: center;
	width: 24px;
	height: 24px;
	border-radius: 6px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 46%, transparent);
	font-size: 0.76em;

	&:hover:not(:disabled) {
		background: color-mix(in srgb, var(--MI_THEME-error, #e5484d) 12%, transparent);
		color: var(--MI_THEME-error, #e5484d);
	}

	&:disabled {
		opacity: 0.45;
	}
}
</style>
