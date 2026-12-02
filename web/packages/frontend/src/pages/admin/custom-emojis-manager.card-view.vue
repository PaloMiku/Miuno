<!--
SPDX-FileCopyrightText: syuilo and other misskey contributors
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="$style.grid" role="list">
	<div
		v-for="item in items"
		:key="item.id"
		role="listitem"
		:data-card-id="item.id"
		:data-card-changed="changedIds.has(item.id) ? 'true' : undefined"
		:class="[$style.card, {
			[$style.checked]: item.checked,
			[$style.changed]: changedIds.has(item.id),
		}]"
	>
		<button
			class="_button"
			:class="$style.open"
			:data-card-open="item.id"
			:title="`:${item.name}:`"
			@click="onActivate(item)"
		>
			<span :class="$style.thumb">
				<img :src="imageUrl(item)" :alt="item.name" loading="lazy" decoding="async">
				<span v-if="item.isSensitive" :class="$style.sensitive" :title="i18n.ts.sensitive"><i class="ti ti-eye-off"></i></span>
				<span v-if="changedIds.has(item.id)" :class="$style.changedDot" :title="i18n.ts.modified"></span>
			</span>
			<span :class="$style.body">
				<span :class="$style.name">:{{ item.name }}:</span>
				<span :class="$style.meta">
					<span v-if="item.category" :class="$style.badge">{{ item.category }}</span>
					<span v-if="item.host" :class="$style.badge">@{{ item.host }}</span>
					<span v-if="item.localOnly" :class="$style.badge">{{ i18n.ts.localOnly }}</span>
				</span>
			</span>
		</button>
		<button
			class="_button"
			:class="$style.check"
			:data-card-select="item.id"
			:aria-pressed="item.checked"
			:title="selectTitle"
			@click.stop="emit('toggle', item.id)"
		>
			<i :class="item.checked ? 'ti ti-check' : ''"></i>
		</button>
	</div>
</div>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { getProxiedImageUrl } from '@/utility/media-proxy.js';
import { i18n } from '@/i18n.js';
import type { EmojiCardItem } from '@/pages/admin/custom-emojis-manager.impl.js';

const props = defineProps<{
	items: EmojiCardItem[];
	changedIds: Set<string>;
	/** When true a tap on the card body toggles the selection instead of opening it. */
	selectMode?: boolean;
}>();

const emit = defineEmits<{
	(ev: 'open', id: string): void;
	(ev: 'toggle', id: string): void;
}>();

const selectTitle = computed((): string => i18n.ts._customEmojisManager._local._list.selectModeOn as string);

function imageUrl(item: EmojiCardItem): string {
	return item.url === '' ? '' : getProxiedImageUrl(item.url, 'emoji');
}

function onActivate(item: EmojiCardItem): void {
	if (props.selectMode) {
		emit('toggle', item.id);
	} else {
		emit('open', item.id);
	}
}
</script>

<style lang="scss" module>
.grid {
	display: grid;
	grid-template-columns: repeat(auto-fill, minmax(132px, 1fr));
	gap: 10px;
	padding: 4px;
}

.card {
	position: relative;
	display: flex;
	flex-direction: column;
	min-width: 0;
	border: 1px solid var(--MI_THEME-divider);
	border-radius: var(--MI-radius);
	background-color: var(--MI_THEME-panel);
	overflow: clip;

	&.checked {
		border-color: var(--MI_THEME-accent);
		box-shadow: 0 0 0 1px var(--MI_THEME-accent) inset;
	}

	&.changed {
		background-color: var(--MI_THEME-infoBg);
	}
}

.open {
	display: flex;
	flex-direction: column;
	width: 100%;
	min-width: 0;
	text-align: start;
}

.thumb {
	position: relative;
	display: block;
	width: 100%;
	aspect-ratio: 1 / 1;
	background-image: repeating-linear-gradient(45deg, transparent, transparent 8px, light-dark(rgba(0, 0, 0, 0.05), rgba(255, 255, 255, 0.05)) 8px, light-dark(rgba(0, 0, 0, 0.05), rgba(255, 255, 255, 0.05)) 14px);

	> img {
		display: block;
		width: 100%;
		height: 100%;
		object-fit: contain;
	}
}

.sensitive,
.changedDot {
	position: absolute;
	display: flex;
	align-items: center;
	justify-content: center;
	border-radius: 999px;
	color: #fff;
}

.sensitive {
	top: 4px;
	inset-inline-start: 4px;
	width: 22px;
	height: 22px;
	font-size: 12px;
	background-color: rgba(0, 0, 0, 0.55);
}

.changedDot {
	top: 6px;
	inset-inline-end: 6px;
	width: 10px;
	height: 10px;
	background-color: var(--MI_THEME-accent);
}

.body {
	display: flex;
	flex-direction: column;
	gap: 3px;
	padding: 6px 8px 8px;
	min-width: 0;
}

.name {
	font-family: var(--MI-font-monospace, monospace);
	font-size: 85%;
	line-height: 1.25;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
}

.meta {
	display: flex;
	flex-wrap: wrap;
	gap: 3px;
	min-height: 16px;
}

.badge {
	display: inline-block;
	max-width: 100%;
	padding: 0 5px;
	border: 1px solid var(--MI_THEME-divider);
	border-radius: 999px;
	font-size: 70%;
	line-height: 1.6;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
	color: var(--MI_THEME-fgTransparentWeak);
}

.check {
	position: absolute;
	top: 2px;
	inset-inline-end: 2px;
	width: 32px;
	height: 32px;
	border-radius: 999px;
	background-color: rgba(0, 0, 0, 0.35);
	color: #fff;
	font-size: 14px;

	&[aria-pressed="true"] {
		background-color: var(--MI_THEME-accent);
	}
}

@media (max-width: 600px) {
	.grid {
		grid-template-columns: repeat(auto-fill, minmax(104px, 1fr));
		gap: 6px;
		padding: 2px;
	}

	.body {
		padding: 4px 6px 6px;
	}

	.meta {
		min-height: 12px;
	}

	.badge {
		font-size: 64%;
	}
}
</style>
