<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="$style.root" role="dialog" aria-modal="true" :aria-label="i18n.ts._captchaGate.title">
	<div :class="$style.card">
		<h1 :class="$style.title">{{ i18n.ts._captchaGate.title }}</h1>
		<p :class="$style.description">{{ i18n.ts._captchaGate.description }}</p>

		<div :class="$style.captcha">
			<MkCaptcha v-if="instance.enableHcaptcha" ref="hcaptcha" v-model="hCaptchaResponse" provider="hcaptcha" :sitekey="instance.hcaptchaSiteKey"/>
			<MkCaptcha v-if="instance.enableMcaptcha" ref="mcaptcha" v-model="mCaptchaResponse" provider="mcaptcha" :sitekey="instance.mcaptchaSiteKey" :instanceUrl="instance.mcaptchaInstanceUrl"/>
			<MkCaptcha v-if="instance.enableRecaptcha" ref="recaptcha" v-model="reCaptchaResponse" provider="recaptcha" :sitekey="instance.recaptchaSiteKey"/>
			<MkCaptcha v-if="instance.enableTurnstile" ref="turnstile" v-model="turnstileResponse" provider="turnstile" :sitekey="instance.turnstileSiteKey"/>
			<MkCaptcha v-if="instance.enableCap" ref="cap" v-model="capResponse" provider="cap" :sitekey="instance.capSiteKey" :instanceUrl="instance.capInstanceUrl"/>
		</div>

		<p v-if="verifying && !verified" :class="$style.status" role="status">{{ i18n.ts._captchaGate.verifying }}</p>
		<p v-else-if="failed" :class="$style.failed" role="alert">{{ i18n.ts._captchaGate.failed }}</p>
	</div>
</div>
</template>

<script lang="ts" setup>
import { ref, computed, useTemplateRef, watch } from 'vue';
import { instance } from '@/instance.js';
import { i18n } from '@/i18n.js';
import MkCaptcha from '@/components/MkCaptcha.vue';

const emit = defineEmits<{
	(ev: 'verified'): void;
}>();

const hCaptcha = useTemplateRef('hcaptcha');
const mcaptcha = useTemplateRef('mcaptcha');
const recaptcha = useTemplateRef('recaptcha');
const turnstile = useTemplateRef('turnstile');
const cap = useTemplateRef('cap');

const hCaptchaResponse = ref<string | null>(null);
const mCaptchaResponse = ref<string | null>(null);
const reCaptchaResponse = ref<string | null>(null);
const turnstileResponse = ref<string | null>(null);
const capResponse = ref<string | null>(null);

const verifying = ref(false);
const verified = ref(false);
const failed = ref(false);

const hasProvider = computed((): boolean => {
	return !!(instance.enableHcaptcha || instance.enableMcaptcha || instance.enableRecaptcha || instance.enableTurnstile || instance.enableCap);
});

const captchaReady = computed((): boolean => {
	return !(
		(instance.enableHcaptcha && !hCaptchaResponse.value) ||
		(instance.enableMcaptcha && !mCaptchaResponse.value) ||
		(instance.enableRecaptcha && !reCaptchaResponse.value) ||
		(instance.enableTurnstile && !turnstileResponse.value) ||
		(instance.enableCap && !capResponse.value)
	);
});

watch(captchaReady, (ready) => {
	if (ready && hasProvider.value && !verifying.value) void submit();
});

function reset() {
	hCaptcha.value?.reset();
	mcaptcha.value?.reset();
	recaptcha.value?.reset();
	turnstile.value?.reset();
	cap.value?.reset();
	hCaptchaResponse.value = null;
	mCaptchaResponse.value = null;
	reCaptchaResponse.value = null;
	turnstileResponse.value = null;
	capResponse.value = null;
}

async function submit() {
	if (verifying.value || !captchaReady.value) return;
	verifying.value = true;
	failed.value = false;
	try {
		const res = await window.fetch('/captcha-gate/verify', {
			method: 'POST',
			credentials: 'same-origin',
			cache: 'no-store',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({
				'hcaptcha-response': hCaptchaResponse.value,
				'm-captcha-response': mCaptchaResponse.value,
				'g-recaptcha-response': reCaptchaResponse.value,
				'turnstile-response': turnstileResponse.value,
				'cap-response': capResponse.value,
			}),
		});
		const data = await res.json().catch(() => null) as { ok?: boolean } | null;
		if (!res.ok || data?.ok !== true) throw new Error('captcha gate failed');
		verified.value = true;
		await new Promise(resolve => window.setTimeout(resolve, 1200));
		emit('verified');
	} catch {
		failed.value = true;
		reset();
	} finally {
		verifying.value = false;
	}
}
</script>

<style module>
.root {
	position: absolute;
	top: 50%;
	left: 50%;
	z-index: 1;
	display: flex;
	justify-content: center;
	width: min(280px, calc(100vw - 48px));
	color: var(--MI_THEME-fg);
	transform: translate(-50%, 20px);
}

.card {
	width: 100%;
	text-align: center;
}

.title {
	margin: 0 0 6px;
	font-size: 1.15em;
	font-weight: 700;
	line-height: 1.3;
}

.description {
	margin: 0 0 16px;
	font-size: 0.875em;
	line-height: 1.5;
	opacity: 0.68;
}

.captcha {
	--captcha-width: 100%;
	display: flex;
	flex-direction: column;
	align-items: stretch;
	gap: 10px;
}

.status {
	margin: 12px 0 0;
	font-size: 0.875em;
	line-height: 1.4;
	opacity: 0.68;
}

.failed {
	margin: 12px 0 0;
	color: var(--MI_THEME-error, #e0245e);
	font-size: 0.85em;
	line-height: 1.4;
}
</style>
