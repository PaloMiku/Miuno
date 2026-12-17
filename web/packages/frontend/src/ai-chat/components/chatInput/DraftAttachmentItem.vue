<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<FileCard
	:name="item.file.name"
	:size="item.file.size"
	:status="status"
	:link="link"
	:error="error"
	:note="note"
	:onRetry="retry"
	:onRemove="onRemove"
	:onOpen="open"
/>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import FileCard from '../files/FileCard.vue';
import { openOcrPreview } from '../files/ocrPreviewState.js';
import { useFileView } from '../files/useFileView.js';
import type { DraftAttachment } from '../../services/chat/drafts.js';

const props = defineProps<{
	item: DraftAttachment
	onRetry: () => void
	onRemove: () => void
}>();

const t = useTranslate();
const { link } = useFileView(() => props.item.file, () => props.item.file.name);
const ocr = computed(() => props.item.ocr);
const status = computed(() => (ocr.value.status === 'processing' ? 'uploading' : ocr.value.status));
const error = computed(() =>
	ocr.value.error ? t(ocr.value.error.key, ocr.value.error.params) : undefined,
);
const retry = computed(() => (ocr.value.retryable ? props.onRetry : undefined));
const note = computed(() => {
	if (props.item.local) {
		return undefined;
	}
	if (ocr.value.status === 'done') {
		return [t('ocrPages', { count: ocr.value.pages ?? 0 }), ocr.value.truncated ? t('ocrTruncated') : '']
			.filter(Boolean)
			.join(' · ');
	}
	if (ocr.value.status === 'processing') {
		return t('ocrProcessing');
	}
	return undefined;
});
const open = computed(() =>
	ocr.value.status === 'done' && ocr.value.text
		? () =>
			openOcrPreview({
				name: props.item.file.name,
				text: ocr.value.text ?? '',
				pages: ocr.value.pages,
			})
		: undefined,
);
</script>
