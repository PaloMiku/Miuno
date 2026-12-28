<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithAnimBg>
	<div :class="$style.formContainer">
		<div :class="$style.form">
			<MkLoading v-if="loading"/>
			<div v-else-if="error" :class="$style.error">
				<i class="ti ti-alert-triangle"></i>
				<p>{{ errorMessage ?? i18n.ts.somethingHappened }}</p>
			</div>
			<MkAuthConfirm
				v-else
				ref="authRoot"
				:name="name"
				:icon="icon"
				:permissions="permissions"
				:waitOnDeny="waitOnDeny"
				@accept="onAccept"
				@deny="onDeny"
			>
				<template v-if="redirectUri" #consentAdditionalInfo>
					<div class="_gaps_s" :class="$style.redirectRoot">
						<div>{{ i18n.ts._auth.byClickingYouWillBeRedirectedToThisUrl }}</div>
						<div class="_monospace" :class="$style.redirectUrl">{{ redirectUri }}</div>
					</div>
				</template>
			</MkAuthConfirm>
		</div>
	</div>
</PageWithAnimBg>
</template>

<script lang="ts" setup>
import { useTemplateRef } from 'vue';
import * as Misskey from 'misskey-js';
import MkAuthConfirm from '@/components/MkAuthConfirm.vue';
import { i18n } from '@/i18n.js';

defineProps<{
	name?: string;
	icon?: string;
	permissions?: (typeof Misskey.permissions[number])[];
	redirectUri?: string;
	loading?: boolean;
	error?: boolean;
	errorMessage?: string;
	waitOnDeny?: boolean;
}>();

const emit = defineEmits<{
	(ev: 'accept', token: string): void;
	(ev: 'deny', token: string): void;
}>();

const authRoot = useTemplateRef('authRoot');

function onAccept(token: string) {
	emit('accept', token);
}

function onDeny(token: string) {
	emit('deny', token);
}

function showUI(state: 'success' | 'denied' | 'failed') {
	authRoot.value?.showUI(state);
}

defineExpose({
	showUI,
});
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
	max-width: 500px;
	width: calc(100vw - 64px);
	height: min(65svh, calc(100svh - calc(env(safe-area-inset-bottom, 0px) + 64px)));
	overflow-y: scroll;
}

.error {
	display: grid;
	place-items: center;
	gap: 12px;
	padding: 32px;
	text-align: center;
	color: var(--MI_THEME-fg);
}

.error i {
	font-size: 2.5em;
	color: var(--MI_THEME-warn);
}

.redirectRoot {
	padding: 16px;
	border-radius: var(--MI-radius);
	background-color: var(--MI_THEME-bg);
}

.redirectUrl {
	font-size: 90%;
	padding: 12px;
	border-radius: var(--MI-radius);
	background-color: var(--MI_THEME-panel);
	overflow-x: scroll;
	white-space: nowrap;
}
</style>
