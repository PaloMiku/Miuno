<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div>
	<span v-if="!available">Loading<MkEllipsis/></span>
	<div v-if="props.provider == 'mcaptcha'">
		<iframe
			v-if="mCaptchaIframeUrl != null"
			ref="mCaptchaIframe"
			:src="mCaptchaIframeUrl"
			style="border: none; max-width: 320px; width: 100%; height: 100%; max-height: 80px;"
		></iframe>
	</div>
	<component
		:is="'cap-widget'"
		v-else-if="available && props.provider === 'cap' && capApiEndpoint != null"
		ref="capWidgetEl"
		:data-cap-api-endpoint="capApiEndpoint"
		@solve="onCapSolve"
		@reset="callback(undefined)"
		@error="callback(undefined)"
	></component>
	<div v-else-if="props.provider !== 'cap'" ref="captchaEl"></div>
</div>
</template>

<script lang="ts" setup>
import { ref, useTemplateRef, computed, onMounted, onBeforeUnmount, watch, onUnmounted } from 'vue';
import type Reciever_typeReferenceOnly from '@mcaptcha/core-glue';
import { store } from '@/store.js';

// APIs provided by Captcha services
// see: https://docs.hcaptcha.com/configuration/#javascript-api
// see: https://developers.google.com/recaptcha/docs/display?hl=ja
// see: https://developers.cloudflare.com/turnstile/get-started/client-side-rendering/#explicitly-render-the-turnstile-widget
export type Captcha = {
	render(container: string | Node, options: {
		readonly [_ in 'sitekey' | 'theme' | 'type' | 'size' | 'tabindex' | 'callback' | 'expired' | 'expired-callback' | 'error-callback' | 'endpoint']?: unknown;
	}): string;
	remove(id: string): void;
	execute(id: string): void;
	reset(id?: string): void;
	getResponse(id: string): string;
};

export type CaptchaProvider = 'hcaptcha' | 'recaptcha' | 'turnstile' | 'mcaptcha' | 'cap';

type CaptchaContainer = {
	readonly [_ in CaptchaProvider]?: Captcha;
};

declare global {
	// Window を拡張してるため、空ではない
	// eslint-disable-next-line @typescript-eslint/no-empty-object-type
	interface Window extends CaptchaContainer { }
}

const props = defineProps<{
	provider: CaptchaProvider;
	sitekey: string | null; // null will show error on request
	secretKey?: string | null;
	instanceUrl?: string | null;
	modelValue?: string | null;
}>();

const emit = defineEmits<{
	(ev: 'update:modelValue', v: string | null): void;
}>();

const available = ref(false);

const captchaEl = useTemplateRef('captchaEl');
const captchaWidgetId = ref<string | undefined>(undefined);

let mCaptchaReciever: Reciever_typeReferenceOnly | null = null;
const mCaptchaIframe = useTemplateRef('mCaptchaIframe');
const mCaptchaRemoveState = ref(false);
const mCaptchaIframeUrl = computed(() => {
	if (props.provider === 'mcaptcha' && !mCaptchaRemoveState.value && props.instanceUrl && props.sitekey) {
		const url = new URL('/widget', props.instanceUrl);
		url.searchParams.set('sitekey', props.sitekey);
		return url.toString();
	}
	return null;
});

const capWidgetEl = useTemplateRef<HTMLElement & { reset?: () => void }>('capWidgetEl');
const capApiEndpoint = computed(() => {
	if (props.provider !== 'cap' || !props.instanceUrl || !props.sitekey) return null;
	try {
		const url = new URL(props.instanceUrl);
		url.pathname = url.pathname.replace(/\/+$/, '') + '/' + encodeURIComponent(props.sitekey) + '/';
		url.search = '';
		url.hash = '';
		return url.toString();
	} catch {
		return null;
	}
});

const variable = computed(() => {
	switch (props.provider) {
		case 'hcaptcha': return 'hcaptcha';
		case 'recaptcha': return 'grecaptcha';
		case 'turnstile': return 'turnstile';
		case 'mcaptcha': return 'mcaptcha';
		case 'cap': return null;
	}
});

function isLoaded() {
	if (props.provider === 'cap') return customElements.get('cap-widget') != null;
	const name = variable.value;
	return name != null && !!(window as any)[name];
}

const loaded = isLoaded();

const src = computed(() => {
	switch (props.provider) {
		case 'hcaptcha': return 'https://js.hcaptcha.com/1/api.js?render=explicit&recaptchacompat=off';
		case 'recaptcha': return 'https://www.recaptcha.net/recaptcha/api.js?render=explicit';
		case 'turnstile': return 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
		case 'mcaptcha': return null;
		case 'cap': return 'https://cdn.jsdelivr.net/npm/cap-widget@0.1.68';
	}
});

const scriptId = computed(() => `script-${props.provider}`);

const captcha = computed<Captcha>(() => {
	const name = variable.value;
	return (name != null ? (window as any)[name] : undefined) ?? {} as unknown as Captcha;
});

watch(() => [props.instanceUrl, props.sitekey, props.secretKey], async () => {
	// 変更があったときはリフレッシュと再レンダリングをしておかないと、変更後の値で再検証が出来ない
	if (available.value) {
		callback(undefined);
		clearWidget();
		await requestRender();
	}
});

if (loaded || props.provider === 'mcaptcha') {
	available.value = true;
} else if (src.value !== null) {
	(window.document.getElementById(scriptId.value) ?? window.document.head.appendChild(Object.assign(window.document.createElement('script'), {
		async: true,
		id: scriptId.value,
		src: src.value,
	})))
		.addEventListener('load', () => available.value = true);
}

function reset() {
	if (captcha.value.reset && captchaWidgetId.value !== undefined) {
		try {
			captcha.value.reset(captchaWidgetId.value);
		} catch (error: unknown) {
			// ignore
			if (_DEV_) console.warn(error);
		}
	}

	if (props.provider === 'cap') {
		callback(undefined);
		try {
			capWidgetEl.value?.reset?.();
		} catch (error: unknown) {
			// ignore
			if (_DEV_) console.warn(error);
		}
	}

	if (mCaptchaReciever != null) {
		mCaptchaReciever.destroy();
		mCaptchaReciever = null;
	}
}

function remove() {
	if (captcha.value.remove && captchaWidgetId.value) {
		try {
			if (_DEV_) console.log('remove', props.provider, captchaWidgetId.value);
			captcha.value.remove(captchaWidgetId.value);
		} catch (error: unknown) {
			// ignore
			if (_DEV_) console.warn(error);
		}
	}

	if (props.provider === 'mcaptcha') {
		mCaptchaRemoveState.value = true;
	}
}

async function requestRender() {
	if (props.provider === 'cap') return;

	if (captcha.value.render && captchaEl.value instanceof Element && props.sitekey) {
		// reCAPTCHAのレンダリング重複判定を回避するため、captchaEl配下に仮のdivを用意する.
		// （同じdivに対して複数回renderを呼び出すとreCAPTCHAはエラーを返すので）
		const elem = window.document.createElement('div');
		captchaEl.value.appendChild(elem);

		captchaWidgetId.value = captcha.value.render(elem, {
			sitekey: props.sitekey,
			theme: store.s.darkMode ? 'dark' : 'light',
			callback: callback,
			'expired-callback': () => callback(undefined),
			'error-callback': () => callback(undefined),
		});
	} else if (props.provider === 'mcaptcha' && props.instanceUrl && props.sitekey) {
		const { default: Reciever } = await import('@mcaptcha/core-glue');
		mCaptchaReciever = new Reciever({
			siteKey: {
				key: props.sitekey,
				instanceUrl: new URL(props.instanceUrl),
			},
		}, (token: string) => {
			callback(token);
		});
		mCaptchaReciever.listen();
		mCaptchaRemoveState.value = false;
	} else {
		window.setTimeout(requestRender, 50);
	}
}

function clearWidget() {
	reset();
	remove();

	if (captchaEl.value) {
		// レンダリング先のコンテナの中身を掃除し、フォームが増殖するのを抑止
		captchaEl.value.innerHTML = '';
	}
}

function callback(response?: string) {
	emit('update:modelValue', typeof response === 'string' ? response : null);
}

function onReceivedMessage(message: MessageEvent) {
	if (message.data.token) {
		if (props.instanceUrl && new URL(message.origin).host === new URL(props.instanceUrl).host) {
			callback(message.data.token);
		}
	}
}

function onCapSolve(event: Event) {
	const detail = (event as CustomEvent<{ token?: unknown }>).detail;
	callback(typeof detail?.token === 'string' ? detail.token : undefined);
}

onMounted(() => {
	if (available.value) {
		window.addEventListener('message', onReceivedMessage);
		requestRender();
	} else {
		watch(available, requestRender);
	}
});

onUnmounted(() => {
	window.removeEventListener('message', onReceivedMessage);
});

onBeforeUnmount(() => {
	clearWidget();
});

defineExpose({
	reset,
});

</script>
