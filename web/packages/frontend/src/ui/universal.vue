<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="[$style.root, { [$style.desktop]: !isMobile, '_forceShrinkSpacer': deviceKind === 'smartphone' }]">
	<XTitlebar v-if="prefer.r.showTitlebar.value" style="flex-shrink: 0;"/>

	<div :class="$style.nonTitlebarArea">
		<XSidebar v-if="!isMobile"/>

		<div ref="workspace" :class="$style.workspace">
			<div :class="$style.contents" @contextmenu.stop="onContextmenu">
				<div>
					<XReloadSuggestion v-if="shouldSuggestReload"/>
					<XPreferenceRestore v-if="shouldSuggestRestoreBackup"/>
					<XThemePreviewing v-if="isThemePreviewMode"/>
					<XAnnouncements v-if="$i"/>
					<XStatusBars :class="$style.statusbars"/>
				</div>
				<StackingRouterView v-if="prefer.s['experimental.stackingRouterView']" :class="$style.content"/>
				<RouterView v-else :class="$style.content"/>
				<XMobileFooterMenu v-if="isMobile" ref="navFooter" v-model:drawerMenuShowing="drawerMenuShowing"/>
			</div>

			<MkShellPanel
				:docked="panelDocked"
				:available="panelAvailable"
				:expanded="panelExpanded"
				:pages="panelPages"
				:activePageId="panelActivePageId"
				:width="panelWidth"
				:maxWidth="panelMaxWidth"
				:mobile="isMobile"
				@activatePage="activatePage"
				@closePage="closePage"
				@addPage="addPage"
				@setPageType="setPageType"
				@updatePageUrl="updatePageUrl"
				@update:width="panelWidth = $event"
				@close="closePanel"
				@closed="onPanelClosed"
			/>
		</div>
	</div>

	<XCommon v-model:drawerMenuShowing="drawerMenuShowing" v-model:widgetsShowing="widgetsShowing"/>
</div>
</template>

<script lang="ts" setup>
import { defineAsyncComponent, provide, computed, ref, watch, useTemplateRef, onBeforeUnmount } from 'vue';
import { instanceName } from '@@/js/config.js';
import { isLink } from '@@/js/is-link.js';
import XCommon from './_common_/common.vue';
import type { PageMetadata } from '@/page.js';
import type { ShellPanelPage, ShellPanelPageType } from '@/di.js';
import XMobileFooterMenu from '@/ui/_common_/mobile-footer-menu.vue';
import XPreferenceRestore from '@/ui/_common_/PreferenceRestore.vue';
import XReloadSuggestion from '@/ui/_common_/ReloadSuggestion.vue';
import XThemePreviewing from '@/ui/_common_/ThemePreviewing.vue';
import XTitlebar from '@/ui/_common_/titlebar.vue';
import XSidebar from '@/ui/_common_/navbar.vue';
import MkShellPanel from '@/components/global/MkShellPanel.vue';
import { isPreviewMode as isThemePreviewMode } from '@/theme.js';
import * as os from '@/os.js';
import { i18n } from '@/i18n.js';
import { $i } from '@/i.js';
import { provideMetadataReceiver, provideReactiveMetadata } from '@/page.js';
import { deviceKind } from '@/utility/device-kind.js';
import { miLocalStorage } from '@/local-storage.js';
import { mainRouter } from '@/router.js';
import { prefer } from '@/preferences.js';
import { shouldSuggestRestoreBackup } from '@/preferences/utility.js';
import { DI } from '@/di.js';
import { shouldSuggestReload } from '@/utility/reload-suggest.js';

const XStatusBars = defineAsyncComponent(() => import('@/ui/_common_/statusbars.vue'));
const XAnnouncements = defineAsyncComponent(() => import('@/ui/_common_/announcements.vue'));

const PANEL_WIDTH_KEY = 'shellPanelWidth';
const PANEL_EXPANDED_KEY = 'shellPanelExpanded';
const PANEL_PAGES_KEY = 'shellPanelPages';
const PANEL_ACTIVE_PAGE_KEY = 'shellPanelActivePage';
const PANEL_DEFAULT_WIDTH = 460;
const MIN_CONTENT_WIDTH = 560;
const MIN_PANEL_WIDTH = 320;
const MAX_PANEL_WIDTH = 560;
const MOBILE_THRESHOLD = 500;

const isRoot = computed(() => mainRouter.currentRoute.value.name === 'index');

// デスクトップでウィンドウを狭くしたときモバイルUIが表示されて欲しいことはあるので deviceKind === 'desktop' の判定は行わない
const isMobile = ref(deviceKind === 'smartphone' || window.innerWidth <= MOBILE_THRESHOLD);
const workspace = useTemplateRef('workspace');
const workspaceWidth = ref(0);
const panelDocked = computed(() => !isMobile.value && workspaceWidth.value >= MIN_CONTENT_WIDTH + MIN_PANEL_WIDTH);

watch(workspace, (element, _, onCleanup) => {
	if (!element) return;
	const observer = new ResizeObserver(([entry]) => {
		if (!entry) return;
		const gap = parseFloat(getComputedStyle(entry.target).columnGap);
		workspaceWidth.value = entry.contentRect.width - gap;
	});
	observer.observe(element);
	onCleanup(() => observer.disconnect());
});

function normalizePanelWidth(value: number): number {
	if (!Number.isFinite(value)) return PANEL_DEFAULT_WIDTH;
	return Math.min(Math.max(value, MIN_PANEL_WIDTH), MAX_PANEL_WIDTH);
}

function createPageId(): string {
	return Date.now().toString(36) + Math.random().toString(36).slice(2, 8);
}

function isShellPanelPage(value: unknown): value is ShellPanelPage {
	if (typeof value !== 'object' || value == null) return false;
	const page = value as { id?: unknown; type?: unknown; url?: unknown };
	if (typeof page.id !== 'string' || page.id === '') return false;
	if (page.type === 'blank' || page.type === 'widgets' || page.type === 'agent') return true;
	if (page.type === 'browser') return page.url == null || typeof page.url === 'string';
	return false;
}

function loadPanelPages(): ShellPanelPage[] {
	try {
		const stored = miLocalStorage.getItemAsJson(PANEL_PAGES_KEY);
		if (Array.isArray(stored)) {
			let widgetsSeen = false;
			let agentSeen = false;
			const pages = stored.filter(isShellPanelPage).filter(page => {
				if (page.type === 'widgets') {
					if (widgetsSeen) return false;
					widgetsSeen = true;
					return true;
				}
				if (page.type === 'agent') {
					if (agentSeen) return false;
					agentSeen = true;
					return true;
				}
				return true;
			});
			if (pages.length > 0) return pages;
		}
	} catch {
		// Ignore malformed storage and start with the default page.
	}
	return [{ id: createPageId(), type: 'widgets' }];
}

function loadPanelActivePageId(pages: ShellPanelPage[]): string {
	const stored = miLocalStorage.getItem(PANEL_ACTIVE_PAGE_KEY);
	if (stored != null && pages.some(page => page.id === stored)) return stored;
	return pages[0]?.id ?? '';
}

const panelExpanded = ref(miLocalStorage.getItem(PANEL_EXPANDED_KEY) === 'true');
const storedPanelWidth = miLocalStorage.getItem(PANEL_WIDTH_KEY);
const panelWidth = ref(storedPanelWidth == null ? PANEL_DEFAULT_WIDTH : normalizePanelWidth(Number(storedPanelWidth)));
const panelPages = ref<ShellPanelPage[]>(loadPanelPages());
const panelActivePageId = ref<string>(loadPanelActivePageId(panelPages.value));

const pageMetadata = ref<null | PageMetadata>(null);
const widgetsShowing = ref(false);

const panelAvailable = computed(() => pageMetadata.value?.needWideArea !== true);
const panelMaxWidth = computed(() => panelDocked.value ? Math.min(MAX_PANEL_WIDTH, workspaceWidth.value - MIN_CONTENT_WIDTH) : MAX_PANEL_WIDTH);

let panelTrigger: HTMLElement | null = null;

function rememberPanelTrigger(): void {
	const active = window.document.activeElement;
	if (active instanceof HTMLElement && !active.closest('#miuno-shell-panel')) {
		panelTrigger = active;
	}
}

function activatePage(id: string): void {
	if (panelPages.value.some(page => page.id === id)) panelActivePageId.value = id;
}

function addPage(type?: ShellPanelPageType): void {
	if (type == null) {
		const page: ShellPanelPage = { id: createPageId(), type: 'blank' };
		panelPages.value = [...panelPages.value, page];
		panelActivePageId.value = page.id;
		return;
	}

	if (type === 'widgets' || type === 'agent') {
		const existing = panelPages.value.find(page => page.type === type);
		if (existing != null) {
			panelActivePageId.value = existing.id;
			return;
		}
		const page: ShellPanelPage = { id: createPageId(), type };
		panelPages.value = [...panelPages.value, page];
		panelActivePageId.value = page.id;
		return;
	}

	const page: ShellPanelPage = { id: createPageId(), type: 'browser', url: null };
	panelPages.value = [...panelPages.value, page];
	panelActivePageId.value = page.id;
}

function setPageType(id: string, type: ShellPanelPageType): void {
	const page = panelPages.value.find(item => item.id === id);
	if (page == null || page.type !== 'blank') return;

	if (type === 'widgets' || type === 'agent') {
		const existing = panelPages.value.find(item => item.type === type && item.id !== id);
		if (existing != null) {
			panelPages.value = panelPages.value.filter(item => item.id !== id);
			panelActivePageId.value = existing.id;
			return;
		}
		panelPages.value = panelPages.value.map(item => item.id === id ? { id, type } : item);
		return;
	}

	panelPages.value = panelPages.value.map(item => item.id === id ? { id, type: 'browser', url: null } : item);
}

function closePage(id: string): void {
	const index = panelPages.value.findIndex(page => page.id === id);
	if (index < 0) return;
	const next = panelPages.value.filter(page => page.id !== id);
	panelPages.value = next;
	if (panelActivePageId.value === id) {
		panelActivePageId.value = next[Math.min(index, next.length - 1)]?.id ?? '';
	}
}

function updatePageUrl(id: string, url: string): void {
	panelPages.value = panelPages.value.map(page => page.id === id && page.type === 'browser' ? { ...page, url } : page);
}

function openPanel(type?: ShellPanelPageType): void {
	if (!panelAvailable.value) return;
	if (type != null) {
		const existing = panelPages.value.find(page => page.type === type);
		if (existing != null) {
			panelActivePageId.value = existing.id;
		} else {
			addPage(type);
		}
	}
	rememberPanelTrigger();
	panelExpanded.value = true;
}

function closePanel(): void {
	if (!panelExpanded.value) return;
	panelExpanded.value = false;
}

function onPanelClosed(): void {
	if (panelExpanded.value) return;
	const trigger = panelTrigger;
	panelTrigger = null;
	trigger?.focus();
}

function togglePanel(): void {
	if (!panelAvailable.value) return;
	if (panelExpanded.value) {
		closePanel();
	} else {
		openPanel();
	}
}

provide(DI.router, mainRouter);
provide(DI.shellPanel, {
	isDocked: panelDocked,
	available: panelAvailable,
	expanded: panelExpanded,
	pages: panelPages,
	activePageId: panelActivePageId,
	toggle: togglePanel,
	open: openPanel,
	addPage,
	setPageType,
	closePage,
	activatePage,
});

watch(panelExpanded, (value) => {
	miLocalStorage.setItem(PANEL_EXPANDED_KEY, String(value));
});
watch(panelPages, (value) => {
	miLocalStorage.setItemAsJson(PANEL_PAGES_KEY, value);
}, { deep: true });
watch(panelActivePageId, (value) => {
	miLocalStorage.setItem(PANEL_ACTIVE_PAGE_KEY, value);
});
watch(panelWidth, (value) => {
	miLocalStorage.setItem(PANEL_WIDTH_KEY, String(value));
});

provideMetadataReceiver((metadataGetter) => {
	const info = metadataGetter();
	pageMetadata.value = info;
	if (pageMetadata.value) {
		if (isRoot.value && pageMetadata.value.title === instanceName) {
			window.document.title = pageMetadata.value.title;
		} else {
			window.document.title = `${pageMetadata.value.title} | ${instanceName}`;
		}
	}
});
provideReactiveMetadata(pageMetadata);

const drawerMenuShowing = ref(false);

function onResize() {
	isMobile.value = deviceKind === 'smartphone' || window.innerWidth <= MOBILE_THRESHOLD;
}

window.addEventListener('resize', onResize);
onBeforeUnmount(() => window.removeEventListener('resize', onResize));

mainRouter.on('change', () => {
	drawerMenuShowing.value = false;
});

if (window.innerWidth > 1024) {
	const tempUI = miLocalStorage.getItem('ui_temp');
	if (tempUI) {
		miLocalStorage.setItem('ui', tempUI);
		miLocalStorage.removeItem('ui_temp');
		window.location.reload();
	}
}

function onContextmenu(ev: PointerEvent) {
	if (isLink(ev.target as HTMLElement)) return;
	if (['INPUT', 'TEXTAREA', 'IMG', 'VIDEO', 'CANVAS'].includes((ev.target as HTMLElement).tagName) || (ev.target as HTMLElement).attributes.getNamedItem('contenteditable') != null) return;
	if (window.getSelection()?.toString() !== '') return;
	const path = mainRouter.getCurrentFullPath();
	os.contextMenu([{
		type: 'label',
		text: path,
	}, {
		icon: 'ti ti-window-maximize',
		text: i18n.ts.openInWindow,
		action: () => {
			os.pageWindow(path);
		},
	}], ev);
}
</script>

<style lang="scss" module>
.root {
	height: 100dvh;
	overflow: clip;
	contain: strict;
	display: flex;
	flex-direction: column;
	background: var(--MI-paper), var(--MI_THEME-navBg);
}

.nonTitlebarArea {
	display: flex;
	flex: 1;
	min-height: 0;
}

.workspace {
	display: flex;
	flex: 1;
	min-width: 0;
	gap: var(--MI-shellGap);
}

.desktop {
	--MI-shellSidebarBg: transparent;

	background: var(--MI-paper), var(--MI-shellBackdrop);

	.nonTitlebarArea {
		padding: var(--MI-shellGap) var(--MI-shellGap) var(--MI-shellGap) 0;
		gap: var(--MI-shellGap);
	}

	.contents {
		border-radius: var(--MI-shellRadius);
		box-shadow: var(--MI-shellCardShadow);
	}
}

.contents {
	display: flex;
	flex-direction: column;
	flex: 1;
	min-height: 0;
	min-width: 0;
	background: var(--MI-paper), var(--MI_THEME-bg);
	overflow: clip;
}

.content {
	flex: 1;
	min-height: 0;
}

.statusbars {
	position: sticky;
	top: 0;
	left: 0;
}
</style>
