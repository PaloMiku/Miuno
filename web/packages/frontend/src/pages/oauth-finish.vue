<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithAnimBg>
	<div :class="$style.formContainer">
		<div :class="[$style.form, '_panel']">
			<div :class="$style.banner" :data-state="state">
				<i v-if="state === 'loading'" class="ti ti-loader-2"></i>
				<i v-else-if="state === 'success' || state === 'bound'" class="ti ti-check"></i>
				<i v-else class="ti ti-alert-triangle"></i>
			</div>
			<div class="_gaps_m" :class="$style.body">
				<div :class="$style.title">{{ title }}</div>
				<div :class="$style.message">{{ message }}</div>
				<MkButton v-if="state !== 'loading' && state !== 'success'" primary rounded style="margin: 0 auto;" @click="back">
					{{ buttonLabel }}
				</MkButton>
			</div>
		</div>
	</div>
</PageWithAnimBg>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';
import MkButton from '@/components/MkButton.vue';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { login } from '@/accounts.js';

type State = 'loading' | 'success' | 'bound' | 'unbound' | 'error';

const params = new URLSearchParams(window.location.search);
const result = params.get('result');
const ticket = params.get('ticket');

const state = ref<State>('loading');
const reason = ref('');

const title = computed(() => {
	switch (state.value) {
		case 'loading': return i18n.ts._oauth.finishTitle;
		case 'success': return i18n.ts._oauth.success;
		case 'bound': return i18n.ts._oauth.bound;
		case 'unbound': return i18n.ts._oauth.unboundTitle;
		default: return i18n.ts._oauth.failed;
	}
});

const message = computed(() => {
	switch (state.value) {
		case 'loading': return i18n.ts._oauth.processing;
		case 'success': return i18n.ts._oauth.redirecting;
		case 'bound': return i18n.ts._oauth.boundDescription;
		case 'unbound': return i18n.ts._oauth.unbound;
		default: return reason.value ? `${i18n.ts._oauth.failedDescription} (${reason.value})` : i18n.ts._oauth.failedDescription;
	}
});

const buttonLabel = computed(() => {
	switch (state.value) {
		case 'bound': return i18n.ts._oauth.backToSettings;
		case 'unbound': return i18n.ts._oauth.backHome;
		default: return i18n.ts._oauth.backHome;
	}
});

function back(): void {
	if (state.value === 'bound') {
		window.location.href = '/settings/security';
	} else {
		window.location.href = '/';
	}
}

onMounted(async () => {
	if (result === 'ok' && ticket) {
		try {
			const response = await window.fetch('/oauth/ticket', {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ ticket }),
				credentials: 'same-origin',
				cache: 'no-store',
			});
			if (!response.ok) throw new Error(`ticket_${response.status}`);
			const body = await response.json() as { token?: string };
			if (!body.token) throw new Error('ticket_empty');
			state.value = 'success';
			await login(body.token, '/');
		} catch (err) {
			reason.value = err instanceof Error ? err.message : 'login';
			state.value = 'error';
		}
		return;
	}

	if (result === 'bound') {
		state.value = 'bound';
		return;
	}

	if (result === 'unbound') {
		state.value = 'unbound';
		return;
	}

	reason.value = params.get('reason') ?? (result === 'error' ? 'error' : 'invalid');
	state.value = 'error';
});

definePage(() => ({
	title: i18n.ts._oauth.finishTitle,
	icon: 'ti ti-key',
}));
</script>

<style lang="scss" module>
.formContainer {
	min-height: 100svh;
	padding: 32px 32px calc(env(safe-area-inset-bottom, 0px) + 32px) 32px;
	box-sizing: border-box;
	display: grid;
	place-content: center;
}

.form {
	position: relative;
	z-index: 10;
	border-radius: var(--MI-radius);
	background-color: var(--MI_THEME-panel);
	box-shadow: 0 8px 16px rgba(0, 0, 0, 0.1);
	overflow: clip;
	max-width: 420px;
	width: calc(100vw - 64px);
}

.banner {
	padding: 16px;
	text-align: center;
	font-size: 26px;
	background-color: var(--MI_THEME-accentedBg);
	color: var(--MI_THEME-accent);

	&[data-state="error"] {
		background-color: color-mix(in srgb, var(--MI_THEME-error), transparent 85%);
		color: var(--MI_THEME-error);
	}

	&[data-state="loading"] :global(.ti) {
		animation: spin 1s linear infinite;
	}
}

.body {
	padding: 24px 32px 32px;
	text-align: center;
}

.title {
	font-weight: bold;
	font-size: 1.1em;
}

.message {
	opacity: 0.75;
	font-size: 0.9em;
	word-break: break-word;
}

@keyframes spin {
	from { transform: rotate(0deg); }
	to { transform: rotate(360deg); }
}
</style>
