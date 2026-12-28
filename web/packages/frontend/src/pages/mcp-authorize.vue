<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkAuthConsent
	ref="authRoot"
	:name="request?.clientName"
	:permissions="permissions"
	:redirectUri="request?.redirectUri"
	:loading="request == null && !failed"
	:error="failed"
	:errorMessage="i18n.ts._mcp.authorizationExpired"
	:waitOnDeny="true"
	@accept="onAccept"
	@deny="onDeny"
/>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref, useTemplateRef } from 'vue';
import * as Misskey from 'misskey-js';
import MkAuthConsent from '@/components/MkAuthConsent.vue';
import { i18n } from '@/i18n.js';
import { miunoApi } from '@/utility/misskey-api.js';
import { definePage } from '@/page.js';

const props = defineProps<{
	id: string;
}>();

const request = ref<Awaited<ReturnType<typeof fetchRequest>>>();
const failed = ref(false);
const authRoot = useTemplateRef('authRoot');

const permissions = computed(() => {
	return (request.value?.permissions ?? []).filter((p): p is typeof Misskey.permissions[number] => (Misskey.permissions as readonly string[]).includes(p));
});

function fetchRequest() {
	return miunoApi('miuno/mcp/oauth/authorization', { id: props.id });
}

async function load() {
	try {
		request.value = await fetchRequest();
	} catch {
		failed.value = true;
	}
}

function redirect(url: string) {
	const target = new URL(url);
	if (['javascript:', 'file:', 'data:', 'mailto:', 'tel:', 'vbscript:'].includes(target.protocol)) {
		throw new Error('invalid url');
	}
	window.location.href = target.toString();
}

async function onAccept(token: string) {
	try {
		const { redirectUrl } = await miunoApi('miuno/mcp/oauth/approve', { id: props.id }, token);
		redirect(redirectUrl);
	} catch {
		authRoot.value?.showUI('failed');
	}
}

async function onDeny(token: string) {
	try {
		const { redirectUrl } = await miunoApi('miuno/mcp/oauth/deny', { id: props.id }, token);
		redirect(redirectUrl);
	} catch {
		authRoot.value?.showUI('failed');
	}
}

onMounted(load);

definePage(() => ({
	title: i18n.ts._mcp.title,
	icon: 'ti ti-plug-connected',
}));
</script>
