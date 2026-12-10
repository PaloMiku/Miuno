<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="_spacer" style="--MI_SPACER-w: 1000px;">
	<div v-if="isSelf" :class="$style.ownActions">
		<MkButton primary @click="writePost"><i class="ti ti-pencil"></i> {{ i18n.ts._blog.write }}</MkButton>
	</div>
	<MkLoading v-if="loading"/>
	<MkError v-else-if="error && posts.length === 0" @retry="load(true)"/>
	<div v-else-if="posts.length > 0" :class="$style.list">
		<div v-for="post in posts" :key="post.id">
			<MkBlogPostCard :post="post"/>
			<div v-if="isSelf" :class="$style.actions">
				<MkButton small @click="editPost(post)"><i class="ti ti-pencil"></i> {{ i18n.ts._blog.edit }}</MkButton>
				<MkButton v-if="post.state !== 'published'" small primary @click="act(post, 'publish')"><i class="ti ti-send"></i> {{ i18n.ts._blog.publish }}</MkButton>
				<MkButton v-if="post.state === 'published'" small @click="act(post, 'unpublish')"><i class="ti ti-pencil"></i> {{ i18n.ts._blog.unpublish }}</MkButton>
				<MkButton v-if="post.state === 'published'" small @click="act(post, 'archive')"><i class="ti ti-archive"></i> {{ i18n.ts._blog.archive }}</MkButton>
				<MkButton small @click="act(post, 'pin')"><i class="ti ti-pin"></i> {{ post.pinned ? i18n.ts._blog.unpin : i18n.ts._blog.pin }}</MkButton>
				<MkButton small danger @click="act(post, 'delete')"><i class="ti ti-trash"></i> {{ i18n.ts._blog.deletePost }}</MkButton>
			</div>
		</div>
	</div>
	<div v-else class="_panel" :class="$style.empty">{{ i18n.ts._blog.noPosts }}</div>

	<div v-if="error && posts.length > 0" :class="$style.loadError">
		<MkButton small @click="load(false)"><i class="ti ti-refresh"></i> {{ i18n.ts.retry }}</MkButton>
	</div>
	<div v-if="hasMore && posts.length > 0" :class="$style.more">
		<MkButton :disabled="loadingMore" @click="load(false)">{{ i18n.ts.loadMore }}</MkButton>
	</div>
</div>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref, watch } from 'vue';
import type * as Misskey from 'misskey-js';
import type { BlogPost } from '../../../../../../sdk/typescript/src/miuno.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { i18n } from '@/i18n.js';
import { $i } from '@/i.js';
import * as os from '@/os.js';
import MkButton from '@/components/MkButton.vue';
import MkBlogPostCard from '@/components/MkBlogPostCard.vue';

const props = defineProps<{
	user: Misskey.entities.User;
}>();

const isSelf = computed(() => !!$i && $i.id === props.user.id);

const limit = 20;

const posts = ref<BlogPost[]>([]);
const loading = ref(true);
const loadingMore = ref(false);
const error = ref(false);
const hasMore = ref(false);

async function load(reset: boolean): Promise<void> {
	if (reset) {
		loading.value = true;
		posts.value = [];
	} else {
		if (loadingMore.value || !hasMore.value) return;
		loadingMore.value = true;
	}
	error.value = false;
	try {
		if (isSelf.value) {
			const result = await miunoApi('miuno/blog/post/mine', {
				limit,
				offset: reset ? 0 : posts.value.length,
			});
			posts.value = reset ? result.posts : [...posts.value, ...result.posts];
			hasMore.value = result.posts.length >= limit;
		} else {
			const result = await miunoApi('miuno/blog/post/list', {
				tab: 'featured',
				authorId: props.user.id,
				limit,
				offset: reset ? 0 : posts.value.length,
			});
			posts.value = reset ? result.posts : [...posts.value, ...result.posts];
			hasMore.value = result.hasMore && result.posts.length > 0;
		}
	} catch {
		error.value = true;
	} finally {
		loading.value = false;
		loadingMore.value = false;
	}
}

async function writePost(): Promise<void> {
	await os.post({ initialBlogMode: true });
	void load(true);
}

async function editPost(post: BlogPost): Promise<void> {
	await os.post({ blogPost: post });
	void load(true);
}

type Act = 'publish' | 'unpublish' | 'archive' | 'pin' | 'delete';

async function act(post: BlogPost, action: Act): Promise<void> {
	if (action === 'delete') {
		const { canceled } = await os.confirm({
			type: 'error',
			text: i18n.ts._blog.deleteConfirm,
			okText: i18n.ts._blog.deletePost,
		});
		if (canceled) return;
	}
	try {
		if (action === 'delete') {
			await miunoApi('miuno/blog/post/delete', { postId: post.id });
		} else if (action === 'pin') {
			await miunoApi('miuno/blog/post/pin', { postId: post.id, pinned: !post.pinned });
		} else {
			await miunoApi(`miuno/blog/post/${action}`, { postId: post.id });
		}
		void load(true);
	} catch (err) {
		await os.alert({ type: 'error', title: i18n.ts.error, text: (err as { message?: string } | null)?.message || i18n.ts.somethingHappened });
	}
}

watch(() => props.user.id, () => {
	void load(true);
});

onMounted(() => {
	void load(true);
});
</script>

<style lang="scss" module>
.ownActions {
	display: flex;
	gap: 10px;
	justify-content: flex-end;
	margin: var(--MI-margin);
	margin-bottom: 0;
}

.list {
	display: grid;
	grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
	gap: 16px;
	margin: var(--MI-margin);
}

.actions {
	display: flex;
	flex-wrap: wrap;
	gap: 8px;
	margin-top: 8px;
}

.empty {
	margin: var(--MI-margin);
	padding: 40px 20px;
	text-align: center;
	color: var(--MI_THEME-fgTransparent);
}

.loadError {
	display: flex;
	justify-content: center;
	margin-top: 16px;
}

.more {
	display: flex;
	justify-content: center;
	margin: 20px 0;
}
</style>
