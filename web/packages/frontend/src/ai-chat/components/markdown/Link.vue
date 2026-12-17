<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<template v-if="node.url.startsWith('#') || node.url.startsWith('mailto:')"><slot></slot></template>
<a v-else :href="href" :title="node.title || undefined" target="_blank" rel="noreferrer">
	<slot></slot>
</a>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import type { Link as LinkNode } from 'mdast';

const sanitizeUrl = (url: string) => {
	// 如果URL没有协议，添加默认的https协议
	if (url && !url.match(/^[a-zA-Z]+:\/\//) && !url.startsWith('mailto:')) {
		url = `https://${url}`;
	}

	try {
		const parsedUrl = new URL(url);
		if (['http:', 'https:', 'mailto:'].includes(parsedUrl.protocol)) {
			return parsedUrl.toString();
		}
		return undefined;
	} catch {
		return undefined;
	}
};

const props = defineProps<{ node: LinkNode }>();
const href = computed(() => sanitizeUrl(props.node.url));
</script>
