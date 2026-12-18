<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<Modal
	:title="t('shareDialogTitle')"
	closable
	:className="styles.dialog"
	:mainClassName="styles.main"
	@close="closeDialog"
>
	<div :class="styles.layout">
		<div :class="styles.controls">
			<label v-if="question" :class="styles.checkbox">
				<input v-model="includeQuestion" type="checkbox" :disabled="busy">
				<span>{{ t('shareIncludingQuestion') }}</span>
			</label>
			<div :class="styles.themeControl">
				<span>{{ t('shareTheme') }}</span>
				<div :class="styles.themeGroup" role="group" :aria-label="t('shareTheme')">
					<button
						type="button"
						:class="[styles.themeButton, theme === 'light' && styles.themeButtonActive]"
						:aria-pressed="theme === 'light'"
						@click="theme = 'light'"
					>
						{{ t('shareThemeLight') }}
					</button>
					<button
						type="button"
						:class="[styles.themeButton, theme === 'dark' && styles.themeButtonActive]"
						:aria-pressed="theme === 'dark'"
						@click="theme = 'dark'"
					>
						{{ t('shareThemeDark') }}
					</button>
				</div>
			</div>
		</div>
		<div :class="styles.preview">
			<div :class="styles.previewCard">
				<ShareCard
					:markdown="markdown"
					:question="question"
					:includeQuestion="includeQuestion"
					:theme="theme"
					:sources="sources"
					cacheKey="share-preview"
				/>
			</div>
		</div>
	</div>
	<template #footer>
		<div :class="styles.actions">
			<Button variant="outlined" size="m" :disabled="busy" @click="closeDialog">
				{{ t('cancel') }}
			</Button>
			<Button size="m" :disabled="busy" @click="confirm">
				{{ t(busy ? 'shareGenerating' : 'shareToPost') }}
			</Button>
		</div>
	</template>
</Modal>
</template>

<script lang="ts" setup>
import { ref } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import Modal from '../base/Modal.vue';
import Button from '../base/Button.vue';
import { showToast } from '../base/toastState.js';
import ShareCard from './ShareCard.vue';
import { renderShareImages } from './renderShareImages.js';
import styles from './ShareDialog.module.css';
import type { Source } from '../../services/chat/view.js';
import { uploadFile } from '@/utility/drive.js';
import * as os from '@/os.js';

const props = withDefaults(
	defineProps<{
		markdown: string
		question?: string
		sources?: Source[]
	}>(),
	{ question: undefined, sources: undefined },
);

const emit = defineEmits<{ close: [] }>();

const t = useTranslate();
const includeQuestion = ref(Boolean(props.question));
const theme = ref<'light' | 'dark'>(
	typeof window !== 'undefined' &&
		typeof window.matchMedia === 'function' &&
		window.matchMedia('(prefers-color-scheme: dark)').matches
		? 'dark'
		: 'light',
);
const busy = ref(false);

const closeDialog = () => {
	if (busy.value) return;
	emit('close');
};

const confirm = async () => {
	if (busy.value) return;
	busy.value = true;
	try {
		const blobs = await renderShareImages({
			markdown: props.markdown,
			question: props.question,
			includeQuestion: includeQuestion.value && Boolean(props.question),
			theme: theme.value,
			sources: props.sources,
		});
		const stamp = Date.now();
		const files = await Promise.all(
			blobs.map((blob, index) =>
				uploadFile(blob, {
					name: `miuno-ai-${stamp}${blobs.length > 1 ? `-${index + 1}` : ''}.png`,
				}).filePromise,
			),
		);
		emit('close');
		void os.post({ initialFiles: files });
	} catch {
		showToast({ key: 'shareFailed', type: 'error' });
	} finally {
		busy.value = false;
	}
};
</script>
