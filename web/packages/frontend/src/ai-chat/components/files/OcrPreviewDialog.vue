<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<Modal
	v-if="preview"
	:title="preview.name"
	closable
	:className="styles.dialog"
	:mainClassName="styles.main"
	@close="closeOcrPreview"
>
	<template #footer>
		<div :class="styles.actions">
			<Button
				variant="outlined"
				size="m"
				@click="copy"
			>
				{{ t('copy') }}
			</Button>
			<Button size="m" @click="closeOcrPreview">
				{{ t('close') }}
			</Button>
		</div>
	</template>
	<div v-if="preview.pages" :class="styles.meta">
		{{ t('ocrPreviewMeta', { count: preview.pages, chars: preview.text.length.toLocaleString() }) }}
	</div>
	<pre :class="styles.text">{{ preview.text || t('ocrPreviewEmpty') }}</pre>
</Modal>
</template>

<script lang="ts" setup>
import { useTranslate } from '../../i18n/index.js';
import { copyText } from '../../utils/clipboard.js';
import Button from '../base/Button.vue';
import Modal from '../base/Modal.vue';
import { showToast } from '../base/toastState.js';
import { closeOcrPreview, useOcrPreview } from './ocrPreviewState.js';
import styles from './OcrPreview.module.css';

const t = useTranslate();
const preview = useOcrPreview((state) => state.preview);

const copy = async () => {
	if (!preview.value) return;
	if (await copyText(preview.value.text)) {
		showToast({ key: 'copied' });
	} else {
		showToast({ key: 'copyFailed' });
	}
};
</script>
