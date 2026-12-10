<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkA :to="`/blog/${encodeURIComponent(post.slug)}`" :class="$style.root" class="_panel">
	<img v-if="post.coverUrl" :src="post.coverUrl" :alt="post.title" loading="lazy" :class="$style.cover"/>
	<div :class="$style.body">
		<div v-if="badges.length > 0" :class="$style.badges">
			<span v-for="badge in badges" :key="badge.key" :class="$style.badge"><i :class="badge.icon"></i>{{ badge.label }}</span>
		</div>
		<h2 :title="post.title" :class="$style.title">{{ post.title }}</h2>
		<p v-if="post.summary" :class="$style.summary">{{ post.summary }}</p>
		<div :class="$style.meta">
			<MkBlogAuthor :author="post.author"/>
			<span :class="$style.info">
				<MkTime :time="post.publishedAt ?? post.createdAt"/>
				<span><i class="ti ti-clock"></i>{{ post.readingMinutes }} {{ i18n.ts._blog.minutesRead }}</span>
			</span>
		</div>
		<div v-if="post.tags.length > 0" :class="$style.tags">
			<span v-for="tag in post.tags.slice(0, 3)" :key="tag" :class="$style.tag">#{{ tag }}</span>
			<span v-if="post.tags.length > 3" :class="$style.tag">+{{ post.tags.length - 3 }}</span>
		</div>
	</div>
</MkA>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import type { BlogPost } from '../../../../../sdk/typescript/src/miuno.js';
import { i18n } from '@/i18n.js';
import MkBlogAuthor from '@/components/MkBlogAuthor.vue';

const props = defineProps<{
	post: BlogPost;
}>();

const badges = computed(() => {
	const out: { key: string; label: string; icon: string }[] = [];
	if (props.post.pinned) out.push({ key: 'pinned', label: i18n.ts._blog.pinned, icon: 'ti ti-pin' });
	if (props.post.state === 'draft') out.push({ key: 'draft', label: i18n.ts._blog.draft, icon: 'ti ti-file' });
	if (props.post.state === 'archived') out.push({ key: 'archived', label: i18n.ts._blog.archived, icon: 'ti ti-archive' });
	if (props.post.visibility === 'unlisted') out.push({ key: 'unlisted', label: i18n.ts._blog.unlisted, icon: 'ti ti-eye-off' });
	if (props.post.remoteUrl != null) out.push({ key: 'remote', label: i18n.ts._blog.remote, icon: 'ti ti-world' });
	return out;
});
</script>

<style lang="scss" module>
.root {
	display: block;
	overflow: hidden;
	border-radius: var(--MI-radius);
	color: inherit;
	min-width: 0;

	&:hover {
		text-decoration: none;
	}

	&:focus-visible {
		outline: none;
		box-shadow: inset 0 0 0 2px var(--MI_THEME-focus);
	}
}

.cover {
	display: block;
	width: 100%;
	aspect-ratio: 16 / 9;
	object-fit: cover;
	background: var(--MI_THEME-panelAlt);
}

.body {
	padding: 16px;
}

.badges {
	display: flex;
	flex-wrap: wrap;
	gap: 6px;
	margin-bottom: 10px;
}

.badge {
	display: inline-flex;
	align-items: center;
	gap: 4px;
	padding: 2px 8px;
	border-radius: 999px;
	background: var(--MI_THEME-accentedBg);
	color: var(--MI_THEME-accent);
	font-size: 0.75em;
	font-weight: 700;
}

.title {
	margin: 0;
	font-size: 1.05em;
	line-height: 1.5;
	overflow: hidden;
	display: -webkit-box;
	-webkit-line-clamp: 2;
	-webkit-box-orient: vertical;
}

.root:hover .title {
	color: var(--MI_THEME-accent);
}

.summary {
	margin: 8px 0 0;
	color: var(--MI_THEME-fgTransparent);
	font-size: 0.9em;
	line-height: 1.6;
	overflow: hidden;
	display: -webkit-box;
	-webkit-line-clamp: 3;
	-webkit-box-orient: vertical;
}

.meta {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
	margin-top: 14px;
	min-width: 0;
}

.info {
	display: inline-flex;
	flex-wrap: wrap;
	justify-content: flex-end;
	gap: 6px 12px;
	color: var(--MI_THEME-fgTransparent);
	font-size: 0.85em;
	white-space: nowrap;
}

.tags {
	display: flex;
	flex-wrap: wrap;
	gap: 6px;
	margin-top: 10px;
}

.tag {
	padding: 1px 8px;
	border-radius: 999px;
	background: var(--MI_THEME-buttonBg);
	color: var(--MI_THEME-fgTransparent);
	font-size: 0.8em;
}
</style>
