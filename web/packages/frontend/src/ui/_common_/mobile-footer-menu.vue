<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<nav ref="footer" :class="$style.root" :aria-label="i18n.ts.navbar">
	<button v-for="item in items" :key="item.path" class="_button" :class="$style.item" :aria-label="item.title" :aria-current="currentPath === item.path ? 'page' : undefined" @click="mainRouter.push(item.path)">
		<span :class="$style.pill">
			<i :class="item.icon"></i>
			<span v-if="item.path === '/my/notifications' && notifications.indicated" :class="$style.indicator">
				<span v-if="notifications.indicateValue" class="_indicateCounter">{{ notifications.indicateValue }}</span>
				<i v-else class="_indicatorCircle"></i>
			</span>
			<span v-if="item.path === '/more' && menuIndicated" :class="$style.indicator"><i class="_indicatorCircle"></i></span>
		</span>
	</button>
	<button v-if="currentPath === '/'" class="_button" :class="[$style.post, { [$style.hidden]: postHidden, [$style.animated]: prefer.s.animation }]" :inert="postHidden" :aria-label="i18n.ts.note" @click="os.post()">
		<i class="ti ti-pencil"></i>
	</button>
</nav>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue';
import { prefer } from '@/preferences.js';
import * as os from '@/os.js';
import { mainRouter } from '@/router.js';
import { isNavbarItemVisible, navbarItemDef } from '@/navbar.js';
import { i18n } from '@/i18n.js';

const currentPath = computed(() => {
	const path = mainRouter.currentRoute.value.path;
	return path === '/timeline' ? '/' : path;
});
const notifications = navbarItemDef.notifications;
const items = [
	{ path: '/', title: i18n.ts.home, icon: 'ti ti-home' },
	{ path: '/ai-chat', title: navbarItemDef.aiChat.title, icon: navbarItemDef.aiChat.icon },
	{ path: '/my/notifications', title: notifications.title, icon: notifications.icon },
	{ path: '/more', title: i18n.ts.more, icon: 'ti ti-layout-grid' },
] as const;

const menuIndicated = computed(() => {
	for (const def in navbarItemDef) {
		if (def === 'notifications' || def === 'announcements' || !isNavbarItemVisible(def)) continue;
		if (navbarItemDef[def].indicated) return true;
	}
	return false;
});

const footer = useTemplateRef('footer');
const postHidden = ref(false);
const scrollPositions = new WeakMap<HTMLElement, number>();

watch(currentPath, () => {
	postHidden.value = false;
});

function onScroll(event: Event): void {
	const el = event.target;
	if (currentPath.value !== '/' || !(el instanceof HTMLElement) || !el.matches('._pageScrollable, [data-deck-column-body]')) return;

	const top = Math.max(0, Math.min(el.scrollTop, el.scrollHeight - el.clientHeight));
	const previous = scrollPositions.get(el) ?? 0;
	if (top > 0 && Math.abs(top - previous) < 6) return;

	scrollPositions.set(el, top);
	postHidden.value = top > previous;
}

onMounted(() => {
	footer.value?.parentElement?.addEventListener('scroll', onScroll, { capture: true, passive: true });
	window.document.body.style.setProperty('--MI-minBottomSpacing', 'var(--MI-minBottomSpacingMobile)');
});

onBeforeUnmount(() => {
	footer.value?.parentElement?.removeEventListener('scroll', onScroll, true);
	window.document.body.style.setProperty('--MI-minBottomSpacing', '0px');
});
</script>

<style lang="scss" module>
.root {
	position: relative;
	z-index: 1;
	flex: none;
	display: grid;
	grid-template-columns: repeat(4, minmax(0, 72px));
	justify-content: center;
	padding: 4px 12px calc(4px + env(safe-area-inset-bottom, 0px));
	background: var(--MI-paper), var(--MI_THEME-bg);
	color: var(--MI_THEME-fg);
	font-size: 22px;
}

.item {
	display: grid;
	place-items: center;
	height: 48px;

	&:hover .pill,
	&:active .pill {
		background: var(--MI_THEME-panelHighlight);
	}

	&[aria-current] .pill {
		background: var(--MI-softAccentBg);
		color: var(--MI_THEME-accent);
		box-shadow: inset 0 0 0 1px var(--MI-softAccentBorder);
	}
}

.pill {
	position: relative;
	display: grid;
	place-items: center;
	width: min(56px, 100%);
	height: 36px;
	border-radius: 18px;
}

.indicator {
	position: absolute;
	top: 0;
	left: calc(50% + 6px);
	color: var(--MI_THEME-indicator);
	font-size: 10px;
	pointer-events: none;
}

.post {
	position: absolute;
	right: calc(16px + env(safe-area-inset-right, 0px));
	bottom: calc(100% + 16px + var(--deckMenuHeight, 0px));
	display: grid;
	place-items: center;
	width: 52px;
	height: 52px;
	border-radius: 50%;
	background: linear-gradient(90deg, var(--MI_THEME-buttonGradateA), var(--MI_THEME-buttonGradateB));
	color: var(--MI_THEME-fgOnAccent);
	box-shadow: 0 3px 12px rgb(0 0 0 / 18%);

	&:active {
		transform: scale(0.95);
	}
}

.hidden {
	opacity: 0;
	transform: translateY(10px) scale(0.9);
	pointer-events: none;
}

@media (prefers-reduced-motion: no-preference) {
	.animated {
		transition: opacity 160ms ease, transform 160ms ease;
	}
}
</style>
