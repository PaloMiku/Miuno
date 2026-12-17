<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<template v-if="renderMode === 'fallback'">
	<p v-if="!inline" class="ds-markdown-paragraph">{{ html }}</p>
	<template v-else>{{ html }}</template>
</template>
<span v-else-if="!inline" class="katex-display ds-markdown-math">
	<span class="katex" v-html="html"></span>
</span>
<span v-else class="katex" v-html="html"></span>
</template>

<script lang="ts" setup>
import { onMounted, ref, watch } from 'vue';
import { ensureKatex } from '../../services/markdown/katex.js';
import type { Katex } from '../../services/markdown/katex.js';

/** renderToString 外层包裹的标签，组件自己渲染外层，这里切掉 */
const KATEX_WRAPPER = {
	inline: ['<span class="katex">', '</span>'],
	display: ['<span class="katex-display"><span class="katex">', '</span></span>'],
} as const;

type MathHtmlResult = {
	html: string
	renderMode: 'katex' | 'fallback'
};

const props = defineProps<{ value: string; inline?: boolean }>();

const previousResult = ref<MathHtmlResult | null>(null);
const katexRef = ensureKatex();
const katex = ref<Katex | null>(katexRef instanceof Promise ? null : katexRef);
const html = ref(props.value);
const renderMode = ref<'katex' | 'fallback'>('fallback');

onMounted(() => {
	if (katexRef instanceof Promise) {
		katexRef.then((value) => {
			katex.value = value;
		}, () => {});
	}
});

const render = () => {
	if (!katex.value) {
		html.value = props.value;
		renderMode.value = 'fallback';
		return;
	}
	try {
		const isInline = props.inline === true;
		const [prefix, suffix] = KATEX_WRAPPER[isInline ? 'inline' : 'display'];
		const result = katex.value
			.renderToString(props.value, { throwOnError: true, strict: false, displayMode: !isInline })
			.slice(prefix.length, -suffix.length);
		previousResult.value = { html: result, renderMode: 'katex' };
		html.value = result;
		renderMode.value = 'katex';
	} catch {
		const fallback = previousResult.value ?? { html: props.value, renderMode: 'fallback' as const };
		html.value = fallback.html;
		renderMode.value = fallback.renderMode;
	}
};

watch([() => props.value, () => props.inline, katex], render, { immediate: true });
</script>
