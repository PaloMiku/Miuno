<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="$style.wrapper">
	<div class="_gaps" :class="$style.root">
		<div class="_gaps_s">
			<div :class="$style.passkeyIcon">
				<i class="ti ti-fingerprint"></i>
			</div>
			<div :class="$style.passkeyDescription">{{ i18n.ts.useSecurityKey }}</div>
		</div>

		<div v-if="needCaptchaGate">
			<MkCaptcha v-if="instance.enableHcaptcha" ref="hcaptcha" v-model="hCaptchaResponse" provider="hcaptcha" :sitekey="instance.hcaptchaSiteKey"/>
			<MkCaptcha v-if="instance.enableMcaptcha" ref="mcaptcha" v-model="mCaptchaResponse" provider="mcaptcha" :sitekey="instance.mcaptchaSiteKey" :instanceUrl="instance.mcaptchaInstanceUrl"/>
			<MkCaptcha v-if="instance.enableRecaptcha" ref="recaptcha" v-model="reCaptchaResponse" provider="recaptcha" :sitekey="instance.recaptchaSiteKey"/>
			<MkCaptcha v-if="instance.enableTurnstile" ref="turnstile" v-model="turnstileResponse" provider="turnstile" :sitekey="instance.turnstileSiteKey"/>
			<MkCaptcha v-if="instance.enableCap" ref="cap" v-model="capResponse" provider="cap" :sitekey="instance.capSiteKey" :instanceUrl="instance.capInstanceUrl"/>
		</div>

		<MkButton large primary rounded :disabled="queryingKey || (needCaptchaGate && captchaFailed)" style="margin: 0 auto;" @click="queryKey">{{ i18n.ts.retry }}</MkButton>

		<MkButton v-if="isPerformingPasswordlessLogin !== true" transparent rounded :disabled="queryingKey" style="margin: 0 auto;" @click="emit('useTotp')">{{ i18n.ts.useTotp }}</MkButton>
	</div>
</div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, useTemplateRef } from 'vue';
import { startAuthentication } from '@simplewebauthn/browser';

import { i18n } from '@/i18n.js';
import { instance } from '@/instance.js';

import MkButton from '@/components/MkButton.vue';
import MkCaptcha from '@/components/MkCaptcha.vue';
import type { CaptchaResponses } from '@/components/MkSignin.password.vue';

import type { PublicKeyCredentialRequestOptionsJSON, AuthenticationResponseJSON } from '@simplewebauthn/browser';

const props = defineProps<{
	credentialRequest: PublicKeyCredentialRequestOptionsJSON;
	isPerformingPasswordlessLogin?: boolean;
	needCaptcha?: boolean;
}>();

const emit = defineEmits<{
	(ev: 'done', credential: AuthenticationResponseJSON, captcha?: CaptchaResponses): void;
	(ev: 'useTotp'): void;
}>();

const queryingKey = ref(true);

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

const needCaptchaGate = computed(() => props.needCaptcha === true && props.isPerformingPasswordlessLogin !== true);

const captchaFailed = computed((): boolean => {
	return (
		(instance.enableHcaptcha && !hCaptchaResponse.value) ||
		(instance.enableMcaptcha && !mCaptchaResponse.value) ||
		(instance.enableRecaptcha && !reCaptchaResponse.value) ||
		(instance.enableTurnstile && !turnstileResponse.value) ||
		(instance.enableCap && !capResponse.value)
	);
});

function resetCaptcha() {
	hCaptcha.value?.reset();
	mcaptcha.value?.reset();
	recaptcha.value?.reset();
	turnstile.value?.reset();
	cap.value?.reset();
}

defineExpose({
	resetCaptcha,
});

async function queryKey() {
	queryingKey.value = true;
	await startAuthentication({ optionsJSON: props.credentialRequest })
		.catch(() => {
			return Promise.reject(null);
		})
		.then((credential) => {
			emit('done', credential, needCaptchaGate.value ? {
				hCaptchaResponse: hCaptchaResponse.value,
				mCaptchaResponse: mCaptchaResponse.value,
				reCaptchaResponse: reCaptchaResponse.value,
				turnstileResponse: turnstileResponse.value,
				capResponse: capResponse.value,
			} : undefined);
		})
		.finally(() => {
			queryingKey.value = false;
		});
}

onMounted(() => {
	if (!needCaptchaGate.value) queryKey();
});
</script>

<style lang="scss" module>
.wrapper {
	display: flex;
	align-items: center;
	width: 100%;
	min-height: 336px;

	> .root {
		width: 100%;
	}
}

.passkeyIcon {
	margin: 0 auto;
	background-color: var(--MI_THEME-accentedBg);
	color: var(--MI_THEME-accent);
	text-align: center;
	height: 64px;
	width: 64px;
	font-size: 24px;
	line-height: 64px;
	border-radius: 50%;
}

.passkeyDescription {
	text-align: center;
	font-size: 1.1em;
}
</style>
