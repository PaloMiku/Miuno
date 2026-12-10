<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<div class="_spacer" style="--MI_SPACER-w: 900px; --MI_SPACER-min: 16px; --MI_SPACER-max: 32px;">
		<MkLoading v-if="loading"/>
		<MkError v-else-if="error || !post" @retry="load()"/>
		<article v-else class="_panel" :class="$style.article">
			<img v-if="post.coverUrl" :src="post.coverUrl" :alt="post.title" :class="$style.cover"/>
			<div :class="$style.body">
				<div v-if="badges.length > 0" :class="$style.badges">
					<span v-for="badge in badges" :key="badge.key" :class="$style.badge">{{ badge.label }}</span>
				</div>
				<h1 :class="$style.title">{{ post.title }}</h1>

				<div :class="$style.meta">
					<MkBlogAuthor :author="post.author" :to="authorTo"/>
					<div :class="$style.info">
						<span><i class="ti ti-clock"></i> <MkTime :time="post.publishedAt ?? post.createdAt" mode="detail"/></span>
						<span v-if="showUpdated"><i class="ti ti-refresh"></i> {{ i18n.ts.updatedAt }} <MkTime :time="post.updatedAt" mode="detail"/></span>
						<span><i class="ti ti-hourglass"></i> {{ post.readingMinutes }} {{ i18n.ts._blog.minutesRead }}</span>
					</div>
				</div>

				<MkBlogBody v-if="post.content" :content="post.content" :class="$style.content"/>

				<div v-if="post.tags.length > 0" :class="$style.tags">
					<span v-for="tag in post.tags" :key="tag" :class="$style.tag">#{{ tag }}</span>
				</div>

				<div v-if="post.remoteUrl" :class="$style.actions">
					<a :href="post.remoteUrl" target="_blank" rel="noopener" class="_button" :class="$style.original"><i class="ti ti-world"></i> {{ i18n.ts._blog.remoteOriginal }}</a>
				</div>
			</div>
		</article>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, ref, watch } from 'vue';
import { userPage } from '@@/js/user.js';
import type { BlogPost } from '../../../../../../sdk/typescript/src/miuno.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { definePage } from '@/page.js';
import { i18n } from '@/i18n.js';
import { $i } from '@/i.js';
import MkBlogAuthor from '@/components/MkBlogAuthor.vue';
import MkBlogBody from '@/components/MkBlogBody.vue';

const props = defineProps<{
	slug: string;
}>();

const loading = ref(true);
const error = ref(false);
const post = ref<BlogPost | null>(null);

const authorTo = computed(() => {
	if (!post.value) return undefined;
	return post.value.author.host == null
		? `${userPage(post.value.author)}?tab=blog`
		: userPage(post.value.author);
});

const showUpdated = computed(() => {
	if (!post.value) return false;
	const base = post.value.publishedAt ?? post.value.createdAt;
	return Date.parse(post.value.updatedAt) > Date.parse(base);
});

const badges = computed(() => {
	if (!post.value) return [];
	const out: { key: string; label: string }[] = [];
	if ($i && $i.id === post.value.userId && post.value.state === 'draft') out.push({ key: 'draft', label: i18n.ts._blog.draft });
	if ($i && $i.id === post.value.userId && post.value.state === 'archived') out.push({ key: 'archived', label: i18n.ts._blog.archived });
	if ($i && $i.id === post.value.userId && post.value.visibility === 'unlisted') out.push({ key: 'unlisted', label: i18n.ts._blog.unlisted });
	return out;
});

async function load(): Promise<void> {
	loading.value = true;
	error.value = false;
	post.value = null;
	try {
		post.value = await miunoApi('miuno/blog/post/show', { slug: props.slug });
	} catch {
		error.value = true;
	} finally {
		loading.value = false;
	}
}

watch(() => props.slug, load, { immediate: true });

definePage(() => ({
	title: post.value?.title || i18n.ts._blog.title,
	icon: 'ti ti-article',
}));
</script>

<style lang="scss" module>
.article {
	overflow: hidden;
}

.cover {
	display: block;
	width: 100%;
	max-height: 420px;
	object-fit: cover;
	background: var(--MI_THEME-panelAlt);
}

.body {
	padding: 28px 32px 32px;
	max-width: 44rem;
	margin: 0 auto;
}

.badges {
	display: flex;
	flex-wrap: wrap;
	gap: 6px;
	margin-bottom: 12px;
}

.badge {
	padding: 2px 10px;
	border-radius: 999px;
	background: var(--MI_THEME-accentedBg);
	color: var(--MI_THEME-accent);
	font-size: 0.8em;
	font-weight: 700;
}

.title {
	margin: 0;
	font-size: 1.9em;
	line-height: 1.45;
	overflow-wrap: anywhere;
}

.meta {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	justify-content: space-between;
	gap: 10px 20px;
	margin: 18px 0 26px;
	padding-bottom: 18px;
	border-bottom: 1px solid var(--MI_THEME-divider);
}

.info {
	display: flex;
	flex-wrap: wrap;
	gap: 6px 16px;
	color: var(--MI_THEME-fgTransparent);
	font-size: 0.9em;
}

.content {
	margin-bottom: 8px;
}

.tags {
	display: flex;
	flex-wrap: wrap;
	gap: 8px;
	margin-top: 24px;
}

.tag {
	padding: 3px 12px;
	border-radius: 999px;
	background: var(--MI_THEME-buttonBg);
	font-size: 0.9em;
}

.actions {
	display: flex;
	flex-wrap: wrap;
	gap: 8px;
	align-items: center;
	margin-top: 22px;
	padding-top: 18px;
	border-top: 1px solid var(--MI_THEME-divider);
	font-size: 1.1em;
}

.original {
	display: inline-flex;
	align-items: center;
	gap: 6px;
	font-size: 0.85em;
}

@media (max-width: 700px) {
	.body {
		padding: 20px 16px 24px;
	}

	.title {
		font-size: 1.55em;
	}
}
</style>
