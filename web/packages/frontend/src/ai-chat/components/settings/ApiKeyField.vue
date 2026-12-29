<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkInput
	v-model="apiKeyModel"
	type="password"
	:placeholder="placeholder"
	autocomplete="off"
	:spellcheck="false"
>
	<template #label>API Key</template>
	<template v-if="provider === 'magpie'" #caption>{{ t('magpieApiKeyOptional') }}</template>
</MkInput>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import MkInput from '@/components/MkInput.vue';
import { getActiveApiKey, setApiKey, useSettings } from '../../services/settings.js';
import { useTranslate } from '../../i18n/index.js';

const t = useTranslate();
const provider = useSettings((state) => state.aiProvider);
const apiKey = useSettings((state) => getActiveApiKey(state));
const apiKeyModel = computed({
	get: () => apiKey.value ?? '',
	set: (value: string) => setApiKey(value === '' ? null : value),
});
const placeholder = computed(() =>
	t(
		provider.value === 'openrouter'
			? 'openrouterApiKeyPlaceholder'
			: provider.value === 'magpie'
				? 'magpieApiKeyPlaceholder'
				: 'apiKeyPlaceholder',
	),
);
</script>
