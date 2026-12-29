<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="ai-chat-page">
	<component :is="app" v-if="app" />
	<MkButton v-else-if="failed" @click="load">{{ i18n.ts.retry }}</MkButton>
	<MkLoading v-else />
</div>
</template>

<script lang="ts" setup>
import type { Component } from 'vue';
import { inject, onBeforeUnmount, ref, shallowRef } from 'vue';
import MkButton from '@/components/MkButton.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { DI } from '@/di.js';
import { definePage } from '@/page.js';
import { setStorageUserId } from '@/ai-chat/services/storage.js';

const app = shallowRef<Component | null>(null);
const failed = ref(false);
let active = true;

const shellPanel = inject(DI.shellPanel, null);

// 进入助手页面时默认切换到智能体面板；若已有其他窗口，将智能体窗口置于末尾。
function activateAgentPage(): void {
	if (shellPanel == null) return;
	const pages = shellPanel.pages.value;
	const agent = pages.find(page => page.type === 'agent');
	if (agent == null) {
		shellPanel.addPage('agent');
		return;
	}
	const others = pages.filter(page => page.id !== agent.id);
	if (others.length > 0 && pages[pages.length - 1]?.id !== agent.id) {
		shellPanel.pages.value = [...others, agent];
	}
	shellPanel.activatePage(agent.id);
}

activateAgentPage();

// 本地数据按当前账号 ID 隔离；先设置存储名，再加载依赖它的对话模块。
async function load() {
	failed.value = false;
	try {
		if (!$i) throw new Error('Missing Miuno account');
		setStorageUserId($i.id);
		const module = await import('@/ai-chat/app/App.vue');
		if (active) {
			app.value = module.default;
		}
	} catch {
		if (active) {
			failed.value = true;
		}
	}
}

void load();

onBeforeUnmount(() => {
	active = false;
});

definePage(() => ({
	title: i18n.ts.aiAssistant,
	icon: 'miuno-assistant-icon',
	hideHeader: true,
}));
</script>

<style scoped>
.ai-chat-page {
	position: relative;
	width: 100%;
	height: 100%;
	min-height: 0;
	overflow: hidden;
}
</style>
