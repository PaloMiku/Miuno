<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkA :to="`/channels/${channel.id}`" class="_panel" :class="$style.card" @click="updateLastReadedAt">
	<div :class="$style.cover" :style="{ '--channel-color': channel.color || undefined }">
		<img v-if="channel.bannerUrl && failedBanner !== channel.bannerUrl" :src="channel.bannerUrl" alt="" loading="lazy" :class="$style.banner" @error="failedBanner = channel.bannerUrl"/>
		<i v-else class="ti ti-device-tv" aria-hidden="true"></i>
		<div :class="$style.badges">
			<span v-if="channel.isSensitive" :class="[$style.badge, $style.sensitive]">{{ i18n.ts.sensitive }}</span>
			<span v-if="$i != null && $i.id === channel.userId" :class="$style.badge">{{ i18n.ts.youAreAdmin }}</span>
		</div>
	</div>
	<div :class="$style.body">
		<div :class="$style.heading">
			<strong :class="$style.name" :title="channel.name">{{ channel.name }}</strong>
			<span v-if="channel.lastNotedAt && (channel.isFavorited || channel.isFollowing) && (!lastReadedAt || Date.parse(channel.lastNotedAt) > lastReadedAt)" :class="$style.indicator" role="img" :aria-label="i18n.ts.unread" :title="i18n.ts.unread"></span>
		</div>
		<p v-if="channel.description" :class="$style.description" :title="channel.description">{{ channel.description }}</p>
		<footer :class="$style.footer">
			<span :class="$style.stat">
				<i class="ti ti-users" aria-hidden="true"></i>
				<I18n :src="i18n.ts._channel.usersCount" tag="span">
					<template #n><b>{{ channel.usersCount }}</b></template>
				</I18n>
			</span>
			<span :class="$style.stat">
				<i class="ti ti-messages" aria-hidden="true"></i>
				<I18n :src="i18n.ts._channel.notesCount" tag="span">
					<template #n><b>{{ channel.notesCount }}</b></template>
				</I18n>
			</span>
			<span v-if="channel.lastNotedAt" :class="[$style.stat, $style.updated]" :title="i18n.ts.updatedAt">
				<i class="ti ti-clock" aria-hidden="true"></i>
				<MkTime :time="channel.lastNotedAt"/>
			</span>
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

const failedBanner = ref<string | null>(null);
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
	overflow: hidden;
	transition: border-color 160ms, box-shadow 160ms;

	&:hover {
		text-decoration: none;
		border-color: var(--MI-softAccentBorder);
		box-shadow: 0 4px 14px color-mix(in srgb, var(--MI_THEME-accent) 10%, transparent);
	}

	&:focus-visible {
		outline: 2px solid var(--MI_THEME-focus);
		outline-offset: 2px;
	}
}

.cover {
	--channel-cover-fg: color-mix(in srgb, var(--channel-color, var(--MI_THEME-accent)) 65%, var(--MI_THEME-fg));
	position: relative;
	display: grid;
	place-items: center;
	height: clamp(100px, 38cqi, 180px);
	color: var(--channel-cover-fg);
	background:
		radial-gradient(circle at 50% 50%, color-mix(in srgb, var(--channel-cover-fg) 15%, transparent) 1px, transparent 1.5px) 0 0 / 14px 14px,
		linear-gradient(120deg, var(--MI-softAccentBg), color-mix(in srgb, var(--channel-cover-fg) 18%, var(--MI_THEME-panel)));

	> i {
		font-size: 36px;
	}
}

.banner {
	position: absolute;
	inset: 0;
	width: 100%;
	height: 100%;
	object-fit: cover;
}

.body {
	display: flex;
	flex: 1;
	flex-direction: column;
	gap: 8px;
	padding: clamp(14px, 4cqi, 18px);
}

.heading, .footer, .badges {
	display: flex;
	align-items: center;
	flex-wrap: wrap;
	gap: 6px 10px;
}

.heading {
	flex-wrap: nowrap;
}

.indicator {
	flex-shrink: 0;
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
	font-size: 16px;
	line-height: 1.45;
}

.badges {
	position: absolute;
	top: 10px;
	left: 10px;
	right: 10px;
	gap: 6px;
}

.badge {
	padding: 2px 8px;
	border-radius: 999px;
	background: var(--MI_THEME-panel);
	box-shadow: 0 1px 4px #0002;
	color: var(--MI_THEME-accent);
	font-size: 12px;
}

.sensitive {
	background: color-mix(in srgb, var(--MI_THEME-warn) 12%, var(--MI_THEME-panel));
	color: var(--MI_THEME-warn);
}

.description {
	margin: 0 0 4px;
	font-size: 13px;
	line-height: 1.6;
	color: color-mix(in srgb, var(--MI_THEME-fg) 85%, transparent);
}

.footer {
	margin-top: auto;
	padding-top: 10px;
	border-top: 1px solid var(--MI_THEME-divider);
	font-size: 12px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 72%, transparent);
}

.stat {
	display: inline-flex;
	align-items: center;
	gap: 4px;
	font-variant-numeric: tabular-nums;

	> i {
		font-size: 14px;
	}
}

.updated {
	margin-left: auto;
}
</style>
