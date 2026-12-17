<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="md-code-block">
	<div class="md-code-block-banner">
		<div :class="styles.container">
			<div v-if="switchLabel && switchItems" class="md-code-block-switch" :aria-label="switchLabel">
				<button
					v-for="item in switchItems"
					:key="item.key"
					type="button"
					:class="styles.button"
					:aria-pressed="item.active"
					@click="item.onSelect"
				>
					{{ item.text }}
				</button>
			</div>
			<span v-else :class="styles.name">{{ infostring }}</span>
			<button type="button" :class="styles.button" @click="copy">
				<IconCheckOutline16 v-if="copied"/>
				<IconCopyOutline16 v-else/>
				<span>{{ t(copied ? 'copied' : 'copy') }}</span>
			</button>
		</div>
	</div>
	<MermaidDiagram v-if="isMermaid && showDiagram" :code="code" :loading="loading"/>
	<HtmlPreview v-else-if="previewing && previewKind" :code="code" :kind="previewKind" :title="t('codePreview')"/>
	<div v-else-if="isOpenUi && intelligentUi && !loading && showOpenUi" :class="styles.openuiBody">
		<OpenUIRenderer :code="code"/>
	</div>
	<pre v-else v-html="renderedHtml"></pre>
</div>
</template>

<script lang="ts" setup>
import { computed, defineAsyncComponent, onBeforeUnmount, ref, watch } from 'vue';
import Prism from 'prismjs';
import { useTranslate } from '../../i18n/index.js';
import { getHighlightLang, isHighlightLoaded, loadHighlight } from '../../services/markdown/highlight.js';
import { useSettings } from '../../services/settings.js';
import { IconCheckOutline16, IconCopyOutline16 } from '../base/icons.js';
import { showToast } from '../base/toastState.js';
import { copyText } from '../../utils/clipboard.js';
import HtmlPreview from './HtmlPreview.vue';
import MermaidDiagram from './MermaidDiagram.vue';
import styles from './CodeBlock.module.css';

type PreviewKind = 'html' | 'svg';

const props = withDefaults(
	defineProps<{
		code: string
		infostring: string
		loading?: boolean
	}>(),
	{ loading: false },
);

const OpenUIRenderer = defineAsyncComponent(() => import('../../services/intelligent-ui/OpenUIRenderer.js'));
const t = useTranslate();
const intelligentUi = useSettings((state) => state.intelligentUi);
const isOpenUi = computed(() => {
	const lang = props.infostring.trim().split(/\s+/)[0]?.toLowerCase();
	return lang === 'openui' || lang === 'openui-lang';
});
const showOpenUi = ref(true);
const isMermaid = computed(() => props.infostring.toLowerCase() === 'mermaid');
const getPreviewKind = (infostring: string): PreviewKind | null => {
	switch (infostring.trim().split(/\s+/)[0]?.toLowerCase()) {
		case 'html':
		case 'htm':
		case 'xhtml':
			return 'html';
		case 'svg':
			return 'svg';
		default:
			return null;
	}
};
const previewKind = computed(() => getPreviewKind(props.infostring));
const showDiagram = ref(true);
const showPreview = ref(true);
const copied = ref(false);
let copyTimer: number | undefined;
onBeforeUnmount(() => window.clearTimeout(copyTimer));

const lang = computed(() => getHighlightLang(props.infostring));
const rerenderKey = ref(0);
const loaded = computed(() => {
	void rerenderKey.value;
	return lang.value !== null && isHighlightLoaded(lang.value);
});
watch(
	[lang, loaded],
	([currentLang, isLoaded]) => {
		if (currentLang === null || isLoaded) {
			return;
		}
		let unmounted = false;
		loadHighlight(currentLang).then(() => {
			if (!unmounted) {
				rerenderKey.value += 1;
			}
		});
		return () => {
			unmounted = true;
		};
	},
	{ immediate: true },
);

const renderedHtml = computed(() => {
	void rerenderKey.value;
	const name = lang.value !== null && loaded.value ? lang.value : 'plaintext';
	return Prism.highlight(props.code, Prism.languages[name], name);
});

const previewing = computed(
	() => previewKind.value !== null && showPreview.value && !props.loading,
);
const switchLabel = computed(() =>
	isMermaid.value
		? t('mermaidSwitchLabel')
		: isOpenUi.value && intelligentUi.value && !props.loading
			? t('codeSwitchLabel')
			: previewKind.value !== null && !props.loading
				? t('codeSwitchLabel')
				: undefined,
);
const switchItems = computed(() =>
	isMermaid.value
		? [
			{
				key: 'diagram',
				text: t('mermaidDiagram'),
				active: showDiagram.value,
				onSelect: () => {
					showDiagram.value = true;
				},
			},
			{
				key: 'code',
				text: t('mermaidCode'),
				active: !showDiagram.value,
				onSelect: () => {
					showDiagram.value = false;
				},
			},
		]
		: isOpenUi.value && intelligentUi.value && !props.loading
			? [
				{
					key: 'ui',
					text: t('codePreview'),
					active: showOpenUi.value,
					onSelect: () => {
						showOpenUi.value = true;
					},
				},
				{
					key: 'source',
					text: t('codeSource'),
					active: !showOpenUi.value,
					onSelect: () => {
						showOpenUi.value = false;
					},
				},
			]
			: previewKind.value !== null && !props.loading
				? [
					{
						key: 'preview',
						text: t('codePreview'),
						active: showPreview.value,
						onSelect: () => {
							showPreview.value = true;
						},
					},
					{
						key: 'source',
						text: t('codeSource'),
						active: !showPreview.value,
						onSelect: () => {
							showPreview.value = false;
						},
					},
				]
				: undefined,
);

const copy = async () => {
	if (!(await copyText(props.code))) {
		showToast({ key: 'copyFailed' });
		return;
	}
	copied.value = true;
	window.clearTimeout(copyTimer);
	copyTimer = window.setTimeout(() => {
		copied.value = false;
	}, 1500);
};
</script>
