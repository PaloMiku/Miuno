<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="$style.root">
	<form :class="$style.bar" @submit.prevent="open">
		<input
			ref="inputEl"
			v-model="input"
			:class="$style.input"
			type="text"
			inputmode="url"
			autocomplete="off"
			autocapitalize="off"
			spellcheck="false"
			:placeholder="i18n.ts.browserUrlPlaceholder"
			:aria-label="i18n.ts.browserUrlPlaceholder"
		>
		<button v-tooltip="i18n.ts.open" type="submit" class="_button" :class="$style.button" :aria-label="i18n.ts.open">
			<i class="ti ti-arrow-right"></i>
		</button>
		<button v-tooltip="i18n.ts.reload" type="button" class="_button" :class="$style.button" :disabled="currentUrl == null" :aria-label="i18n.ts.reload" @click="reload">
			<i class="ti ti-refresh"></i>
		</button>
		<button v-tooltip="i18n.ts.openInWindow" type="button" class="_button" :class="$style.button" :disabled="currentUrl == null" :aria-label="i18n.ts.openInWindow" @click="openExternal">
			<i class="ti ti-external-link"></i>
		</button>
	</form>

	<div v-if="currentUrl == null" :class="$style.start">
		<i class="ti ti-world" :class="$style.startIcon"></i>
		<div :class="$style.startTitle">{{ i18n.ts.browser }}</div>
		<div :class="$style.startHint">{{ i18n.ts.browserHint }}</div>
	</div>
	<iframe
		v-else
		:key="frameKey"
		:src="currentUrl"
		:title="i18n.ts.browser"
		:class="$style.frame"
		referrerpolicy="no-referrer"
		allowfullscreen
	></iframe>
</div>
</template>

<script lang="ts" setup>
import { ref, useTemplateRef } from 'vue';
import { i18n } from '@/i18n.js';

const props = defineProps<{
	url: string | null;
}>();

const emit = defineEmits<{
	(ev: 'update:url', value: string): void;
}>();

const inputEl = useTemplateRef<HTMLInputElement>('inputEl');

function normalizeUrl(value: string): string | null {
	const trimmed = value.trim();
	if (trimmed === '') return null;

	if (trimmed.startsWith('/')) {
		try {
			return new URL(trimmed, window.location.origin).toString();
		} catch {
			return null;
		}
	}

	try {
		const url = new URL(trimmed);
		if (url.protocol === 'http:' || url.protocol === 'https:') return url.toString();
		return null;
	} catch {
		// Try as a scheme-less address below.
	}

	try {
		const url = new URL(`https://${trimmed}`);
		if (url.protocol === 'https:' && url.hostname.includes('.')) return url.toString();
	} catch {
		// Not a URL.
	}

	return null;
}

const initial = props.url == null ? null : normalizeUrl(props.url);
const input = ref(initial ?? '');
const currentUrl = ref<string | null>(initial);
const frameKey = ref(0);

function open(): void {
	const url = normalizeUrl(input.value);
	if (url == null) {
		inputEl.value?.focus();
		return;
	}

	currentUrl.value = url;
	input.value = url;
	frameKey.value++;
	emit('update:url', url);
}

function reload(): void {
	if (currentUrl.value != null) frameKey.value++;
}

function openExternal(): void {
	if (currentUrl.value != null) {
		window.open(currentUrl.value, '_blank', 'noopener,noreferrer');
	}
}
</script>

<style lang="scss" module>
.root {
	display: flex;
	flex: 1;
	flex-direction: column;
	gap: 8px;
	min-height: 0;
}

.bar {
	display: flex;
	flex-shrink: 0;
	gap: 4px;
}

.input {
	flex: 1;
	min-width: 0;
	height: 32px;
	padding: 0 10px;
	border: solid 0.5px var(--MI_THEME-divider);
	border-radius: var(--MI-radiusControl);
	background: var(--MI_THEME-panel);
	color: var(--MI_THEME-fg);
	font: inherit;
	font-size: 0.9em;
	outline: none;

	&:focus {
		border-color: var(--MI_THEME-accent);
		box-shadow: 0 0 0 2px var(--MI_THEME-focus);
	}

	&::placeholder {
		color: color-mix(in srgb, var(--MI_THEME-fg) 45%, transparent);
	}
}

.button {
	display: flex;
	flex-shrink: 0;
	align-items: center;
	justify-content: center;
	width: 32px;
	height: 32px;
	border-radius: var(--MI-radiusControl);
	color: color-mix(in srgb, var(--MI_THEME-fg) 60%, transparent);

	&:hover:not(:disabled) {
		background: var(--MI_THEME-panelHighlight);
		color: var(--MI_THEME-fg);
	}

	&:disabled {
		opacity: 0.4;
		cursor: default;
	}
}

.start {
	display: flex;
	flex: 1;
	flex-direction: column;
	align-items: center;
	justify-content: center;
	gap: 8px;
	min-height: 0;
	text-align: center;
}

.startIcon {
	font-size: 40px;
	opacity: 0.35;
}

.startTitle {
	font-weight: 600;
}

.startHint {
	max-width: 280px;
	font-size: 0.85em;
	opacity: 0.55;
	line-height: 1.5;
}

.frame {
	flex: 1;
	width: 100%;
	min-height: 0;
	border: solid 0.5px var(--MI_THEME-divider);
	border-radius: 10px;
	background: var(--MI_THEME-panel);
}
</style>
