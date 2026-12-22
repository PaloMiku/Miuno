<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div
	:class="[styles.pill, sessionId === null ? styles.home : styles.session, streaming && styles.streaming]"
	@click="onPillClick"
>
	<template v-if="streaming">
		<span :class="styles.beam" aria-hidden="true"></span>
		<span :class="styles.beamInner" aria-hidden="true"></span>
	</template>
	<DraftAttachments :items="attachments" :onRetry="retryFile" :onRemove="removeFile"/>
	<div :class="styles.row">
		<Menu :options="menuOptions">
			<template #default="{ open, toggle }">
				<IconButton
					size="m"
					tone="primary"
					:icon="IconAddOutline16"
					:aria-label="t('addAttachmentOrTool')"
					:class="[styles.attach, open && styles.attachOpen]"
					:disabled="importingHistory"
					@click="toggle"
				/>
			</template>
		</Menu>
		<input
			ref="fileInputRef"
			type="file"
			multiple
			hidden
			:accept="ACCEPT"
			@change="onFileInput"
		/>
		<input
			ref="documentInputRef"
			type="file"
			multiple
			hidden
			:accept="OCR_ACCEPT"
			@change="onDocumentInput"
		/>
		<div :class="styles.textareaWrapper">
			<textarea
				ref="textareaRef"
				:class="[styles.textarea, recording && isMobile && styles.textareaHidden]"
				rows="2"
				:disabled="importingHistory"
				:value="text"
				@input="onTextInput"
				@mousedown="onTextareaMouseDown"
				@keydown="onTextareaKeyDown"
				@paste="onPaste"
			></textarea>
			<Spectrum v-if="recording && isMobile" :getAnalyser="getAnalyser"/>
			<div :class="styles.mirror" aria-hidden="true">{{ `${text}\n` }}</div>
		</div>
		<div :class="styles.right">
			<ModelSelector ref="modelSelector"/>
			<VoiceButton
				v-if="voiceSupported"
				:status="voiceStatus"
				:disabled="!voiceAvailable"
				:seconds="voiceSeconds"
				@click="onVoiceClick"
			/>
			<button
				v-if="streaming && sessionId"
				type="button"
				:class="styles.sendButton"
				:aria-label="t('chatInputStopButtonTooltip')"
				@click="onStop"
			>
				<IconStopFill16/>
			</button>
			<button
				v-else
				type="button"
				:class="[styles.sendButton, !canSend && styles.disabled]"
				:aria-label="t('send')"
				:aria-disabled="!canSend"
				@click="send"
			>
				<IconSendOutline16/>
			</button>
		</div>
	</div>
	<DragMask v-if="dragging"/>
</div>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef } from 'vue';
import {
	IconAddOutline16,
	IconFileTextOutline16,
	IconPaperclipOutline16,
	IconSendOutline16,
	IconStopFill16,
} from '../base/icons.js';
import { useIsMobile } from '../../app/viewport.js';
import { sendMessage, stopReply, useChatStore } from '../../services/chat/store.js';
import {
	addDraftDocuments,
	addDraftFiles,
	getDraft,
	prepareDraftMessage,
	removeDraftAttachment,
	retryDraftAttachment,
	setDraftText,
	useDrafts,
} from '../../services/chat/drafts.js';
import { stopReadAloud } from '../../services/speech/readAloud.js';
import { getCredential } from '../../services/credential.js';
import IconButton from '../base/IconButton.vue';
import Menu from '../base/Menu.vue';
import { useAssistantSettings } from '../settings/useAssistantSettings.js';
import { showToast } from '../base/toastState.js';
import { ACCEPT } from '../../services/attachments.js';
import { OCR_ACCEPT } from '../../services/ocr.js';
import { getActiveModel, useSettings } from '../../services/settings.js';
import { useTranslate } from '../../i18n/index.js';
import DragMask from './DragMask.vue';
import { useFileDrop } from './DragMask.js';
import DraftAttachments from './DraftAttachments.vue';
import ModelSelector from './ModelSelector.vue';
import { useVoiceInput } from './useVoiceInput.js';
import VoiceButton from './VoiceButton.vue';
import Spectrum from './Spectrum.vue';
import styles from './ChatInput.module.css';
import type { MenuOption } from '../base/types.js';

const props = defineProps<{ sessionId: string | null }>();

const t = useTranslate();
const { ensureApiKey } = useAssistantSettings();
const aiProvider = useSettings((state) => state.aiProvider);
const draft = useDrafts((state) => state.drafts.get(props.sessionId) ?? { text: '', attachments: [] });
const text = computed(() => draft.value.text);
const attachments = computed(() => draft.value.attachments);
const setText = (value: string) => setDraftText(props.sessionId, value);
const draftReady = computed(() => prepareDraftMessage(draft.value) !== null);
const streaming = useChatStore(
	(state) => props.sessionId !== null && Object.hasOwn(state.streaming, props.sessionId),
);
const importingHistory = useChatStore((state) => state.importingHistory);
const isMobile = useIsMobile();
const fileInputRef = ref<HTMLInputElement | null>(null);
const documentInputRef = ref<HTMLInputElement | null>(null);
const textareaRef = ref<HTMLTextAreaElement | null>(null);
const modelSelector = useTemplateRef<InstanceType<typeof ModelSelector>>('modelSelector');

const acceptFiles = (files: File[]) => {
	if (files.length === 0 || useChatStore.getState().importingHistory || !ensureApiKey()) {
		return;
	}
	const error = addDraftFiles(props.sessionId, files);
	if (error) showToast(error);
};

/** 文档识别：走 OCR 接口，结果以文本附件随消息发送 */
const acceptDocuments = (files: File[]) => {
	if (files.length === 0 || useChatStore.getState().importingHistory || !ensureApiKey()) {
		return;
	}
	const credential = getCredential();
	if (credential) {
		const error = addDraftDocuments(props.sessionId, files, credential);
		if (error) {
			showToast(error);
		}
	}
};
const retryFile = (id: string) => {
	const credential = getCredential();
	if (credential && !useChatStore.getState().importingHistory && ensureApiKey()) {
		retryDraftAttachment(props.sessionId, id, credential);
	}
};
const removeFile = (id: string) => {
	if (!useChatStore.getState().importingHistory) {
		removeDraftAttachment(props.sessionId, id);
	}
};
const { dragging } = useFileDrop(acceptFiles);

/** 在光标处插入提示词或转写结果。 */
const insertText = (content: string) => {
	const textarea = textareaRef.value;
	const current = getDraft(props.sessionId).text;
	const start = textarea?.selectionStart ?? current.length;
	const end = textarea?.selectionEnd ?? current.length;
	setText(current.slice(0, start) + content + current.slice(end));
	requestAnimationFrame(() => {
		textarea?.focus({ preventScroll: true });
		textarea?.setSelectionRange(start + content.length, start + content.length);
	});
};
const voice = useVoiceInput(insertText);
const voiceStatus = voice.status;
const voiceSeconds = voice.seconds;
const getAnalyser = voice.getAnalyser;
const toggleVoice = voice.toggle;
const cancelVoice = voice.cancel;
const voiceAvailable = voice.available;
const voiceSupported = voice.supported;

// 欢迎页导入后会话 ID 不变，不能依赖卸载取消语音；订阅开始事件也覆盖快速完成的导入。
const unsubscribeImport = useChatStore.subscribe((state, previous) => {
	if (state.importingHistory && !previous.importingHistory) {
		cancelVoice();
	}
});
onBeforeUnmount(unsubscribeImport);

onMounted(() => {
	// 移动端不自动聚焦，避免一打开就弹出键盘
	if (!isMobile.value) {
		const textarea = textareaRef.value;
		textarea?.focus();
		if (textarea && text.value !== '') {
			textarea.setSelectionRange(textarea.value.length, textarea.value.length);
		}
	}
});

// 移动端录音时用频谱替代输入框内容
const recording = computed(() => voiceStatus.value === 'recording');

// 排队、上传中或上传失败的附件都留在输入框，全部上传成功后才能发送
const canSend = computed(
	() =>
		!importingHistory.value &&
    !streaming.value &&
    voiceStatus.value === 'idle' &&
    draftReady.value,
);

const ensureModel = () => {
	if (getActiveModel()) return true;
	showToast({ key: 'chatNoModel', type: 'error' });
	modelSelector.value?.open();
	return false;
};

const send = () => {
	if (
		useChatStore.getState().importingHistory ||
    voiceStatus.value !== 'idle' ||
    !prepareDraftMessage(getDraft(props.sessionId))
	) {
		return;
	}
	if (!ensureModel()) {
		return;
	}
	// 文本与上传完成态由提交动作读取最新快照，不使用上一次渲染的草稿。
	if (!ensureApiKey() || !sendMessage(props.sessionId)) {
		return;
	}
	stopReadAloud();
	if (isMobile.value) {
		textareaRef.value?.blur();
	} else {
		textareaRef.value?.focus();
	}
};

const onPillClick = (event: MouseEvent) => {
	if (event.target === event.currentTarget) {
		textareaRef.value?.focus({ preventScroll: true });
	}
};
const onFileInput = (event: Event) => {
	const input = event.target as HTMLInputElement;
	acceptFiles(Array.from(input.files ?? []));
	input.value = '';
};
const onDocumentInput = (event: Event) => {
	const input = event.target as HTMLInputElement;
	acceptDocuments(Array.from(input.files ?? []));
	input.value = '';
};
const onTextInput = (event: Event) => {
	setText((event.target as HTMLTextAreaElement).value);
};
const onTextareaMouseDown = (event: MouseEvent) => {
	// 首次点击时手动聚焦，避免 Safari 把整个页面滚到输入框位置。
	if (
		isMobile.value &&
    event.button === 0 &&
    window.document.activeElement !== event.currentTarget
	) {
		event.preventDefault()
		;(event.currentTarget as HTMLTextAreaElement).focus({ preventScroll: true });
	}
};
const onTextareaKeyDown = (event: KeyboardEvent) => {
	if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) {
		event.preventDefault();
		send();
	}
};
const onPaste = (event: ClipboardEvent) => {
	const files = Array.from(event.clipboardData?.files ?? []);
	if (files.length > 0) {
		event.preventDefault();
		acceptFiles(files);
	}
};
const onVoiceClick = () => {
	if (
		voiceStatus.value !== 'idle' ||
    (!useChatStore.getState().importingHistory && ensureApiKey())
	) {
		void toggleVoice();
	}
};
const onStop = () => {
	if (!props.sessionId) return;
	stopReadAloud();
	stopReply(props.sessionId);
};

const menuOptions = computed<MenuOption[]>(() => {
	const options: MenuOption[] = [
		{
			key: 'upload',
			label: t('uploadFile'),
			icon: IconPaperclipOutline16,
			onSelect: () => {
				if (ensureApiKey()) {
					fileInputRef.value?.click();
				}
			},
		},
	];
	if (aiProvider.value === 'deepseek') {
		options.push({
			key: 'document',
			label: t('documentOcr'),
			icon: IconFileTextOutline16,
			onSelect: () => {
				if (ensureApiKey()) {
					documentInputRef.value?.click();
				}
			},
		});
	}
	return options;
});
</script>
