<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkTopBar :class="styles.header">
	<template v-if="isMobile">
		<IconButton
			size="m"
			tone="primary"
			:class="styles.iconButton"
			:icon="IconMenuOutline20"
			:aria-label="t(mobileSiderOpen ? 'collapseSiderbarButton' : 'expandSiderbarButton')"
			:aria-expanded="mobileSiderOpen"
			@click="toggleMobileSider"
		/>
	</template>
	<template v-else>
		<IconButton
			size="m"
			tone="primary"
			:class="styles.iconButton"
			:icon="IconPanelLeftOutline16"
			:tooltip="t(siderCollapsed ? 'expandSiderbarButton' : 'collapseSiderbarButton')"
			:aria-expanded="!siderCollapsed"
			@click="setSiderCollapsed(!siderCollapsed)"
		/>
		<IconButton
			v-if="siderCollapsed"
			size="m"
			tone="primary"
			:class="styles.iconButton"
			:icon="NewChatIcon"
			:tooltip="t('newChat')"
			@click="newChat"
		/>
	</template>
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
		v-if="isMobile && title !== undefined"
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
import { setSiderCollapsed } from '../../services/settings.js';
import {
	IconMenuOutline20,
	IconNewChatOutline20,
	IconPanelLeftOutline16,
	NewChatIcon,
} from '../base/icons.js';
import IconButton from '../base/IconButton.vue';
import TopActions from './TopActions.vue';
import { toggleMobileSider, useMobileSider } from '../sider/mobileSiderState.js';
import styles from './TopBar.module.css';

defineProps<{
	title?: string;
	siderCollapsed: boolean;
}>();

const t = useTranslate();
const isMobile = useIsMobile();
const mobileSiderOpen = useMobileSider((state) => state.open);
const shellPanel = inject(DI.shellPanel, null);
const hasShellPanelToggle = computed(() => shellPanel?.available.value ?? false);
const shellPanelExpanded = computed(() => shellPanel?.expanded.value ?? false);
const shellPanelLabel = computed(() => i18n.ts.widgets);
</script>
