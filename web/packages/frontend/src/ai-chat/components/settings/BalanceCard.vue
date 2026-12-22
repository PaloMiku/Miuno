<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<section class="_panel" :class="styles.balance">
	<div :class="styles.head">
		<span>{{ t('accountBalanceTitle') }}</span>
		<MkButton
			transparent
			small
			iconOnly
			:disabled="!apiKey || refreshing || status === 'loading'"
			:aria-label="t('accountRefresh')"
			@click="refresh"
		>
			<i class="ti ti-refresh"></i>
		</MkButton>
	</div>
	<div :class="styles.amount">
		<template v-if="balance">{{ formatBalance(balance) }}</template>
		<template v-else>--</template>
	</div>
	<div role="status" class="_caption">{{ balanceMeta }}</div>
	<div :class="styles.actions">
		<MkButton type="a" primary small :href="topUpLink" target="_blank" rel="noreferrer">{{ t('topUp') }}</MkButton>
		<MkButton type="a" small :href="usageLink" target="_blank" rel="noreferrer">{{ t('accountUsage') }}</MkButton>
	</div>
</section>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import MkButton from '@/components/MkButton.vue';
import { useTranslate } from '../../i18n/index.js';
import { formatBalance, formatMoney, refreshBalance, useBalance } from '../../services/balance.js';
import { getTopUpUrl, getUsageUrl } from '../../services/providers/urls.js';
import { useSettings } from '../../services/settings.js';
import styles from './BalanceCard.module.css';

const t = useTranslate();
const provider = useSettings((state) => state.aiProvider);
const apiKey = useSettings((state) =>
	state.aiProvider === 'openrouter' ? state.openrouterApiKey : state.apiKey,
);
const status = useBalance((state) => state.status);
const balance = useBalance((state) => state.balance);
const error = useBalance((state) => state.error);
const refreshing = ref(false);
const source = useSettings((state) => state.aiSource);
const topUpLink = computed(() => getTopUpUrl(provider.value, source.value));
const usageLink = computed(() => getUsageUrl(provider.value, source.value));

const refresh = async () => {
	if (refreshing.value) return;
	if (!apiKey.value) return;
	refreshing.value = true;
	try {
		await refreshBalance(true);
	} finally {
		refreshing.value = false;
	}
};

const balanceMeta = computed(() =>
	balance.value
		? balance.value.used !== undefined
			? t('balanceOpenRouterBreakdown', {
				toppedUp: formatMoney(balance.value.currency, balance.value.toppedUp),
				used: formatMoney(balance.value.currency, balance.value.used),
			})
			: t('balanceBreakdown', {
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
