<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<span :class="[styles.anchor, variant === 'field' && styles.anchorField]">
	<button
		type="button"
		:class="[variant === 'field' ? styles.field : styles.chip, open && styles.open]"
		aria-haspopup="dialog"
		:aria-expanded="open"
		:aria-label="label"
		@click="toggle"
	>
		<span v-if="model" :class="styles.chipIcon" aria-hidden="true">
			<ModelLogo :provider="provider" :modelId="model" hideFallback/>
		</span>
		<span :class="variant === 'field' ? styles.fieldLabel : styles.label">{{ displayLabel }}</span>
		<template v-if="target === 'chat'">
			<span :class="styles.effortValue">{{ t(EFFORT_LABELS[effort]) }}</span>
		</template>
		<IconChevronDownOutline14 :class="styles.chevron" aria-hidden="true"/>
	</button>
</span>
<Modal
	v-if="open"
	:className="styles.dialog"
	:mainClassName="styles.dialogMain"
	@close="close"
>
	<ModelPicker :current="current" :effort="effort" :target="target"/>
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

const props = withDefaults(
	defineProps<{
		target?: 'chat' | 'editor' | 'note'
		variant?: 'chip' | 'field'
	}>(),
	{ target: 'chat', variant: 'chip' },
);

const t = useTranslate();
const provider = useSettings((state) => state.aiProvider);
const model = useSettings((state) => {
	if (props.target === 'editor') {
		return state.aiProvider === 'openrouter'
			? state.openrouterEditorAiModel
			: state.editorAiModel;
	}
	if (props.target === 'note') {
		return state.aiProvider === 'openrouter'
			? state.openrouterNoteAssistantModel
			: state.noteAssistantModel;
	}
	return state.aiProvider === 'openrouter' ? state.openrouterModel : state.model;
});
const effort = useSettings((state) => state.effort);
const current = computed(() =>
	model.value ? getProviderModel(provider.value, model.value) : null,
);
const currentLabel = computed(() =>
	current.value
		? [current.value.name, current.value.version].filter(Boolean).join(' ')
		: t('modelSelectPlaceholder'),
);
const displayLabel = computed(() =>
	props.variant === 'field' ? currentLabel.value : current.value?.short ?? currentLabel.value,
);

const label = computed(() => {
	const modelLabel = t('modelSelectorLabel', { model: currentLabel.value });
	if (props.target !== 'chat') {
		return modelLabel;
	}
	return [modelLabel, t('effortTitle') + ' ' + t(EFFORT_LABELS[effort.value])].join(', ');
});

const emit = defineEmits<{ close: [] }>();
const open = ref(false);
const close = () => {
	open.value = false;
	emit('close');
};
const toggle = () => {
	open.value = !open.value;
};
const openPicker = () => {
	open.value = true;
};

defineExpose({ open: openPicker });
</script>
