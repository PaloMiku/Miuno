<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="[styles.card, theme === 'dark' ? styles.dark : styles.light]" data-share-card>
	<div :class="styles.header">
		<div :class="styles.badge">M</div>
		<div :class="styles.headings">
			<div :class="styles.brand">Miuno</div>
			<div :class="styles.title">{{ t('shareCardTitle') }}</div>
		</div>
	</div>
	<div v-if="includeQuestion && question" :class="styles.question" data-share-question>
		<div :class="styles.questionLabel">{{ t('shareQuestionLabel') }}</div>
		<div :class="styles.questionText">{{ question }}</div>
	</div>
	<div :class="styles.body">
		<div :class="styles.markdown" data-share-markdown>
			<Markdown
				:content="markdown"
				:loading="false"
				:cacheKey="cacheKey"
				:disableLink="true"
				:sources="sources"
			/>
		</div>
	</div>
	<div :class="styles.footer">
		<span>{{ footer }}</span>
		<span :class="styles.page" data-share-page hidden></span>
	</div>
</div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import Markdown from '../markdown/Markdown.vue';
import styles from './ShareCard.module.css';
import type { Source } from '../../services/chat/view.js';

withDefaults(
	defineProps<{
		markdown: string
		question?: string
		includeQuestion?: boolean
		theme?: 'light' | 'dark'
		cacheKey?: string
		sources?: Source[]
	}>(),
	{
		question: undefined,
		includeQuestion: true,
		theme: 'light',
		cacheKey: 'share-card',
		sources: undefined,
	},
);

const t = useTranslate();
const footer = computed(() => {
	const date = new Intl.DateTimeFormat(undefined, {
		year: 'numeric',
		month: 'numeric',
		day: 'numeric',
	}).format(new Date());
	return t('shareCardFooter', { date });
});
</script>
