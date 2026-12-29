<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="_gaps_m">
	<MkRadios
		v-model="providerModel"
		:options="providerOptions"
		:aria-label="t('aiProvider')"
	>
		<template #label>{{ t('aiProvider') }}</template>
	</MkRadios>

	<MkRadios
		v-if="provider === 'deepseek'"
		v-model="sourceModel"
		:options="sourceOptions"
		:aria-label="t('aiSource')"
	>
		<template #label>{{ t('aiSource') }}</template>
	</MkRadios>

	<MkInput
		v-if="provider === 'magpie'"
		v-model="magpieBaseUrlModel"
		type="url"
		:placeholder="DEFAULT_MAGPIE_BASE_URL"
		:spellcheck="false"
	>
		<template #label>{{ t('magpieGatewayUrl') }}</template>
		<template #caption>{{ t('magpieGatewayUrlDescription') }}</template>
	</MkInput>

	<ApiKeyField/>
	<MkSwitch v-if="provider === 'openrouter'" v-model="chinaBillingRegionModel">
		<template #label>{{ t('settingsOpenRouterChinaBillingRegion') }}</template>
		<template #caption>{{ t('settingsOpenRouterChinaBillingRegionDescription') }}</template>
	</MkSwitch>
</div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import MkInput from '@/components/MkInput.vue';
import MkRadios from '@/components/MkRadios.vue';
import MkSwitch from '@/components/MkSwitch.vue';
import {
	isProviderId,
} from '../../services/providers/catalog.js';
import { DEFAULT_MAGPIE_BASE_URL } from '../../services/providers/magpie/models.js';
import {
	setAIProvider,
	setAISource,
	setMagpieBaseUrl,
	setOpenRouterChinaBillingRegion,
	useSettings,
} from '../../services/settings.js';
import { useTranslate } from '../../i18n/index.js';
import ApiKeyField from './ApiKeyField.vue';

const t = useTranslate();
const provider = useSettings((state) => state.aiProvider);
const providerModel = computed({
	get: () => provider.value,
	set: (value: string) => setAIProvider(isProviderId(value) ? value : 'deepseek'),
});
const providerOptions = computed(() => [
	{ value: 'deepseek', label: t('aiProviderDeepSeek') },
	{ value: 'openrouter', label: t('aiProviderOpenRouter') },
	{ value: 'magpie', label: t('aiProviderMagpie') },
]);
const magpieBaseUrl = useSettings((state) => state.magpieBaseUrl);
const magpieBaseUrlModel = computed({
	get: () => magpieBaseUrl.value,
	set: (value: string) => setMagpieBaseUrl(value),
});
const source = useSettings((state) => state.aiSource);
const sourceModel = computed({
	get: () => source.value,
	set: (value: string) => setAISource(value === 'intl' ? 'intl' : 'cn'),
});
const sourceOptions = computed(() => [
	{ value: 'cn', label: t('aiSourceCn') },
	{ value: 'intl', label: t('aiSourceIntl') },
]);
const chinaBillingRegion = useSettings((state) => state.openrouterChinaBillingRegion);
const chinaBillingRegionModel = computed({
	get: () => chinaBillingRegion.value,
	set: (value: boolean) => setOpenRouterChinaBillingRegion(value),
});
</script>
