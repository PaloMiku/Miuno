<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkTopBar :class="styles.header">
	<IconButton
		v-if="!isMobile"
		size="m"
		tone="primary"
		:class="styles.iconButton"
		:icon="NewChatIcon"
		:tooltip="t('newChat')"
		@click="newChat"
	/>
	<span v-if="title" :class="styles.title">{{ title }}</span>
	<TopActions/>
	<IconButton
		v-if="hasShellPanelToggle"
		size="m"
		tone="primary"
		:tooltip="shellPanelLabel"
		:class="[styles.iconButton, shellPanelExpanded && styles.shellPanelActive]"
		:aria-expanded="shellPanelExpanded"
		@click.stop="shellPanel?.toggle()"
	>
		<i class="ti ti-layout-sidebar-right-expand" aria-hidden="true"></i>
	</IconButton>
	<IconButton
		v-if="isMobile"
		size="m"
		tone="primary"
		:class="styles.iconButton"
		:icon="IconNewChatOutline20"
		:aria-label="t('newChat')"
		@click="newChat"
	/>
</MkTopBar>
</template>

<script lang="ts" setup>
import MkTopBar from '@/components/MkTopBar.vue';
import { computed, inject } from 'vue';
import { DI } from '@/di.js';
import { i18n } from '@/i18n.js';
import { useIsMobile } from '../../app/viewport.js';
import { useTranslate } from '../../i18n/index.js';
import { newChat } from '../../services/chat/store.js';
import { IconNewChatOutline20, NewChatIcon } from '../base/icons.js';
import IconButton from '../base/IconButton.vue';
import TopActions from './TopActions.vue';
import styles from './TopBar.module.css';

defineProps<{
	title?: string;
}>();

const t = useTranslate();
const isMobile = useIsMobile();
const shellPanel = inject(DI.shellPanel, null);
const hasShellPanelToggle = computed(() => shellPanel?.available.value ?? false);
const shellPanelExpanded = computed(() => shellPanel?.expanded.value ?? false);
const shellPanelLabel = computed(() => i18n.ts.widgets);
</script>
