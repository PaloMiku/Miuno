<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="$style.root">
	<MkResult type="notFound" :text="i18n.ts.notFoundDescription">
		<div :class="$style.actions">
			<MkButton primary rounded type="routerLink" to="/">
				<span :class="$style.label"><i class="ti ti-home"></i><span>{{ i18n.ts.home }}</span></span>
			</MkButton>
		</div>
	</MkResult>
</div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import MkButton from '@/components/MkButton.vue';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { pleaseLogin } from '@/utility/please-login.js';

const props = defineProps<{
	showLoginPopup?: boolean;
}>();

if (props.showLoginPopup) {
	pleaseLogin({ path: '/' });
}

const headerActions = computed(() => []);

const headerTabs = computed(() => []);

definePage(() => ({
	title: i18n.ts.notFound,
	icon: 'ti ti-alert-triangle',
}));
</script>

<style lang="scss" module>
.root {
	display: grid;
	place-items: center;
	min-height: 100cqh;
	padding: clamp(16px, 4vw, 32px);
	box-sizing: border-box;
}

.actions {
	margin-top: 4px;
}

.label {
	display: inline-flex;
	align-items: center;
	gap: 6px;
}
</style>
