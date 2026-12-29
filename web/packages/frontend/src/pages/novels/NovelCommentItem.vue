<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<article :class="$style.root">
	<MkA :to="'/@' + comment.username" :class="$style.avatarLink" :aria-label="'@' + comment.username">
		<MkAvatar v-if="user" :class="$style.avatar" :user="user"/>
		<span v-else :class="$style.avatarFallback">{{ comment.username.slice(0, 1).toUpperCase() }}</span>
	</MkA>
	<div :class="$style.main">
		<header :class="$style.header">
			<MkA :to="'/@' + comment.username" :class="$style.username">@{{ comment.username }}</MkA>
			<MkTime :time="comment.createdAt" :class="$style.time"/>
			<button
				v-if="comment.canDelete"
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
		</header>
		<div :class="$style.body">
			<span v-if="comment.replyUsername" :class="$style.target">{{ i18n.ts.reply }} <MkA :to="'/@' + comment.replyUsername">@{{ comment.replyUsername }}</MkA> </span>
			<MkMfm :text="comment.body"/>
		</div>
		<div v-if="$i || comment.likeCount" :class="$style.actions">
			<button
				v-if="$i"
				type="button"
				class="_button"
				:class="{ [$style.liked]: comment.liked }"
				:aria-pressed="comment.liked"
				:aria-label="comment.liked ? i18n.ts.unlike : i18n.ts.like"
				:title="comment.liked ? i18n.ts.unlike : i18n.ts.like"
				:disabled="liking"
				@click="toggleLike"
			>
				<i :class="comment.liked ? 'ti ti-heart-filled' : 'ti ti-heart'"></i>
				<span v-if="comment.likeCount">{{ comment.likeCount }}</span>
			</button>
			<span v-else><i class="ti ti-heart"></i> {{ comment.likeCount }}</span>
			<button v-if="$i" type="button" class="_button" @click="emit('reply', comment)">
				<i class="ti ti-arrow-back-up"></i> {{ i18n.ts.reply }}
			</button>
		</div>
	</div>
</article>
</template>

<script lang="ts" setup>
import { ref, watch } from 'vue';
import * as Misskey from 'misskey-js';
import { deleteNovelComment, setCommentLike } from './books.js';
import type { NovelComment } from './books.js';
import { $i } from '@/i.js';
import MkAvatar from '@/components/global/MkAvatar.vue';
import MkA from '@/components/global/MkA.vue';
import MkMfm from '@/components/global/MkMfm.js';
import MkTime from '@/components/global/MkTime.vue';
import { i18n } from '@/i18n.js';
import { misskeyApi } from '@/utility/misskey-api.js';

const props = defineProps<{
	comment: NovelComment;
}>();

const emit = defineEmits<{
	(ev: 'deleted', id: string): void;
	(ev: 'reply', comment: NovelComment): void;
	(ev: 'liked', liked: boolean, count: number): void;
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

const liking = ref(false);

async function toggleLike(): Promise<void> {
	if (liking.value) return;
	liking.value = true;
	const liked = !props.comment.liked;
	try {
		const result = await setCommentLike(props.comment.id, liked);
		emit('liked', liked, result.likeCount);
	} catch {
		window.alert(t.commentLikeFailed);
	} finally {
		liking.value = false;
	}
}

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
	display: grid;
	grid-template-columns: 34px minmax(0, 1fr);
	gap: 9px;
	align-items: start;
	min-width: 0;
	padding: 14px 0;

	& + & {
		border-top: 1px solid var(--MI_THEME-divider);
	}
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
	align-items: center;
	gap: 8px;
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
	color: color-mix(in srgb, var(--MI_THEME-fg) 62%, transparent);
	font-size: 0.7em;
}

.target {
	color: var(--MI_THEME-accent);
	margin-right: 4px;
}

.actions {
	display: flex;
	align-items: center;
	gap: 16px;
	margin-top: 4px;
	font-size: 0.78em;
	color: color-mix(in srgb, var(--MI_THEME-fg) 65%, transparent);

	button {
		display: inline-flex;
		align-items: center;
		gap: 5px;
		min-width: 28px;
		min-height: 28px;

		&:hover {
			color: var(--MI_THEME-accent);
		}
	}

	.liked {
		color: var(--MI_THEME-love, #e34d72);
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

.deleteButton {
	display: grid;
	place-items: center;
	flex-shrink: 0;
	margin: -4px 0 -4px auto;
	width: 28px;
	height: 28px;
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
