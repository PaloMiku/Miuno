<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="styles.apiKey">
	<div :class="styles.keyHeader">
		<span :class="styles.label"><i class="ti ti-key" aria-hidden="true"></i> {{ apiKey ? 'API Key' : t('apiKeyStart') }}</span>
		<a :href="keysUrl" target="_blank" rel="noreferrer">{{ t('getApiKey') }} <i class="ti ti-external-link" aria-hidden="true"></i></a>
	</div>
	<div v-if="apiKey && !editing" :class="styles.apiKeySaved">
		<span :class="styles.apiKeyMask" aria-hidden="true">•••• •••• •••• ••••</span>
		<IconButton size="m" tone="primary" :icon="IconEditOutline16" :tooltip="t('apiKeyEdit')" @click="editing = true"/>
		<IconButton size="m" :icon="IconTrashOutline16" :tooltip="t('removeApiKey')" @click="removing = true"/>
	</div>
	<template v-else>
		<div :class="styles.keyControls">
			<div :class="styles.apiKeyInput">
				<input
					v-model="form.value.value"
					type="password"
					:aria-label="t('apiKeyPlaceholder')"
					:aria-invalid="!!form.error.value"
					:placeholder="t('apiKeyPlaceholder')"
					autocomplete="off"
					spellcheck="false"
					:autofocus="editing"
					:readonly="form.verifying.value"
					@keydown.enter="!$event.isComposing && form.submit()"
					@keydown.esc="cancel"
				/>
			</div>
			<Button v-if="editing" size="m" variant="outlined" :disabled="form.verifying.value" @click="cancel">{{ t('cancel') }}</Button>
			<Button size="m" :disabled="form.verifying.value || !form.value.value.trim()" @click="form.submit">
				{{ form.verifying.value ? t('apiKeyVerifying') : t('verifyAndSave') }}
			</Button>
		</div>
		<div v-if="form.error.value" role="alert" :class="styles.error">{{ form.error.value }}</div>
	</template>
</div>
<Modal v-if="removing" :title="t('removeApiKey')" @close="removing = false">
	{{ t('removeKeyNotice') }}
	<template #footer>
		<Button variant="outlined" size="m" autofocus @click="removing = false">{{ t('cancel') }}</Button>
		<Button variant="danger" size="m" @click="remove">{{ t('delete') }}</Button>
	</template>
</Modal>
</template>

<script lang="ts" setup>
import { ref } from 'vue';
import { IconEditOutline16, IconTrashOutline16 } from '../base/icons.js';
import { setApiKey } from '../../services/settings.js';
import Button from '../base/Button.vue';
import Modal from '../base/Modal.vue';
import IconButton from '../base/IconButton.vue';
import { useTranslate } from '../../i18n/index.js';
import styles from './Settings.module.css';
import type { ApiKeyEditor } from './useApiKeyEditor.js';

const props = defineProps<{ editor: ApiKeyEditor; keysUrl: string }>();
const t = useTranslate();
const removing = ref(false);
const { apiKey, editing, form } = props.editor;

function cancel() {
	if (form.verifying.value) return;
	form.reset();
	editing.value = false;
}

function remove() {
	setApiKey(null);
	removing.value = false;
}
</script>
