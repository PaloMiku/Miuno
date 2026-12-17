<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<button
	v-if="showInput && form.value.value.trim()"
	type="button"
	:class="styles.mobileConfirm"
	:disabled="form.verifying.value"
	@mousedown.prevent
	@click="form.submit"
>
	{{ form.verifying.value ? t('apiKeyVerifying') : t('confirm') }}
</button>
</template>

<script lang="ts" setup>
import { useTranslate } from '../../i18n/index.js';
import styles from './Settings.module.css';
import type { ApiKeyEditor } from './useApiKeyEditor.js';

const props = defineProps<{ editor: ApiKeyEditor }>();
const t = useTranslate();
const { showInput, form } = props.editor;
</script>
