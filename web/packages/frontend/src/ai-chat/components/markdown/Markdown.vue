<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MarkdownAstRenderer
	v-if="ast"
	:key="cacheKey"
	:className="className"
	:ast="ast"
	:loading="loading"
	:onUpdate="scrollToBottom"
	:onToAssistant="onToAssistant"
/>
</template>

<script lang="ts" setup>
import { computed, toRef } from 'vue';
import { toMdAst } from '../../services/markdown/parse.js';
import { useScrollToBottom } from '../messages/scrollContext.js';
import MarkdownAstRenderer from './MarkdownAstRenderer.js';
import { useThrottleMarkdownRender } from './useThrottleMarkdownRender.js';
import type { Source } from '../../services/chat/view.js';
import './markdown.css';
import './highlight.css';

const props = defineProps<{
	content: string
	loading: boolean
	cacheKey: string
	className?: string
	disableLink: boolean
	sources?: Source[]
	onToAssistant?: (message: string) => void
}>();

const scrollToBottom = useScrollToBottom();
const throttledMarkdown = useThrottleMarkdownRender(
	toRef(props, 'content'),
	toRef(props, 'loading'),
);
const ast = computed(() =>
	throttledMarkdown.value
		? toMdAst(throttledMarkdown.value, {
			sources: props.sources,
			disableLink: props.disableLink,
		})
		: null,
);
</script>
