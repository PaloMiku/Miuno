<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<aside v-if="entry" :class="styles.panel">
	<div :class="styles.header">
		<div role="heading" :class="styles.title">{{ t('searchResult') }}</div>
		<IconButton
			:icon="IconCloseOutline16"
			:aria-label="t('close')"
			@click="closeSearchPanel"
		/>
	</div>
	<div :class="styles.content">
		<SourceCard
			v-for="source in sources"
			:key="source.url"
			:source="source"
			:className="styles.item"
		/>
	</div>
</aside>
</template>

<script lang="ts" setup>
import { useTranslate } from '../../i18n/index.js';
import { IconCloseOutline16 } from '../base/icons.js';
import IconButton from '../base/IconButton.vue';
import { closeSearchPanel, useSearchPanel } from './searchPanelState.js';
import SourceCard from './SourceCard.vue';
import styles from './SearchPanel.module.css';

const t = useTranslate();
const entry = useSearchPanel((state) => state.entry);
const sources = useSearchPanel((state) => state.sources);
</script>
