<!--
SPDX-FileCopyrightText: misskey-go contributors
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="_gaps" @compositionstart="emit('compose', true)" @compositionend="emit('compose', false)" @change="emit('compose', false)">
	<label :class="$style.field">
		<span>{{ i18n.ts.title }}</span>
		<input v-model="title" :readonly="readonly" dir="auto"/>
	</label>
	<label :class="$style.field">
		<span>{{ i18n.ts._studio.summary }}</span>
		<textarea v-model="summary" :readonly="readonly" rows="2" dir="auto"></textarea>
	</label>
	<label :class="$style.field">
		<span>{{ i18n.ts._studio.body }}</span>
		<textarea v-model="body" :readonly="readonly" :class="$style.body" rows="17" dir="auto"></textarea>
	</label>
	<div :class="$style.count">{{ i18n.tsx._studio.characters({ count: [...buffer.body].length }) }}</div>
</div>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { i18n } from '@/i18n.js';
import type { Draft } from '@/studio/api.js';

const props = defineProps<{ buffer: Draft; readonly: boolean }>();
const emit = defineEmits<{
	(ev: 'edit', field: keyof Draft, value: string): void;
	(ev: 'compose', active: boolean): void;
}>();
const title = computed({ get: () => props.buffer.title, set: value => emit('edit', 'title', value) });
const summary = computed({ get: () => props.buffer.summary, set: value => emit('edit', 'summary', value) });
const body = computed({ get: () => props.buffer.body, set: value => emit('edit', 'body', value) });
</script>

<style module>
.field {
	display: grid;
	gap: 6px;
	font-size: .93em;
}
.field input, .field textarea {
	box-sizing: border-box;
	width: 100%;
	min-width: 0;
	font: inherit;
	color: var(--MI_THEME-fg);
	background: var(--MI_THEME-panel);
	border: 1px solid var(--MI_THEME-divider);
	border-radius: 6px;
	padding: 10px 12px;
}
.field :is(input, textarea):focus-visible {
	outline: 2px solid var(--MI_THEME-accent);
	outline-offset: 1px;
}
.field textarea {
	resize: vertical;
	line-height: 1.55;
}
.field .body {
	font-size: 1.06em;
}
.count {
	text-align: end;
	font-size: .85em;
	opacity: .75;
}
</style>
