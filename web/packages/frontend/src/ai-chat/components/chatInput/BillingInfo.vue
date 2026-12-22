<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="styles.billing">
	<details :class="styles.period">
		<summary>
			<span :class="[styles.rate, offPeak && styles.saving]">
				{{ t(offPeak ? 'billingOffPeakValue' : 'billingPeakValue') }}
				<i class="ti ti-info-circle" aria-hidden="true"></i>
			</span>
			<span>{{ t('billingPerMillion') }}</span>
		</summary>
		<div :class="styles.rule">{{ t('billingRule') }}</div>
	</details>
	<table :class="styles.prices">
		<thead>
			<tr>
				<th scope="col">{{ t('billingModel') }}</th>
				<th scope="col">{{ t('billingInput') }}</th>
				<th scope="col">{{ t('billingOutput') }}</th>
			</tr>
		</thead>
		<tbody>
			<tr v-for="item in MODELS" :key="item.value" :class="item.value === model && styles.currentPrice">
				<th scope="row">{{ item.short }}</th>
				<td>{{ formatPrice(priceFor(item.value, period, source).input, source) }}</td>
				<td>{{ formatPrice(priceFor(item.value, period, source).output, source) }}</td>
			</tr>
		</tbody>
	</table>
</div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { formatPrice, priceFor } from '../../services/providers/deepseek/pricing.js';
import { useSettings } from '../../services/settings.js';
import { MODELS } from '../../services/providers/deepseek/models.js';
import styles from './ModelSelector.module.css';
import type { BillingPeriod } from '../../services/providers/deepseek/pricing.js';
import type { ChatModel } from '../../services/providers/types.js';

const props = defineProps<{ model: ChatModel; period: BillingPeriod }>();
const t = useTranslate();
const source = useSettings((state) => state.aiSource);
const offPeak = computed(() => props.period === 'offpeak');
</script>
