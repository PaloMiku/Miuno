<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<ChatInputInner :key="sessionId === null ? 'new' : `session:${sessionId}`" :sessionId="sessionId"/>
</template>

<script lang="ts" setup>
import ChatInputInner from './ChatInputInner.vue';

defineProps<{ sessionId: string | null }>();
</script>
