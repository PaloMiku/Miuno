<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkInput
	v-model="apiKeyModel"
	type="password"
	:placeholder="t('apiKeyPlaceholder')"
	autocomplete="off"
	:spellcheck="false"
>
	<template #label>API Key</template>
</MkInput>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import MkInput from '@/components/MkInput.vue';
import { setApiKey, useSettings } from '../../services/settings.js';
import { useTranslate } from '../../i18n/index.js';

const t = useTranslate();
const apiKey = useSettings((state) => state.apiKey);
const apiKeyModel = computed({
	get: () => apiKey.value ?? '',
	set: (value: string) => setApiKey(value === '' ? null : value),
});
</script>
