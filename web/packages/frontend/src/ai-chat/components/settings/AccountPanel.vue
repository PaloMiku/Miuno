<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="_gaps_m">
	<MkRadios
		v-model="sourceModel"
		:options="sourceOptions"
		:aria-label="t('aiSource')"
	>
		<template #label>{{ t('aiSource') }}</template>
	</MkRadios>

	<ApiKeyField/>
</div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import MkRadios from '@/components/MkRadios.vue';
import { setAISource, useSettings } from '../../services/settings.js';
import { useTranslate } from '../../i18n/index.js';
import ApiKeyField from './ApiKeyField.vue';

const t = useTranslate();
const source = useSettings((state) => state.aiSource);
const sourceModel = computed({
	get: () => source.value,
	set: (value: string) => setAISource(value === 'intl' ? 'intl' : 'cn'),
});
const sourceOptions = computed(() => [
	{ value: 'cn', label: t('aiSourceCn') },
	{ value: 'intl', label: t('aiSourceIntl') },
]);
</script>
