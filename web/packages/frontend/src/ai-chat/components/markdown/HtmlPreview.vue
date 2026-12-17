<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="styles.wrapper">
	<iframe
		ref="frameRef"
		:class="styles.frame"
		:style="{ height: height + 'px' }"
		:title="title"
		sandbox="allow-scripts allow-forms allow-modals allow-popups"
		referrerpolicy="no-referrer"
		:srcdoc="buildDocument(code, kind, dark === 'dark')"
	></iframe>
</div>
</template>

<script lang="ts" setup>
import { onBeforeUnmount, onMounted, ref } from 'vue';
import { useTheme } from '../../app/theme.js';
import styles from './HtmlPreview.module.css';

/** 预览高度按内容自适应，超过上限后在 iframe 内滚动 */
const MIN_HEIGHT = 120;
const MAX_HEIGHT = 520;
const DEFAULT_HEIGHT = 220;

/** 预览页把自己算好的高度发给父窗口；sandbox 没有 allow-same-origin，只能用 postMessage */
const HEIGHT_MESSAGE = 'chat-demo:preview-height';

const REPORTER = `<script>
(() => {
  const post = () => parent.postMessage(
    { type: '${HEIGHT_MESSAGE}', height: Math.ceil(document.documentElement.scrollHeight) },
    '*'
  )
  addEventListener('load', post)
  if ('ResizeObserver' in window) new ResizeObserver(post).observe(document.documentElement)
  setTimeout(post, 80)
})()
<\/script>`;

const fallbackColor = (name: string, value: string) =>
	getComputedStyle(window.document.documentElement).getPropertyValue(name).trim() || value;

const baseCss = (dark: boolean, bg: string, fg: string, link: string) => `
  :root { color-scheme: ${dark ? 'dark' : 'light'}; }
  * { box-sizing: border-box; }
  html, body { margin: 0; }
  body {
    padding: 16px;
    background: ${bg};
    color: ${fg};
    font: 14px/1.6 -apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', 'Microsoft YaHei', sans-serif;
    overflow-wrap: break-word;
  }
  a { color: ${link}; }
  img, svg, video, canvas { max-width: 100%; height: auto; }
  pre, code { font-family: var(--MI-font-monospace, ui-monospace, SFMono-Regular, Menlo, Consolas, monospace); }
  pre { overflow: auto; }
`;

/** 生成的 HTML 文档：整页 HTML 直接沿用，SVG 单独居中展示 */
const buildDocument = (code: string, kind: 'html' | 'svg', dark: boolean) => {
	const bg = fallbackColor('--MI_THEME-bg', dark ? '#18172d' : '#faf7ff');
	const fg = fallbackColor('--MI_THEME-fg', dark ? '#f2eaff' : '#413454');
	const link = fallbackColor('--MI_THEME-link', dark ? '#9fcaff' : '#4359ad');
	const style = `<meta charset="utf-8"><meta name="color-scheme" content="${dark ? 'dark' : 'light'}"><style>${baseCss(dark, bg, fg, link)}</style>`;
	if (kind === 'svg') {
		return `<!doctype html><html><head>${style}<style>body{display:grid;place-items:center;min-height:120px}</style></head><body>${code}${REPORTER}</body></html>`;
	}
	return `<!doctype html><html><head>${style}<base target="_blank"></head><body>${code}${REPORTER}</body></html>`;
};

const props = defineProps<{
	code: string
	kind: 'html' | 'svg'
	title: string
}>();

const dark = useTheme();
const frameRef = ref<HTMLIFrameElement | null>(null);
const height = ref(DEFAULT_HEIGHT);

const onMessage = (event: MessageEvent) => {
	if (event.source !== frameRef.value?.contentWindow) {
		return;
	}
	const data = event.data as { type?: unknown; height?: unknown } | null;
	if (data?.type !== HEIGHT_MESSAGE || typeof data.height !== 'number') {
		return;
	}
	height.value = Math.min(MAX_HEIGHT, Math.max(MIN_HEIGHT, Math.ceil(data.height)));
};

onMounted(() => window.addEventListener('message', onMessage));
onBeforeUnmount(() => window.removeEventListener('message', onMessage));
void props;
</script>
