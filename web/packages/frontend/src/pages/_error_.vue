<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkLoading v-if="!loaded"/>
<Transition :name="prefer.s.animation ? '_transition_zoom' : ''" appear>
	<div v-show="loaded" :class="$style.root">
		<main :class="$style.content" role="alert">
			<img v-if="instance.serverErrorImageUrl" :src="instance.serverErrorImageUrl" alt="" draggable="false" :class="$style.img"/>
			<i v-else class="ti ti-cloud-off" aria-hidden="true" :class="$style.icon"></i>

			<h1 :class="$style.title">{{ heading }}</h1>
			<p :class="$style.description">{{ description }}</p>

			<div :class="$style.actions">
				<MkButton primary rounded @click="reload">
					<span :class="$style.actionLabel"><i class="ti ti-refresh"></i><span>{{ i18n.ts.reload }}</span></span>
				</MkButton>
				<MkButton rounded type="routerLink" to="/">
					<span :class="$style.actionLabel"><i class="ti ti-home"></i><span>{{ i18n.ts.home }}</span></span>
				</MkButton>
			</div>

			<details :class="$style.diagnostics">
				<summary>{{ i18n.ts.errorDetails }}</summary>
				<pre :class="$style.diagnosticText">{{ diagnosticText }}</pre>
				<MkButton small rounded @click="copyErrorInfo">{{ copied ? i18n.ts.copiedToClipboard : i18n.ts.copyErrorInfo }}</MkButton>
			</details>
		</main>
	</div>
</Transition>
</template>

<script lang="ts" setup>
import { ref, computed } from 'vue';
import * as Misskey from 'misskey-js';
import { version } from '@@/js/config.js';
import MkButton from '@/components/MkButton.vue';
import { misskeyApi } from '@/utility/misskey-api.js';
import { unisonReload } from '@/utility/unison-reload.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { miLocalStorage } from '@/local-storage.js';
import { prefer } from '@/preferences.js';
import { instance } from '@/instance.js';

const props = withDefaults(defineProps<{
	error?: Error;
}>(), {
});

const loaded = ref(false);
const serverIsDead = ref(false);
const meta = ref<Misskey.entities.MetaResponse | null>(null);
const copied = ref(false);

misskeyApi('meta', {
	detail: false,
}).then(res => {
	loaded.value = true;
	serverIsDead.value = false;
	meta.value = res;
	miLocalStorage.setItem('v', res.version);
}, () => {
	loaded.value = true;
	serverIsDead.value = true;
});

const versionMatches = computed(() => meta.value != null && version === meta.value.version);

const heading = computed(() => {
	if (!versionMatches.value && !serverIsDead.value) return i18n.ts.newVersionOfClientAvailable;
	return i18n.ts.pageLoadError;
});

const description = computed(() => {
	if (versionMatches.value) return i18n.ts.pageLoadErrorDescription;
	if (serverIsDead.value) return i18n.ts.serverIsDead;
	return i18n.ts.youShouldUpgradeClient;
});

const errorText = computed(() => {
	if (props.error == null) return null;
	if (props.error instanceof Error) {
		return props.error.stack ?? props.error.message;
	}
	try {
		return typeof props.error === 'string' ? props.error : JSON.stringify(props.error, null, 2);
	} catch {
		return String(props.error);
	}
});

const diagnosticText = computed(() => {
	const lines = [
		`Client version: v${version}`,
		`Server version: ${meta.value?.version ? `v${meta.value.version}` : 'unknown'}`,
	];
	if (errorText.value) lines.push('', `Error: ${errorText.value}`);
	return lines.join('\n');
});

function reload() {
	unisonReload();
}

async function copyErrorInfo() {
	const text = diagnosticText.value;
	try {
		await navigator.clipboard.writeText(text);
	} catch {
		const textarea = window.document.createElement('textarea');
		textarea.value = text;
		textarea.style.position = 'fixed';
		textarea.style.opacity = '0';
		window.document.body.appendChild(textarea);
		textarea.select();
		try {
			window.document.execCommand('copy');
		} catch {
			// ignore clipboard failures
		}
		textarea.remove();
	}
	copied.value = true;
	globalThis.setTimeout(() => {
		copied.value = false;
	}, 2000);
}

const headerActions = computed(() => []);

const headerTabs = computed(() => []);

definePage(() => ({
	title: i18n.ts.error,
	icon: 'ti ti-alert-triangle',
}));
</script>

<style lang="scss" module>
.root {
	display: grid;
	grid-template-columns: minmax(0, 1fr);
	place-items: center;
	min-height: 100cqh;
	padding: 32px 20px;
	box-sizing: border-box;
}

.content {
	width: min(100%, 460px);
	min-width: 0;
	text-align: center;
	overflow-wrap: anywhere;
}

.img {
	max-width: 100%;
	max-height: 160px;
	border-radius: 12px;
}

.icon {
	font-size: 3em;
	opacity: 0.55;
}

.title {
	margin: 18px 0 8px;
	font-size: 1.3em;
}

.description {
	margin: 0;
	opacity: 0.8;
	line-height: 1.7;
}

.actions {
	display: flex;
	flex-wrap: wrap;
	justify-content: center;
	gap: 10px;
	margin: 22px 0;
}

.actionLabel {
	display: inline-flex;
	align-items: center;
	gap: 6px;
}

.diagnostics {
	font-size: 0.9em;

	summary {
		cursor: pointer;
		opacity: 0.75;
	}

	button {
		margin: auto;
	}
}

.diagnosticText {
	max-height: 200px;
	padding: 12px;
	overflow: auto;
	background: var(--MI_THEME-panel);
	border-radius: 8px;
	text-align: left;
	white-space: pre-wrap;
	user-select: text;
}
</style>
