<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<SearchMarker path="/settings/assistant" :label="i18n.ts.aiAssistant" :keywords="['assistant', 'AI', 'DeepSeek', 'API Key']" icon="ti ti-sparkles">
	<AssistantSettings v-if="$i"/>
</SearchMarker>
</template>

<script setup lang="ts">
import { defineAsyncComponent } from 'vue';
import { setStorageUserId } from '@/ai-chat/services/storage.js';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';

// 直接进入个人设置时也必须先确定账号，再加载读取本机密钥的模块。
const AssistantSettings = defineAsyncComponent(() => {
	if (!$i) throw new Error('Missing Miuno account');
	setStorageUserId($i.id);
	return import('@/ai-chat/components/settings/SettingsContent.vue');
});

definePage(() => ({
	title: i18n.ts.aiAssistant,
	icon: 'ti ti-sparkles',
}));
</script>
