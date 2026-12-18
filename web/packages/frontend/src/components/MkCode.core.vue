<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<!-- eslint-disable vue/no-v-html -->
<template>
<pre
	v-if="html == null && !codeEditor"
	:class="[$style.codeBlockFallbackRoot, {
		[$style.outerStyle]: withOuterStyle,
	}]"
><code>{{ code }}</code></pre>
<div
	v-else-if="html != null"
	:class="[$style.codeBlockRoot, {
		[$style.codeEditor]: codeEditor,
		[$style.outerStyle]: !codeEditor && withOuterStyle,
		[$style.dark]: darkMode,
		[$style.light]: !darkMode,
	}]"
	v-html="html"
></div>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref, shallowRef, watch } from 'vue';
import { bundledLanguagesInfo } from 'shiki/langs';
import type { BundledLanguage } from 'shiki/langs';
import type { HighlighterCore } from 'shiki/core';
import { getHighlighter, getTheme } from '@/utility/code-highlighter.js';
import { store } from '@/store.js';

const props = withDefaults(defineProps<{
	code: string;
	lang?: string;
	codeEditor?: boolean;
	withOuterStyle?: boolean;
}>(), {
	codeEditor: false,
	withOuterStyle: true,
});

const highlighter = shallowRef<HighlighterCore | null>(null);
const themeNames = shallowRef<[string, string] | null>(null);
const darkMode = store.r.darkMode;
const codeLang = ref<BundledLanguage | 'aiscript'>('js');

const html = computed(() => {
	const h = highlighter.value;
	const themes = themeNames.value;
	if (!h || !themes) return null;
	return h.codeToHtml(props.code, {
		lang: codeLang.value,
		themes: {
			fallback: 'dark-plus',
			light: themes[0],
			dark: themes[1],
		},
		defaultColor: false,
		cssVariablePrefix: '--shiki-',
	});
});

async function fetchLanguage(to: string): Promise<void> {
	const h = highlighter.value;
	if (!h || !to) return;

	const language = to as BundledLanguage;

	try {
		// Check for the loaded languages, and load the language if it's not loaded yet.
		if (!h.getLoadedLanguages().includes(language)) {
			// Check if the language is supported by Shiki
			const bundles = bundledLanguagesInfo.filter((bundle) => {
				// Languages are specified by their id, they can also have aliases (i. e. "js" and "javascript")
				return bundle.id === language || bundle.aliases?.includes(language);
			});
			if (bundles.length > 0) {
				if (_DEV_) console.log(`Loading language: ${language}`);
				await h.loadLanguage(bundles[0].import);
				codeLang.value = language;
			} else {
				codeLang.value = 'js';
			}
		} else {
			codeLang.value = language;
		}
	} catch (error) {
		console.error(error);
	}
}

watch(() => props.lang, (to) => {
	if (codeLang.value === to || !to) return;
	void fetchLanguage(to);
});

onMounted(async () => {
	try {
		const h = await getHighlighter();
		const [lightThemeName, darkThemeName] = await Promise.all([
			getTheme('light', true),
			getTheme('dark', true),
		]);
		highlighter.value = h;
		if (props.lang && props.lang !== codeLang.value) await fetchLanguage(props.lang);
		themeNames.value = [lightThemeName, darkThemeName];
	} catch (error) {
		console.error(error);
	}
});
</script>

<style module lang="scss">
.codeBlockFallbackRoot {
	display: block;
	overflow: auto;
	margin: 0;
	font-family: var(--MI-font-monospace, Consolas, Monaco, Andale Mono, Ubuntu Mono, monospace);
	color: var(--MI_THEME-fg);
	white-space: pre;
}

.outerStyle.codeBlockFallbackRoot {
	background-color: var(--MI_THEME-bg);
	padding: 1em;
	border-radius: 8px;
	border: 1px solid var(--MI_THEME-divider);
}

.codeBlockRoot :global(.shiki) {
	overflow: auto;
	font-family: var(--MI-font-monospace, Consolas, Monaco, Andale Mono, Ubuntu Mono, monospace);

	color: var(--shiki-fallback);

	& span {
		color: var(--shiki-fallback);
	}

	& pre,
	& code {
		font-family: var(--MI-font-monospace, Consolas, Monaco, Andale Mono, Ubuntu Mono, monospace);
	}
}

.outerStyle.codeBlockRoot :global(.shiki) {
	padding: 1em;
	margin: 0;
	border-radius: 8px;
	border: 1px solid var(--MI_THEME-divider);
	background-color: var(--shiki-fallback-bg);
}

.light.codeBlockRoot :global(.shiki) {
	color: var(--shiki-light);

	& span {
		color: var(--shiki-light);
	}
}

.light.outerStyle.codeBlockRoot :global(.shiki),
.light.codeEditor.codeBlockRoot :global(.shiki) {
	background-color: var(--shiki-light-bg);
}

.dark.codeBlockRoot :global(.shiki) {
	color: var(--shiki-dark);

	& span {
		color: var(--shiki-dark);
	}
}

.dark.outerStyle.codeBlockRoot :global(.shiki),
.dark.codeEditor.codeBlockRoot :global(.shiki) {
	background-color: var(--shiki-dark-bg);
}

.codeBlockRoot.codeEditor {
	min-width: 100%;
	height: 100%;

	& :global(.shiki) {
		padding: 12px;
		margin: 0;
		border-radius: 6px;
		border: none;
		min-height: 130px;
		pointer-events: none;
		min-width: calc(100% - 24px);
		height: 100%;
		display: inline-block;
		line-height: 1.5em;
		font-size: 1em;
		overflow: visible;
		text-rendering: inherit;
    text-transform: inherit;
    white-space: pre;

		& span {
			display: inline-block;
			min-height: 1em;
		}
	}
}
</style>
