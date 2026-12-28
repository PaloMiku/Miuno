<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkAuthConsent
	ref="authRoot"
	:name="name"
	:icon="icon || undefined"
	:permissions="_permissions"
	@accept="onAccept"
	@deny="onDeny"
/>
</template>

<script lang="ts" setup>
import { computed, useTemplateRef } from 'vue';
import * as Misskey from 'misskey-js';
import MkAuthConsent from '@/components/MkAuthConsent.vue';
import { misskeyApi } from '@/utility/misskey-api.js';
import { definePage } from '@/page.js';

const props = defineProps<{
	session: string;
	callback?: string;
	name?: string;
	icon?: string;
	permission?: string; // コンマ区切り
}>();

const _permissions = computed(() => {
	return (props.permission ? props.permission.split(',').filter((p): p is typeof Misskey.permissions[number] => (Misskey.permissions as readonly string[]).includes(p)) : []);
});

const authRoot = useTemplateRef('authRoot');

async function onAccept(token: string) {
	await misskeyApi('miauth/gen-token', {
		session: props.session,
		name: props.name,
		iconUrl: props.icon,
		permission: _permissions.value,
	}, token).then(() => {
		if (props.callback && props.callback !== '') {
			const cbUrl = new URL(props.callback);
			if (['javascript:', 'file:', 'data:', 'mailto:', 'tel:', 'vbscript:'].includes(cbUrl.protocol)) throw new Error('invalid url');
			cbUrl.searchParams.set('session', props.session);
			window.location.href = cbUrl.toString();
		} else {
			authRoot.value?.showUI('success');
		}
	}).catch(() => {
		authRoot.value?.showUI('failed');
	});
}

function onDeny() {
	authRoot.value?.showUI('denied');
}

definePage(() => ({
	title: 'MiAuth',
	icon: 'ti ti-apps',
}));
</script>
