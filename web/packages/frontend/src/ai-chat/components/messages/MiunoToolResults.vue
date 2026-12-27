<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="styles.root">
	<div :class="styles.head">
		<span :class="styles.title">{{ t('miunoResultsTitle') }}</span>
		<button
			v-if="hiddenCount > 0"
			type="button"
			:class="styles.toggle"
			:aria-expanded="expanded"
			@click="expanded = !expanded"
		>{{ expanded ? t('miunoResultsCollapse') : t('miunoResultsMore', { count: hiddenCount }) }}</button>
	</div>
	<div :class="styles.list">
		<template v-for="card in visibleCards" :key="card.key">
			<div v-if="card.type === 'note'" :class="[styles.card, styles.noteCard]">
				<MkNote :note="card.note" mock />
			</div>
			<div v-else-if="card.type === 'user'" :class="[styles.card, styles.userCard]">
				<MkUserCardMini :user="card.user" :withChart="false" />
			</div>
			<div v-else-if="card.type === 'notification'" :class="[styles.card, styles.notificationCard]">
				<MkNotification :notification="card.notification" style="padding: 14px 16px;" />
			</div>
			<article v-else-if="card.type === 'announcement'" :class="[styles.card, styles.announcement]">
				<header :class="styles.announcementHeader">
					<span aria-hidden="true" :class="styles.announcementIcon">📢</span>
					<h3 :class="styles.announcementTitle">{{ card.announcement.title }}</h3>
					<MkTime :time="card.announcement.createdAt" :class="styles.announcementTime" />
				</header>
				<Mfm v-if="card.announcement.text" :text="card.announcement.text" :class="styles.announcementText" />
				<img
					v-if="card.announcement.imageUrl"
					:class="styles.announcementImage"
					:src="card.announcement.imageUrl"
					alt=""
					loading="lazy"
				/>
			</article>
			<div v-else-if="card.type === 'trends'" :class="styles.trends">
				<MkA
					v-for="trend in card.trends"
					:key="trend.tag"
					:to="`/tags/${encodeURIComponent(trend.tag)}`"
					:class="styles.trend"
				>
					<span :class="styles.trendTag">#{{ trend.tag }}</span>
					<span v-if="trend.usersCount != null" :class="styles.trendCount">{{ t('miunoTrendUsers', { count: trend.usersCount }) }}</span>
				</MkA>
			</div>
			<div v-else-if="card.type === 'emojis'" :class="styles.emojis">
				<span
					v-for="emoji in card.emojis"
					:key="emoji.name"
					:class="styles.emoji"
					:title="`:${emoji.name}:`"
				>
					<img :class="styles.emojiImage" :src="emoji.url" :alt="`:${emoji.name}:`" loading="lazy" />
					<span :class="styles.emojiName">:{{ emoji.name }}:</span>
				</span>
				<span v-if="card.total > card.emojis.length" :class="styles.emojiMore">+{{ card.total - card.emojis.length }}</span>
			</div>
		</template>
	</div>
</div>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import MkA from '@/components/global/MkA.vue';
import MkNote from '@/components/MkNote.vue';
import MkUserCardMini from '@/components/MkUserCardMini.vue';
import MkNotification from '@/components/MkNotification.vue';
import MkTime from '@/components/global/MkTime.vue';
import { useTranslate } from '../../i18n/index.js';
import type { MiunoResultCard } from '../../services/chat/miunoResults.js';
import styles from './MiunoToolResults.module.css';

const props = defineProps<{
	cards: MiunoResultCard[]
}>();

const t = useTranslate();
const INITIAL_VISIBLE = 3;
const expanded = ref(false);
const visibleCards = computed(() => expanded.value ? props.cards : props.cards.slice(0, INITIAL_VISIBLE));
const hiddenCount = computed(() => Math.max(0, props.cards.length - INITIAL_VISIBLE));
</script>
