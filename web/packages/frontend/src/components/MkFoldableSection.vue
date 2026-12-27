<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div ref="rootEl" :class="$style.root">
	<div ref="sentinelEl" :class="$style.sentinel" aria-hidden="true"></div>
	<header :class="[$style.header, { [$style.stuck]: stuck }]" class="_button" @click="showBody = !showBody">
		<div :class="$style.title"><div><slot name="header"></slot></div></div>
		<div :class="$style.divider"></div>
		<button class="_button" :class="$style.button">
			<template v-if="showBody"><i class="ti ti-chevron-up"></i></template>
			<template v-else><i class="ti ti-chevron-down"></i></template>
		</button>
	</header>
	<Transition
		:enterActiveClass="prefer.s.animation ? $style.folderToggleEnterActive : ''"
		:leaveActiveClass="prefer.s.animation ? $style.folderToggleLeaveActive : ''"
		:enterFromClass="prefer.s.animation ? $style.folderToggleEnterFrom : ''"
		:leaveToClass="prefer.s.animation ? $style.folderToggleLeaveTo : ''"
		@enter="enter"
		@afterEnter="afterEnter"
		@leave="leave"
		@afterLeave="afterLeave"
	>
		<div v-show="showBody">
			<slot></slot>
		</div>
	</Transition>
</div>
</template>

<script lang="ts" setup>
import { onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue';
import { miLocalStorage } from '@/local-storage.js';
import { prefer } from '@/preferences.js';
import { themeManager } from '@/theme.js';
import { getBgColor } from '@/utility/get-bg-color.js';

const miLocalStoragePrefix = 'ui:folder:' as const;

const props = withDefaults(defineProps<{
	expanded?: boolean;
	persistKey?: string | null;
}>(), {
	expanded: true,
	persistKey: null,
});

const rootEl = useTemplateRef('rootEl');
const sentinelEl = useTemplateRef('sentinelEl');
const parentBg = ref<string | null>(null);
const stuck = ref(false);
let intersectionObserver: IntersectionObserver | null = null;
// eslint-disable-next-line vue/no-setup-props-reactivity-loss
const showBody = ref((props.persistKey && miLocalStorage.getItem(`${miLocalStoragePrefix}${props.persistKey}`)) ? (miLocalStorage.getItem(`${miLocalStoragePrefix}${props.persistKey}`) === 't') : props.expanded);

watch(showBody, () => {
	if (props.persistKey) {
		miLocalStorage.setItem(`${miLocalStoragePrefix}${props.persistKey}`, showBody.value ? 't' : 'f');
	}
});

function enter(el: Element) {
	if (!(el instanceof HTMLElement)) return;
	const elementHeight = el.getBoundingClientRect().height;
	el.style.height = '0';
	el.offsetHeight; // reflow
	el.style.height = `${elementHeight}px`;
}

function afterEnter(el: Element) {
	if (!(el instanceof HTMLElement)) return;
	el.style.height = '';
}

function leave(el: Element) {
	if (!(el instanceof HTMLElement)) return;
	const elementHeight = el.getBoundingClientRect().height;
	el.style.height = `${elementHeight}px`;
	el.offsetHeight; // reflow
	el.style.height = '0';
}

function afterLeave(el: Element) {
	if (!(el instanceof HTMLElement)) return;
	el.style.height = '';
}

function updateBgColor() {
	if (rootEl.value) {
		parentBg.value = getBgColor(rootEl.value.parentElement);
	}
}

onMounted(() => {
	updateBgColor();
	themeManager.on('themeChanging', updateBgColor);
	if (sentinelEl.value && rootEl.value) {
		let scrollRoot: Element | null = rootEl.value.parentElement;
		while (scrollRoot) {
			const overflowY = window.getComputedStyle(scrollRoot).overflowY;
			if (overflowY === 'auto' || overflowY === 'scroll') break;
			scrollRoot = scrollRoot.parentElement;
		}
		const headerEl = rootEl.value.querySelector('header');
		const stickyTop = headerEl ? (Number.parseFloat(window.getComputedStyle(headerEl).top) || 0) : 0;
		intersectionObserver = new IntersectionObserver(([entry]) => {
			stuck.value = !entry.isIntersecting && entry.boundingClientRect.top < (entry.rootBounds?.top ?? 0);
		}, { root: scrollRoot, rootMargin: `-${stickyTop}px 0px 0px 0px` });
		intersectionObserver.observe(sentinelEl.value);
	}
});

onBeforeUnmount(() => {
	themeManager.off('themeChanging', updateBgColor);
	intersectionObserver?.disconnect();
});
</script>

<style lang="scss" module>
.folderToggleEnterActive, .folderToggleLeaveActive {
	overflow-y: clip;
	transition: opacity 0.5s, height 0.5s !important;
}

.folderToggleEnterFrom, .folderToggleLeaveTo {
	opacity: 0;
}

.root {
	position: relative;
}

.sentinel {
	position: absolute;
	top: 0;
	left: 0;
	width: 1px;
	height: 1px;
	pointer-events: none;
}

.header {
	display: flex;
	position: relative;
	z-index: 10;
	position: sticky;
	top: var(--MI-stickyTop, 0px);
}

.stuck {
	-webkit-backdrop-filter: var(--MI-blur, blur(8px));
	backdrop-filter: var(--MI-blur, blur(20px));
	background-color: color(from v-bind("parentBg ?? 'var(--bg)'") srgb r g b / 0.85);
}

.title {
	display: grid;
	place-content: center;
	margin: 0;
	padding: 12px 16px 12px 0;
}

.divider {
	flex: 1;
	margin: auto;
	height: 1px;
	background: var(--MI_THEME-divider);
}

.button {
	padding: 12px 0 12px 16px;
}

@container (max-width: 500px) {
	.title {
		padding: 8px 10px 8px 0;
	}
}
</style>
