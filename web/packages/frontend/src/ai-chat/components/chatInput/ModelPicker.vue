<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div ref="models" role="group" :aria-label="t('billingModel')">
	<label v-for="item in MODELS" :key="item.value" :class="styles.modelRow">
		<input
			type="radio"
			:name="id + '-model'"
			:checked="item.value === current.value"
			@change="setModel(item.value)"
		/>
		<DeepSeekIcon :class="styles.icon"/>
		<span :class="styles.name">{{ item.name }}</span>
		<span :class="styles.version">{{ item.version }}</span>
		<IconCheckOutline16 v-if="item.value === current.value" :class="styles.trailing"/>
	</label>
</div>
<div role="group" :aria-label="t('effortTitle')" :class="styles.effort">
	<span>{{ t('effortTitle') }}</span>
	<div :class="styles.segments">
		<label v-for="value in EFFORTS" :key="value">
			<input
				type="radio"
				:name="id + '-effort'"
				:checked="value === effort"
				@change="setEffort(value)"
			/>
			{{ t(EFFORT_LABELS[value]) }}
		</label>
	</div>
</div>
</template>

<script setup lang="ts">
import { onMounted, ref, useId } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { setEffort, setModel } from '../../services/settings.js';
import { IconCheckOutline16 } from '../base/icons.js';
import DeepSeekIcon from '../base/icons/DeepSeekIcon.vue';
import { EFFORT_LABELS, EFFORTS } from './effort.js';
import { MODELS } from '../../services/providers/deepseek/models.js';
import styles from './ModelSelector.module.css';
import type { ThinkingEffort } from '../../services/providers/types.js';

defineProps<{ current: typeof MODELS[number]; effort: ThinkingEffort }>();
defineEmits<{ select: [] }>();
const id = useId();
const t = useTranslate();
const models = ref<HTMLElement>();

onMounted(() => {
	models.value?.querySelector<HTMLInputElement>('input:checked')?.focus({ preventScroll: true });
});
</script>
