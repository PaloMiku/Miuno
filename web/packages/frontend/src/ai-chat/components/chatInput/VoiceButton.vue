<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<span v-if="recording" :class="styles.timer">{{ t('voiceInputTimer', { seconds }) }}</span>
<Tooltip :content="label">
	<button
		type="button"
		:class="[styles.button, recording && styles.recording, disabled && styles.disabled]"
		:aria-label="label"
		:aria-pressed="recording"
		:aria-disabled="disabled"
		@click="onClick"
	>
		<span v-if="recording" :class="styles.active">
			<span :class="styles.halo"></span>
			<span :class="styles.core"></span>
			<span :class="styles.outline"><IconMicOutline16/></span>
			<span :class="styles.glyph"><IconMicFill16/></span>
		</span>
		<span v-else-if="status === 'transcribing'" :class="styles.loading"></span>
		<IconMicOutline16 v-else/>
	</button>
</Tooltip>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { IconMicFill16, IconMicOutline16 } from '../base/icons.js';
import Tooltip from '../base/Tooltip.vue';
import styles from './VoiceButton.module.css';
import type { VoiceInputStatus } from './useVoiceInput.js';

const props = withDefaults(
	defineProps<{
		status: VoiceInputStatus
		disabled?: boolean
		seconds: number
	}>(),
	{ disabled: false },
);
const emit = defineEmits<{ click: [] }>();

const t = useTranslate();
const recording = computed(() => props.status === 'recording');
const label = computed(() =>
	props.disabled
		? t('voiceInputRequiresHttps')
		: recording.value
			? t('voiceInputStop')
			: props.status === 'transcribing'
				? t('voiceInputCancel')
				: t('voiceInput'),
);
const onClick = () => {
	if (!props.disabled) {
		emit('click');
	}
};
</script>
