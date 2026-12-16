<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkA :to="`/channels/${channel.id}`" class="_panel" :class="$style.card" @click="updateLastReadedAt">
	<img v-if="channel.bannerUrl" :src="channel.bannerUrl" alt="" loading="lazy" :class="$style.banner"/>
	<div :class="$style.body">
		<div :class="$style.heading">
			<strong :class="$style.name">{{ channel.name }}</strong>
			<span v-if="channel.lastNotedAt && (channel.isFavorited || channel.isFollowing) && (!lastReadedAt || Date.parse(channel.lastNotedAt) > lastReadedAt)" :class="$style.indicator"></span>
			<span v-if="channel.isSensitive" :class="[$style.badge, $style.sensitive]">{{ i18n.ts.sensitive }}</span>
			<span v-if="$i != null && $i.id === channel.userId" :class="$style.badge">{{ i18n.ts.youAreAdmin }}</span>
		</div>
		<p v-if="channel.description" :class="$style.description" :title="channel.description">{{ channel.description }}</p>
		<footer :class="$style.footer">
			<I18n :src="i18n.ts._channel.usersCount" tag="span">
				<template #n><b>{{ channel.usersCount }}</b></template>
			</I18n>
			<I18n :src="i18n.ts._channel.notesCount" tag="span">
				<template #n><b>{{ channel.notesCount }}</b></template>
			</I18n>
			<span v-if="channel.lastNotedAt" :class="$style.updated">{{ i18n.ts.updatedAt }}: <MkTime :time="channel.lastNotedAt"/></span>
		</footer>
	</div>
</MkA>
</template>

<script lang="ts" setup>
import { ref, watch } from 'vue';
import * as Misskey from 'misskey-js';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { miLocalStorage } from '@/local-storage.js';

const props = defineProps<{
	channel: Misskey.entities.Channel;
}>();

const getLastReadedAt = (): number | null => {
	return miLocalStorage.getItemAsJson(`channelLastReadedAt:${props.channel.id}`) ?? null;
};

const lastReadedAt = ref(getLastReadedAt());

watch(() => props.channel.id, () => {
	lastReadedAt.value = getLastReadedAt();
});

const updateLastReadedAt = () => {
	lastReadedAt.value = props.channel.lastNotedAt ? Date.parse(props.channel.lastNotedAt) : Date.now();
};
</script>

<style lang="scss" module>
.card {
	display: flex;
	flex-direction: column;
	min-width: 0;
	container-type: inline-size;
	border: 1px solid var(--MI_THEME-divider);
	background: radial-gradient(ellipse at top right, color-mix(in srgb, var(--MI_THEME-accent) 12%, transparent), transparent 65%), var(--MI_THEME-panel);

	&:hover {
		text-decoration: none;
		border-color: var(--MI-softAccentBorder);
	}

	&:focus-visible {
		outline: 2px solid var(--MI_THEME-focus);
		outline-offset: -2px;
	}
}

.banner {
	width: 100%;
	height: clamp(88px, 28cqi, 140px);
	object-fit: cover;
}

.body {
	display: flex;
	flex: 1;
	flex-direction: column;
	gap: 12px;
	padding: clamp(14px, 4cqi, 20px);
}

.heading, .footer {
	display: flex;
	align-items: center;
	flex-wrap: wrap;
	gap: 6px 12px;
}

.indicator {
	width: 8px;
	height: 8px;
	border-radius: 50%;
	background: var(--MI_THEME-indicator);
}

.name, .description {
	display: -webkit-box;
	-webkit-box-orient: vertical;
	-webkit-line-clamp: 2;
	overflow: hidden;
	overflow-wrap: anywhere;
}

.name {
	font-size: 17px;
}

.badge {
	padding: 2px 8px;
	border-radius: 999px;
	background: var(--MI-softAccentBg);
	color: var(--MI_THEME-accent);
	font-size: 12px;
}

.sensitive {
	background: color-mix(in srgb, var(--MI_THEME-warn) 12%, transparent);
	color: var(--MI_THEME-warn);
}

.description {
	margin: 0;
	color: color-mix(in srgb, var(--MI_THEME-fg) 85%, transparent);
}

.footer {
	margin-top: auto;
	font-size: 12px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 72%, transparent);
}

.updated {
	margin-left: auto;
}
</style>
