<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div v-if="items.length > 0" :class="styles.attachments">
	<DraftAttachmentItem
		v-for="item in items"
		:key="item.id"
		:item="item"
		:onRetry="() => onRetry(item.id)"
		:onRemove="() => onRemove(item.id)"
	/>
</div>
</template>

<script lang="ts" setup>
import DraftAttachmentItem from './DraftAttachmentItem.vue';
import styles from './ChatInput.module.css';
import type { DraftAttachment } from '../../services/chat/drafts.js';

defineProps<{
	items: DraftAttachment[]
	onRetry: (id: string) => void
	onRemove: (id: string) => void
}>();
</script>
