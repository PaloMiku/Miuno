<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="styles.cell">
	<div :class="styles.apiKey">
		<div :class="styles.label">{{ t('apiKeyStart') }}</div>
		<div v-if="apiKey && !editing" :class="styles.apiKeySaved">
			<span :class="styles.apiKeyMask">{{ '•'.repeat(Math.min(apiKey.length, 16)) }}</span>
			<IconButton
				tone="primary"
				:icon="IconEditOutline16"
				:tooltip="t('apiKeyEdit')"
				@click="setEditing(true)"
			/>
			<IconButton
				:icon="IconTrashOutline16"
				:tooltip="t('removeApiKey')"
				@click="setApiKey(null)"
			/>
		</div>
		<div v-else :class="styles.apiKeyInput">
			<input
				type="password"
				:placeholder="t('apiKeyPlaceholder')"
				autocomplete="off"
				spellcheck="false"
				:autofocus="!isMobile || editing"
				:value="form.value.value"
				@input="onInput"
				@keydown="onKeyDown"
				@blur="onBlur"
			/>
			<template v-if="!isMobile && form.value.value.trim()">
				<span :class="styles.divider"></span>
				<button
					type="button"
					:class="styles.confirm"
					:disabled="form.verifying.value"
					@mousedown.prevent
					@click="form.submit"
				>
					{{ form.verifying.value ? t('apiKeyVerifying') : t('confirm') }}
				</button>
			</template>
		</div>
		<div v-if="showInput && form.error.value" :class="styles.error">{{ form.error.value }}</div>
	</div>
</div>
</template>

<script lang="ts" setup>
import { IconEditOutline16, IconTrashOutline16 } from '../base/icons.js';
import { setApiKey } from '../../services/settings.js';
import { useIsMobile } from '../../app/viewport.js';
import IconButton from '../base/IconButton.vue';
import { useTranslate } from '../../i18n/index.js';
import styles from './Settings.module.css';
import type { ApiKeyEditor } from './useApiKeyEditor.js';

const props = defineProps<{ editor: ApiKeyEditor }>();

const t = useTranslate();
const isMobile = useIsMobile();
const { apiKey, editing, setEditing, form, showInput } = props.editor;

const onInput = (event: Event) => {
	form.value.value = (event.target as HTMLInputElement).value;
};
const onKeyDown = (event: KeyboardEvent) => {
	if (event.key === 'Enter' && !event.isComposing) {
		void form.submit();
	}
};
const onBlur = () => {
	// 修改时没输入就离开，回到已保存的状态
	if (apiKey.value && !form.value.value.trim()) {
		setEditing(false);
	}
};
</script>
