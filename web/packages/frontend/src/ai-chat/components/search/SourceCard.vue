<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<a :class="styles.anchor" :href="source.url" target="_blank" rel="noreferrer">
	<div :class="[styles.card, className]">
		<div :class="styles.meta">
			<SiteLogo :url="source.siteIcon" :className="styles.siteIcon"/>
			<span v-if="source.siteName" :class="styles.siteName">{{ source.siteName }}</span>
			<span v-if="source.siteName && date" :class="styles.divider"></span>
			<span v-if="date" :class="styles.date">{{ date }}</span>
		</div>
		<div :class="styles.title">{{ source.title }}</div>
		<div v-if="source.snippet" :class="styles.snippet">{{ source.snippet }}</div>
	</div>
</a>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { formatDate } from '../../utils/format.js';
import SiteLogo from './SiteLogo.vue';
import styles from './SourceCard.module.css';
import type { Source } from '../../services/chat/view.js';

const props = defineProps<{ source: Source; className?: string }>();
const date = computed(() =>
	props.source.publishedAt ? (formatDate(props.source.publishedAt, '/') ?? props.source.publishedAt) : '',
);
</script>
