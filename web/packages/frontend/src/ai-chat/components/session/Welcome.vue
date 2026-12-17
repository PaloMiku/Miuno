<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="styles.container">
	<div :class="styles.welcome">
		<div :class="styles.brand">
			<img :class="styles.logo" :src="symbol" alt="Miuno"/>
			<span :class="styles.tagline">{{ tagline }}</span>
		</div>
		<ChatInput :sessionId="null"/>
	</div>
</div>
</template>

<script lang="ts" setup>
import { useTranslate } from '../../i18n/index.js';
import symbol from '../../../../assets/miuno/brand/symbol.svg';
import ChatInput from '../chatInput/ChatInput.vue';
import styles from './Welcome.module.css';
import type { TranslationKey } from '../../i18n/index.js';

const TAGLINES: TranslationKey[] = [
	'welcomeTagline1',
	'welcomeTagline2',
	'welcomeTagline3',
	'welcomeTagline4',
	'welcomeTagline5',
	'welcomeTagline6',
];

const t = useTranslate();
const tagline = t(TAGLINES[Math.floor(Math.random() * TAGLINES.length)] ?? 'welcomeTagline1');
</script>
