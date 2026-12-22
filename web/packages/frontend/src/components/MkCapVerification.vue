<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<button
	type="button" class="_button" :class="$style.root" :data-state="state"
	:disabled="state === 'checking' || state === 'verified'" @click="verify"
>
	<span :class="$style.mark" aria-hidden="true">
		<svg v-if="state === 'checking'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
			<circle cx="12" cy="12" r="10" opacity=".2"/>
			<circle cx="12" cy="12" r="10" pathLength="100" :stroke-dasharray="progress + ' 100'" transform="rotate(-90 12 12)"/>
		</svg>
		<i v-else-if="state === 'verified'" class="ti ti-circle-check-filled"></i>
		<i v-else-if="state !== 'idle'" class="ti ti-refresh"></i>
	</span>
	<span role="status" :class="$style.label">{{ i18n.ts._capVerification[state] }}</span>
	<span :class="$style.miu" aria-hidden="true"></span>
</button>
</template>

<script lang="ts" setup>
import { onBeforeUnmount, ref } from 'vue';
import wasmUrl from '@cap.js/wasm/browser/cap_wasm_bg.wasm?url';
import hashwxUrl from '@cap.js/wasm/browser/hashwx.wasm?url';
import pakoUrl from 'pako/dist/pako_inflate.min.js?url';
import type Cap from 'cap-widget';
import { i18n } from '@/i18n.js';

const props = defineProps<{ endpoint: string | null }>();
const emit = defineEmits<{ (ev: 'update:modelValue', token?: string): void }>();
const state = ref<keyof typeof i18n.ts._capVerification>('idle');
const progress = ref(0);
let solver: Cap | undefined;
let attempt = 0;

function reset() {
	attempt++;
	solver?.widget.remove();
	solver = undefined;
	state.value = 'idle';
	emit('update:modelValue');
}

async function verify() {
	reset();
	const current = attempt;
	state.value = 'checking';
	progress.value = 0;
	try {
		if (!props.endpoint) throw new Error('Missing Cap endpoint');
		// Override all three CDN defaults before loading the headless client.
		window.CAP_CUSTOM_WASM_URL = wasmUrl;
		window.CAP_CUSTOM_HASHWX_URL = hashwxUrl;
		window.CAP_PAKO_URL = pakoUrl;
		await import('cap-widget');
		if (current !== attempt) return;
		solver = new window.Cap({ apiEndpoint: props.endpoint });
		solver.addEventListener('progress', event => {
			if (current === attempt) progress.value = Math.round(event.detail.progress);
		});
		solver.addEventListener('reset', () => {
			if (current !== attempt || state.value !== 'verified') return;
			reset();
			state.value = 'expired';
		});
		const result = await solver.solve();
		if (current !== attempt) return;
		if (!result.success || !result.token) throw new Error('Cap verification failed');
		state.value = 'verified';
		emit('update:modelValue', result.token);
	} catch {
		if (current !== attempt) return;
		reset();
		state.value = 'failed';
	}
}

onBeforeUnmount(reset);
defineExpose({ reset });
</script>

<style module>
.root {
	display: grid;
	grid-template-columns: 24px minmax(0, 1fr) 38px;
	align-items: center;
	column-gap: 12px;
	box-sizing: border-box;
	width: min(var(--captcha-width, 260px), 100%);
	min-height: 58px;
	padding: 9px 10px 9px 14px;
	border: 1px solid var(--MI_THEME-divider);
	border-radius: 10px;
	background: var(--MI_THEME-panel);
	color: var(--MI_THEME-fg);

	&:enabled:hover, &:focus-visible {
		border-color: var(--MI_THEME-accent);
	}

	&[data-state="idle"] .mark {
		border: 2px solid color-mix(in srgb, currentColor 48%, transparent);
		border-radius: 6px;
	}

	&[data-state="verified"] .mark { color: var(--MI_THEME-success); }
	&[data-state="failed"] .mark { color: var(--MI_THEME-error); }
	&[data-state="verified"] .miu { background-position: right top; }
	&[data-state="failed"] .miu { background-position: left bottom; }
	&[data-state="expired"] .miu { background-position: right bottom; }
}

.mark {
	display: grid;
	place-items: center;
	box-sizing: border-box;
	width: 24px;
	height: 24px;
	font-size: 24px;
	line-height: 1;
	color: var(--MI_THEME-accent);

	& > svg, & > i {
		display: block;
		line-height: 1;
	}

	& > i {
		transform: translateY(-2px);
	}
}

.label {
	display: flex;
	align-items: center;
	min-width: 0;
	min-height: 24px;
	text-align: start;
	font-size: .875em;
	line-height: 24px;
	overflow-wrap: anywhere;
	transform: translateY(2px);
}

.miu {
	display: block;
	width: 38px;
	height: 38px;
	background: url('/client-assets/miuno/miu-cap.webp') left top / 200% 200% no-repeat;
}
</style>
