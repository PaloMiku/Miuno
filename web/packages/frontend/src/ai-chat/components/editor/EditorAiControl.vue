<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<button
	v-if="enabled"
	v-tooltip="hint"
	type="button"
	class="_button"
	:class="[styles.button, { [styles.active]: status !== 'idle' }]"
	:aria-label="hint"
	:aria-pressed="status === 'recording'"
	@click="openMenu"
>
	<i :class="status === 'recording' ? 'ti ti-activity' : status === 'transcribing' ? 'ti ti-loader' : 'ti ti-sparkles'"></i>
</button>
</template>

<script lang="ts" setup>
import { useSettings } from '../../services/settings.js';
import { useEditorAi } from './useEditorAi.js';
import styles from './EditorAiControl.module.css';
import type { EditorTarget } from './useEditorAi.js';

const props = defineProps<{
	getEditor: () => EditorTarget | null
}>();

const enabled = useSettings((state) => state.editorAiEnabled);
const { status, hint, openMenu } = useEditorAi(() => props.getEditor());
</script>
