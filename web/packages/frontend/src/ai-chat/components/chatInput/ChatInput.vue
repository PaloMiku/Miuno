<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<ChatMiu v-if="showMiu" :session="sessionId !== null" :phase="phase"/>
<ChatInputInner :key="sessionId === null ? 'new' : `session:${sessionId}`" :sessionId="sessionId"/>
</template>

<script lang="ts" setup>
import { useSettings } from '../../services/settings.js';
import ChatInputInner from './ChatInputInner.vue';
import ChatMiu from './ChatMiu.vue';

defineProps<{ sessionId: string | null, phase?: 'thinking' | 'replying' | null }>();
const showMiu = useSettings((state) => state.showMiu);
</script>
