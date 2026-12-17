<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<a :href="url" :title="node.title ?? ''" target="_blank" rel="noreferrer">{{ url }}</a>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import type { Image } from 'mdast';

const sanitizeUrl = (url: string) => {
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

const props = defineProps<{ node: Image }>();
const url = computed(() => sanitizeUrl(props.node.url));
</script>
