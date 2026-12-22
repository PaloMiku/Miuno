<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<span :class="styles.anchor">
	<button
		type="button"
		:class="[styles.chip, open && styles.open]"
		aria-haspopup="dialog"
		:aria-expanded="open"
		:aria-label="label"
		@click="toggle"
	>
		<span :class="styles.chipIcon" aria-hidden="true">
			<ModelLogo :provider="provider" :modelId="model" hideFallback/>
		</span>
		<span :class="styles.label">{{ current.short }}</span>
		<span :class="styles.effortValue">{{ t(EFFORT_LABELS[effort]) }}</span>
		<IconChevronDownOutline14 :class="styles.chevron" aria-hidden="true"/>
	</button>
</span>
<Modal
	v-if="open"
	:className="styles.dialog"
	:mainClassName="styles.dialogMain"
	@close="close"
>
	<ModelPicker :current="current" :effort="effort"/>
</Modal>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { getProviderModel } from '../../services/providers/catalog.js';
import { useSettings } from '../../services/settings.js';
import Modal from '../base/Modal.vue';
import ModelLogo from '../base/ModelLogo.vue';
import { IconChevronDownOutline14 } from '../base/icons.js';
import { EFFORT_LABELS } from './effort.js';
import ModelPicker from './ModelPicker.vue';
import styles from './ModelSelector.module.css';

const t = useTranslate();
const provider = useSettings((state) => state.aiProvider);
const model = useSettings((state) =>
	state.aiProvider === 'openrouter' ? state.openrouterModel : state.model,
);
const effort = useSettings((state) => state.effort);
const current = computed(() => getProviderModel(provider.value, model.value));
const currentLabel = computed(() =>
	[current.value.name, current.value.version].filter(Boolean).join(' '),
);

const label = computed(() => [
	t('modelSelectorLabel', { model: currentLabel.value }),
	t('effortTitle') + ' ' + t(EFFORT_LABELS[effort.value]),
].join(', '));

const open = ref(false);
const close = () => {
	open.value = false;
};
const toggle = () => {
	open.value = !open.value;
};
</script>
