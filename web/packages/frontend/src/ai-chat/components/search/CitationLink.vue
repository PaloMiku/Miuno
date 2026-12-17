<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<HoverCard>
	<span class="ds-markdown-cite" role="link" @click="open">{{ source.index }}</span>
	<template #content>
		<SourceCard :source="source"/>
	</template>
</HoverCard>
</template>

<script lang="ts" setup>
import HoverCard from './HoverCard.vue';
import SourceCard from './SourceCard.vue';
import type { Source } from '../../services/chat/view.js';

const props = defineProps<{ source: Source }>();

const open = (event: MouseEvent) => {
	event.preventDefault();
	event.stopPropagation();
	window.open(props.source.url, '_blank', 'noopener,noreferrer');
};
</script>
