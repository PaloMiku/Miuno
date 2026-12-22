<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<Menu :options="options" :menuClassName="styles.menu">
	<template #default="{ open, toggle }">
		<button
			type="button"
			:class="[styles.chip, open && styles.open]"
			aria-haspopup="menu"
			:aria-expanded="open"
			:aria-label="label"
			@click="toggle"
		>
			<span :class="styles.label">{{ current.short }}</span>
			<span :class="styles.effortValue">{{ t(EFFORT_LABELS[effort]) }}</span>
			<IconChevronDownOutline14 :class="styles.chevron" aria-hidden="true"/>
		</button>
	</template>
</Menu>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { useBillingPeriod } from '../../services/providers/deepseek/pricing.js';
import { useSettings } from '../../services/settings.js';
import Menu from '../base/Menu.vue';
import { IconChevronDownOutline14 } from '../base/icons.js';
import { EFFORT_LABELS } from './effort.js';
import ModelPicker from './ModelPicker.vue';
import BillingInfo from './BillingInfo.vue';
import { MODELS } from '../../services/providers/deepseek/models.js';
import styles from './ModelSelector.module.css';
import type { MenuOption } from '../base/types.js';

const t = useTranslate();
const model = useSettings((state) => state.model);
const effort = useSettings((state) => state.effort);
const period = useBillingPeriod();
const current = computed(() => MODELS.find((item) => item.value === model.value) ?? MODELS[0]);

const label = computed(() => [
	t('modelSelectorLabel', { model: current.value.name + ' ' + current.value.version }),
	t('effortTitle') + ' ' + t(EFFORT_LABELS[effort.value]),
].join(', '));

const options = computed<MenuOption[]>(() => [
	{
		key: 'model',
		render: ModelPicker,
		renderProps: { current: current.value, effort: effort.value },
	},
	{
		key: 'billing',
		separated: true,
		render: BillingInfo,
		renderProps: { model: model.value, period: period.value },
	},
]);
</script>
