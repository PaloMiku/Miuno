<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="$style.body" v-html="content"></div>
</template>

<script lang="ts" setup>
defineProps<{
	content: string;
}>();
</script>

<style lang="scss" module>
.body {
	font-size: 1.05em;
	line-height: 1.9;
	overflow-wrap: anywhere;

	:deep(p) {
		margin: 0 0 1.2em;
	}

	:deep(h1),
	:deep(h2),
	:deep(h3),
	:deep(h4),
	:deep(h5),
	:deep(h6) {
		margin: 1.6em 0 0.7em;
		line-height: 1.5;
		scroll-margin-top: 84px;
	}

	:deep(h1) { font-size: 1.6em; }
	:deep(h2) { font-size: 1.45em; }
	:deep(h3) { font-size: 1.3em; }
	:deep(h4) { font-size: 1.15em; }
	:deep(h5),
	:deep(h6) { font-size: 1em; }

	:deep(ul),
	:deep(ol) {
		margin: 0 0 1.2em;
		padding-left: 1.6em;
	}

	:deep(li) {
		margin: 0.3em 0;
	}

	:deep(blockquote) {
		margin: 0 0 1.2em;
		padding: 0.2em 0 0.2em 1em;
		border-left: 3px solid var(--MI_THEME-accent);
		color: var(--MI_THEME-fgTransparent);
	}

	:deep(a) {
		color: var(--MI_THEME-accent);
	}

	:deep(img) {
		display: block;
		max-width: 100%;
		height: auto;
		margin: 0.5em auto 1.2em;
		border-radius: var(--MI-radius);
	}

	:deep(code) {
		padding: 0.15em 0.4em;
		border-radius: 6px;
		background: var(--MI_THEME-panelAlt);
		font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
		font-size: 0.9em;
	}

	:deep(pre) {
		margin: 0 0 1.2em;
		padding: 14px 16px;
		overflow-x: auto;
		border-radius: var(--MI-radius);
		background: var(--MI_THEME-panelAlt);
		line-height: 1.6;

		code {
			padding: 0;
			background: transparent;
		}
	}

	:deep(hr) {
		margin: 2em 0;
		border: 0;
		border-top: 1px solid var(--MI_THEME-divider);
	}
}
</style>
