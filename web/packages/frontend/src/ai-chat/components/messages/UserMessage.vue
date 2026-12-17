<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="[styles.container, isFirst && styles.isFirst]">
	<div
		v-if="message.files.length > 0"
		:class="[
			styles.files,
			message.files.some((file) => !isImage(getFileViewType(file.name))) && styles.filesWithDocuments,
		]"
	>
		<MessageFile v-for="file in message.files" :key="file.id" :file="file"/>
	</div>
	<div v-if="editing" :class="styles.editor">
		<textarea
			ref="textareaRef"
			:class="styles.textarea"
			:aria-label="t('editMessage')"
			autofocus
			rows="1"
			:value="draft"
			:disabled="busy"
			@input="onInput"
			@keydown="onKeyDown"
		></textarea>
		<div :class="styles.editorActions">
			<Button size="s" variant="outlined" @click="editing = false">{{ t('cancel') }}</Button>
			<Button size="s" :disabled="!canSend" @click="sendEdit">{{ t('send') }}</Button>
		</div>
	</div>
	<template v-else>
		<div v-if="message.content" :class="styles.bubble">{{ message.content }}</div>
		<div :class="styles.bottom">
			<div :class="[styles.actions, isLast && styles.alwaysShow]">
				<CopyButton v-if="message.content" :text="message.content"/>
				<IconButton
					:icon="IconEditOutline16"
					:tooltip="t('editMessage')"
					tooltipPlacement="bottom"
					:disabled="busy"
					@click="startEdit"
				/>
			</div>
			<BranchSwitcher :versions="versions" :disabled="busy" :onSelect="onSelectVersion"/>
		</div>
	</template>
</div>
</template>

<script lang="ts" setup>
import { computed, nextTick, ref, watch } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { useIsMobile } from '../../app/viewport.js';
import { IconEditOutline16 } from '../base/icons.js';
import { getFileViewType, isImage } from '../../services/attachments.js';
import { editMessage } from '../../services/chat/store.js';
import { stopReadAloud } from '../../services/speech/readAloud.js';
import Button from '../base/Button.vue';
import IconButton from '../base/IconButton.vue';
import { useAssistantSettings } from '../settings/useAssistantSettings.js';
import BranchSwitcher from './BranchSwitcher.vue';
import MessageFile from './MessageFile.vue';
import CopyButton from './CopyButton.vue';
import styles from './UserMessage.module.css';
import type { SelectMessageVersion } from './types.js';
import type { UserMessage as UserMessageType } from '../../services/chat/types.js';
import type { MessageVersions } from '../../services/chat/branches.js';

const props = defineProps<{
	sessionId: string
	message: UserMessageType
	isFirst: boolean
	isLast: boolean
	busy: boolean
	versions: MessageVersions
	onSelectVersion: SelectMessageVersion
}>();

const t = useTranslate();
const { ensureApiKey } = useAssistantSettings();
const editing = ref(false);
const draft = ref(props.message.content);
const textareaRef = ref<HTMLTextAreaElement | null>(null);
const isMobile = useIsMobile();
const canSend = computed(() => !props.busy && (draft.value.trim() !== '' || props.message.files.length > 0));

watch(
	[editing, draft],
	async () => {
		if (!editing.value) return;
		await nextTick();
		const textarea = textareaRef.value;
		if (textarea) {
			textarea.style.height = 'auto';
			textarea.style.height = `${Math.min(textarea.scrollHeight, 202)}px`;
		}
	},
	{ flush: 'post' },
);

const onInput = (event: Event) => {
	draft.value = (event.target as HTMLTextAreaElement).value;
};
const startEdit = () => {
	draft.value = props.message.content;
	editing.value = true;
};
const sendEdit = () => {
	if (canSend.value && ensureApiKey() && editMessage(props.sessionId, props.message.id, draft.value.trim())) {
		stopReadAloud();
		editing.value = false;
	}
};
const onKeyDown = (event: KeyboardEvent) => {
	if (event.isComposing) {
		return;
	}
	if (event.key === 'Escape') {
		editing.value = false;
	} else if (event.key === 'Enter' && !event.shiftKey && !event.ctrlKey && !isMobile.value) {
		event.preventDefault();
		sendEdit();
	}
};
</script>
