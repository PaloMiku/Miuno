<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<section :class="[styles.card, !interactive && styles.cardResult]">
	<div :class="styles.head">
		<span :class="styles.title">{{ t(ACTION_TITLE_KEYS[step.action]) }}</span>
	</div>
	<template v-if="displayDetails.length > 0">
		<div v-for="(line, index) in displayDetails" :key="index" :class="styles.detail">
			{{ line }}
		</div>
	</template>
	<div v-else-if="step.pluginName" :class="styles.detail">
		{{ t('pluginConfirmPluginName', { name: step.pluginName }) }}
	</div>
	<div v-if="step.status === 'failed' && step.message" :class="[styles.detail, styles.error]">
		{{ step.message }}
	</div>
	<div :class="styles.footer">
		<template v-if="step.status === 'pending'">
			<span v-if="!interactive" :class="styles.statusText">
				{{ submitting ? t('pluginConfirmSubmitting') : t('pluginConfirmWaiting') }}
			</span>
			<template v-else>
				<button type="button" :class="styles.cancelButton" @click="answer(false)">
					{{ t('pluginConfirmCancel') }}
				</button>
				<button type="button" :class="styles.confirmButton" @click="answer(true)">
					{{ t('pluginConfirmConfirm') }}
				</button>
			</template>
		</template>
		<span v-else :class="styles.statusText">{{ statusText }}</span>
	</div>
</section>
</template>

<script lang="ts" setup>
import { computed, ref, watch } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { answerPluginConfirm, usePendingPluginConfirm } from '../../services/tools/pluginConfirm.js';
import styles from './PluginConfirmStep.module.css';
import type { TranslationKey } from '../../i18n/index.js';
import type { PluginConfirmAction, PluginConfirmRequest } from '../../services/tools/pluginConfirm.js';
import type { PluginConfirmStep as PluginConfirmStepType } from '../../services/chat/view.js';

const props = defineProps<{
	step: PluginConfirmStepType
}>();

const ACTION_TITLE_KEYS: Record<PluginConfirmAction, TranslationKey> = {
	install: 'miunoToolPluginInstall',
	update: 'miunoToolPluginUpdate',
	uninstall: 'miunoToolPluginUninstall',
	active: 'miunoToolPluginActive',
	reload: 'miunoToolPluginReload',
	configure: 'miunoToolPluginConfig',
};

const t = useTranslate();
const pending = usePendingPluginConfirm((state) => state.pending[props.step.callId]);
const lastPending = ref<PluginConfirmRequest | null>(null);
const submitting = ref(false);

watch(
	pending,
	(value) => {
		if (value) lastPending.value = value;
	},
	{ immediate: true },
);

const interactive = computed(() => props.step.status === 'pending' && !!pending.value);
const displayDetails = computed(
	() => pending.value?.details ?? lastPending.value?.details ?? [],
);
const statusText = computed(() => {
	switch (props.step.status) {
		case 'confirmed':
			return t('pluginConfirmConfirmed');
		case 'cancelled':
			return t('pluginConfirmCancelled');
		case 'expired':
			return t('pluginConfirmExpired');
		case 'failed':
			return t('pluginConfirmFailed');
		default:
			return t('pluginConfirmWaiting');
	}
});

const answer = (approved: boolean) => {
	if (!interactive.value || submitting.value) return;
	submitting.value = true;
	if (!answerPluginConfirm(props.step.callId, approved)) {
		submitting.value = false;
	}
};
</script>
