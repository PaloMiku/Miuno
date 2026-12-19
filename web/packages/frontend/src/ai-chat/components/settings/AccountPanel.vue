<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="styles.panel">
	<section v-if="apiKeyEditor.apiKey.value" :class="styles.balanceCard">
		<div :class="styles.balanceHead">
			<span><i class="ti ti-wallet" aria-hidden="true"></i> {{ t('accountBalanceTitle') }}</span>
			<IconButton
				:icon="IconRefreshOutline16"
				:tooltip="t('accountRefresh')"
				:disabled="refreshing || status === 'loading'"
				@click="refresh"
			/>
		</div>
		<div :class="styles.balanceAmount">
			<template v-if="balance">{{ formatBalance(balance) }}</template>
			<span v-else-if="status === 'loading'" :class="styles.loadingValue"></span>
			<template v-else>--</template>
		</div>
		<div role="status" :class="styles.balanceMeta">{{ balanceMeta }}</div>
		<div :class="styles.balanceActions">
			<a :class="styles.primaryLink" :href="topUpLink" target="_blank" rel="noreferrer">{{ t('topUp') }}</a>
			<a :class="styles.secondaryLink" :href="usageLink" target="_blank" rel="noreferrer">{{ t('accountUsage') }}</a>
		</div>
	</section>

	<section :class="styles.sourceCard">
		<div :class="styles.sourceText">
			<div :class="styles.label"><i class="ti ti-world" aria-hidden="true"></i> {{ t('aiSource') }}</div>
			<div :class="styles.description">{{ t('aiSourceDescription') }}</div>
		</div>
		<div role="radiogroup" :aria-label="t('aiSource')" :class="styles.sources">
			<label v-for="option in sourceOptions" :key="option.value" :class="styles.sourceOption">
				<input v-model="sourceModel" type="radio" :name="sourceName" :value="option.value"/>
				<span>{{ option.label }}</span>
				<small>{{ option.caption }}</small>
			</label>
		</div>
	</section>

	<section :class="styles.keyCard">
		<ApiKeyField :editor="apiKeyEditor" :keysUrl="apiKeysUrl(source)"/>
		<div :class="styles.notice"><i class="ti ti-lock" aria-hidden="true"></i>{{ t('apiKeySavedLocally') }}</div>
	</section>
</div>
</template>

<script lang="ts" setup>
import { computed, ref, useId } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { formatBalance, formatMoney, refreshBalance, useBalance } from '../../services/balance.js';
import { apiKeysUrl, topUpUrl, usageUrl } from '../../services/deepseekUrls.js';
import { getSourceConfig } from '../../services/aiSource.js';
import { setAISource, useSettings } from '../../services/settings.js';
import { IconRefreshOutline16 } from '../base/icons.js';
import IconButton from '../base/IconButton.vue';
import ApiKeyField from './ApiKeyField.vue';
import styles from './AccountPanel.module.css';
import type { AISource } from '../../services/aiSource.js';
import type { ApiKeyEditor } from './useApiKeyEditor.js';

defineProps<{ apiKeyEditor: ApiKeyEditor }>();

const t = useTranslate();
const status = useBalance((state) => state.status);
const balance = useBalance((state) => state.balance);
const error = useBalance((state) => state.error);
const refreshing = ref(false);
const source = useSettings((state) => state.aiSource);
const sourceModel = computed({
	get: () => source.value,
	set: (value: AISource) => setAISource(value),
});
const sourceName = useId();
const sourceOptions = computed(() => [
	{ value: 'cn', label: t('aiSourceCn'), caption: getSourceConfig('cn').currency },
	{ value: 'intl', label: t('aiSourceIntl'), caption: getSourceConfig('intl').currency },
] as const);
const topUpLink = computed(() => topUpUrl(source.value));
const usageLink = computed(() => usageUrl(source.value));

const refresh = async () => {
	if (refreshing.value) return;
	refreshing.value = true;
	try {
		await refreshBalance(true);
	} finally {
		refreshing.value = false;
	}
};

const balanceMeta = computed(() =>
	balance.value
		? t('balanceBreakdown', {
			toppedUp: formatMoney(balance.value.currency, balance.value.toppedUp),
			granted: formatMoney(balance.value.currency, balance.value.granted),
		})
		: status.value === 'error'
			? error.value === 'unauthorized'
				? t('balanceUnauthorized')
				: t('balanceError')
			: status.value === 'loading'
				? t('balanceLoading')
				: t('balanceEmpty'),
);
</script>
