<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
	<Transition
		:enterActiveClass="!docked && prefer.s.animation ? $style.drawerEnterActive : ''"
		:leaveActiveClass="!docked && prefer.s.animation ? $style.drawerLeaveActive : ''"
		:enterFromClass="!docked && prefer.s.animation ? $style.drawerEnterFrom : ''"
		:leaveToClass="!docked && prefer.s.animation ? $style.drawerLeaveTo : ''"
		:duration="!docked && prefer.s.animation ? 220 : 0"
		@afterLeave="onAfterLeave"
	>
		<component
			:is="docked ? 'aside' : 'dialog'"
			v-show="available && expanded"
			id="miuno-shell-panel"
			ref="panelEl"
			:class="[$style.root, docked ? $style.docked : $style.drawer, !docked && mobile ? $style.mobile : null]"
			:style="docked ? panelStyle : undefined"
			tabindex="-1"
			aria-label="Miuno"
			@cancel="onNativeCancel"
			@click="onDrawerClick"
		>
			<div :class="$style.surface" :style="docked ? undefined : panelStyle">
			<MkTopBar :class="$style.tabs">
				<div :class="$style.tabScroll" role="tablist">
					<div
						v-for="page in pages"
						:key="page.id"
						:class="[$style.tabWrap, page.id === activePageId ? $style.tabWrapActive : null]"
					>
						<button
							:id="`miuno-panel-tab-${page.id}`"
							role="tab"
							class="_button"
							:class="$style.tab"
							:aria-selected="page.id === activePageId"
							:aria-controls="`miuno-panel-page-${page.id}`"
							@click="emit('activatePage', page.id)"
						>
							<i :class="pageIcon(page)"></i>
							<span :class="$style.tabLabel">{{ pageLabel(page) }}</span>
						</button>
						<button v-tooltip="i18n.ts.close" class="_button" :class="$style.tabClose" :aria-label="i18n.ts.close" @click.stop="emit('closePage', page.id)">
							<i class="ti ti-x"></i>
						</button>
					</div>
				</div>
				<button v-tooltip="i18n.ts.add" class="_button" :class="$style.action" :aria-label="i18n.ts.add" @click.stop="emit('addPage')">
					<i class="ti ti-plus"></i>
				</button>
				<button v-tooltip="i18n.ts.close" class="_button" :class="$style.action" :aria-label="i18n.ts.close" @click="emit('close')">
					<i class="ti ti-x"></i>
				</button>
			</MkTopBar>

			<div
				v-if="activeWidgetsPage"
				:id="`miuno-panel-page-${activeWidgetsPage.id}`"
				role="tabpanel"
				:aria-labelledby="`miuno-panel-tab-${activeWidgetsPage.id}`"
				:class="$style.body"
			>
				<XWidgets/>
			</div>

			<div
				v-else-if="activeAgentPage"
				:id="`miuno-panel-page-${activeAgentPage.id}`"
				role="tabpanel"
				:aria-labelledby="`miuno-panel-tab-${activeAgentPage.id}`"
				:class="[$style.body, $style.agentBody]"
			>
				<MkShellAgent v-if="expanded"/>
			</div>

			<div
				v-else-if="activeBrowserPage"
				:id="`miuno-panel-page-${activeBrowserPage.id}`"
				role="tabpanel"
				:aria-labelledby="`miuno-panel-tab-${activeBrowserPage.id}`"
				:class="[$style.body, $style.browserBody]"
			>
				<MkShellBrowser
					v-if="expanded"
					:key="activeBrowserPage.id"
					:url="activeBrowserPage.url"
					@update:url="emit('updatePageUrl', activeBrowserPage.id, $event)"
				/>
			</div>

			<div
				v-else
				:id="activeBlankPage ? `miuno-panel-page-${activeBlankPage.id}` : undefined"
				:role="activeBlankPage ? 'tabpanel' : undefined"
				:aria-labelledby="activeBlankPage ? `miuno-panel-tab-${activeBlankPage.id}` : undefined"
				:class="[$style.body, $style.empty]"
			>
				<div>{{ activeBlankPage ? i18n.ts._pages.newPage : i18n.ts.add }}</div>
				<div class="_buttons">
					<button class="_borderButton" @click="chooseFeature('widgets')">{{ i18n.ts.widgets }}</button>
					<button class="_borderButton" @click="chooseFeature('agent')">{{ i18n.ts.agent }}</button>
					<button class="_borderButton" @click="chooseFeature('browser')">{{ i18n.ts.browser }}</button>
				</div>
			</div>

			<div v-if="!docked" ref="popupHostEl" :class="$style.popupHost"></div>
			</div>
			<div v-if="docked" :class="$style.resizer" @pointerdown="onResizeStart" @pointermove="onResizeMove"></div>
		</component>
	</Transition>
</template>

<script lang="ts" setup>
import MkTopBar from '@/components/MkTopBar.vue';
import { computed, onBeforeUnmount, onMounted, useTemplateRef, watch } from 'vue';
import XWidgets from '@/ui/_common_/widgets.vue';
import MkShellBrowser from '@/components/global/MkShellBrowser.vue';
import MkShellAgent from '@/components/global/MkShellAgent.vue';
import * as os from '@/os.js';
import { i18n } from '@/i18n.js';
import { prefer } from '@/preferences.js';
import type { ShellPanelPage, ShellPanelPageType } from '@/di.js';

const props = defineProps<{
	docked: boolean;
	available: boolean;
	expanded: boolean;
	pages: ShellPanelPage[];
	activePageId: string;
	width: number;
	maxWidth: number;
	mobile: boolean;
}>();

const emit = defineEmits<{
	(ev: 'activatePage', id: string): void;
	(ev: 'closePage', id: string): void;
	(ev: 'addPage', type?: ShellPanelPageType): void;
	(ev: 'setPageType', id: string, type: ShellPanelPageType): void;
	(ev: 'updatePageUrl', id: string, url: string): void;
	(ev: 'update:width', value: number): void;
	(ev: 'close'): void;
	(ev: 'closed'): void;
}>();

const panelEl = useTemplateRef<HTMLElement>('panelEl');
const popupHostEl = useTemplateRef('popupHostEl');

let releasePopupPortalHost: (() => void) | null = null;

function openNativeDialog(): void {
	const el = panelEl.value;
	if (props.docked || !(el instanceof HTMLDialogElement) || el.open || !el.isConnected || !(props.available && props.expanded)) return;
	el.showModal();
	if (popupHostEl.value != null) {
		releasePopupPortalHost = os.pushPopupPortalTarget(popupHostEl.value);
	}
}

function closeNativeDialog(): void {
	const el = panelEl.value;
	if (!props.docked && el instanceof HTMLDialogElement && el.open) {
		el.close();
	}
	releasePopupPortalHost?.();
	releasePopupPortalHost = null;
}

function onAfterLeave(): void {
	closeNativeDialog();
	emit('closed');
}

function onNativeCancel(ev: Event): void {
	if (props.docked) return;
	ev.preventDefault();
	const focused = window.document.activeElement;
	if (focused instanceof HTMLElement && focused.closest('textarea, input, [contenteditable="true"]') != null) return;
	emit('close');
}

function onDrawerClick(ev: MouseEvent): void {
	if (props.docked || ev.target !== ev.currentTarget) return;
	emit('close');
}

const activePage = computed(() => props.pages.find(page => page.id === props.activePageId) ?? null);

const activeWidgetsPage = computed(() => {
	const page = activePage.value;
	return page?.type === 'widgets' ? page : null;
});

const activeAgentPage = computed(() => {
	const page = activePage.value;
	return page?.type === 'agent' ? page : null;
});

const activeBrowserPage = computed(() => {
	const page = activePage.value;
	return page?.type === 'browser' ? page : null;
});

const activeBlankPage = computed(() => {
	const page = activePage.value;
	return page?.type === 'blank' ? page : null;
});

function chooseFeature(type: ShellPanelPageType): void {
	const blank = activeBlankPage.value;
	if (blank != null) {
		emit('setPageType', blank.id, type);
	} else {
		emit('addPage', type);
	}
}

function pageIcon(page: ShellPanelPage): string {
	if (page.type === 'blank') return 'ti ti-file';
	if (page.type === 'widgets') return 'ti ti-apps';
	if (page.type === 'agent') return 'ti ti-robot';
	return 'ti ti-world';
}

const clampedWidth = computed(() => Math.min(Math.max(props.width, 320), props.maxWidth));

const panelStyle = computed(() => {
	if (props.docked) return { width: `${clampedWidth.value}px` };
	if (props.mobile) return undefined;
	return { width: `min(${clampedWidth.value}px, 90vw)` };
});

function pageLabel(page: ShellPanelPage): string {
	if (page.type === 'blank') return i18n.ts._pages.newPage;
	if (page.type === 'widgets') return i18n.ts.widgets;
	if (page.type === 'agent') return i18n.ts.agent;
	if (page.url != null) {
		try {
			return new URL(page.url).hostname;
		} catch {
			// Use the generic label below.
		}
	}
	return i18n.ts.browser;
}

let resizeOrigin = 0;

function onResizeStart(ev: PointerEvent): void {
	if (ev.button !== 0 || !ev.isPrimary || !(ev.currentTarget instanceof HTMLElement)) return;
	ev.preventDefault();
	ev.currentTarget.setPointerCapture(ev.pointerId);
	resizeOrigin = clampedWidth.value + ev.clientX;
}

function onResizeMove(ev: PointerEvent): void {
	if (!ev.isPrimary || !(ev.currentTarget instanceof HTMLElement) || !ev.currentTarget.hasPointerCapture(ev.pointerId)) return;
	emit('update:width', Math.min(Math.max(resizeOrigin - ev.clientX, 320), props.maxWidth));
}

function onWindowKeydown(ev: KeyboardEvent): void {
	if (!props.docked || !props.available || !props.expanded || ev.key !== 'Tab') return;

	const root = panelEl.value;
	if (!root) return;

	const focusables = Array.from(root.querySelectorAll<HTMLElement>('a[href], button:not([disabled]), textarea, input, select, [tabindex]:not([tabindex="-1"])'))
		.filter(el => el.offsetParent !== null);

	if (focusables.length === 0) {
		ev.preventDefault();
		root.focus();
		return;
	}

	const first = focusables[0];
	const last = focusables[focusables.length - 1];
	const active = window.document.activeElement;

	if (ev.shiftKey && (active === first || active === root)) {
		ev.preventDefault();
		last.focus();
	} else if (!ev.shiftKey && active === last) {
		ev.preventDefault();
		first.focus();
	}
}

watch(() => props.expanded && props.available && !props.docked, (open) => {
	if (open) openNativeDialog();
}, { flush: 'post' });

watch(() => props.docked, (docked) => {
	if (docked) closeNativeDialog();
});

onMounted(() => {
	openNativeDialog();
	window.addEventListener('keydown', onWindowKeydown);
});

onBeforeUnmount(() => {
	closeNativeDialog();
	window.removeEventListener('keydown', onWindowKeydown);
});
</script>

<style lang="scss" module>
.surface {
	display: flex;
	flex-direction: column;
	height: 100%;
	min-height: 0;
	overflow: clip;
	background: var(--MI-paper), var(--MI_THEME-navBg);
	color: var(--MI_THEME-fg);
	outline: none;
}

.docked {
	position: relative;
	flex: 0 0 auto;
	height: 100%;
	overflow: visible;

	> .surface {
		background: var(--MI-shellSidebarBg, var(--MI-paper), var(--MI_THEME-navBg));
	}

	.tabs {
		--shell-tab-fg: var(--MI_THEME-navFg);
		background: transparent;
		box-shadow: none;
		color: var(--shell-tab-fg);
		-webkit-backdrop-filter: none;
		backdrop-filter: none;
	}

	.body {
		padding: 8px;
		scrollbar-width: thin;
		scrollbar-color: var(--MI_THEME-scrollbarHandle) transparent;
	}
}

.drawer {
	position: fixed;
	inset: 0;
	width: 100%;
	height: 100%;
	max-width: none;
	max-height: none;
	margin: 0;
	padding: 0;
	border: 0;
	background: transparent;
	color: inherit;
	font: inherit;
	overflow: visible;

	&:not([open]) {
		display: none;
	}

	&::backdrop {
		background: var(--MI_THEME-modalBg);
	}

	> .surface {
		position: fixed;
		inset: var(--MI-shellGap) var(--MI-shellGap) var(--MI-shellGap) auto;
		z-index: 1002;
		height: auto;
		border-radius: var(--MI-shellRadius);
		max-width: 90vw;
		box-shadow: var(--MI-shellShadow);
	}
}

.mobile {
	> .surface {
		inset:
			max(var(--MI-shellGap), env(safe-area-inset-top, 0px))
			max(var(--MI-shellGap), env(safe-area-inset-right, 0px))
			max(var(--MI-shellGap), env(safe-area-inset-bottom, 0px))
			auto;
		width: min(420px, 90vw);
		max-width: none;
		border-radius: var(--MI-shellRadius);
		box-shadow: 0 0 0 1px var(--MI_THEME-divider), var(--MI-shellShadow);
	}

	.tabs {
		--shell-tab-fg: var(--MI_THEME-navFg);
		background: transparent;
		box-shadow: none;
		-webkit-backdrop-filter: none;
		backdrop-filter: none;
		border-radius: inherit;
		border-bottom-left-radius: 0;
		border-bottom-right-radius: 0;
	}

	.tabWrap {
		height: 34px;
		padding: 0 10px;
		border-radius: 10px;
		color: color-mix(in srgb, var(--shell-tab-fg) 70%, transparent);

		&:hover {
			background: var(--MI_THEME-panelHighlight);
		}

		&.tabWrapActive {
			background: var(--MI-softAccentBg);
			color: var(--MI_THEME-accent);
			box-shadow: inset 0 0 0 1px var(--MI-softAccentBorder);
		}
	}

	.action {
		width: 36px;
		height: 36px;
	}

	.tabClose {
		width: 26px;
		height: 26px;
	}

	.body {
		padding: 12px;
		padding-bottom: max(12px, env(safe-area-inset-bottom, 0px));
		scrollbar-width: none;
	}

	.browserBody,
	.agentBody {
		padding: 10px;
		padding-bottom: max(10px, env(safe-area-inset-bottom, 0px));
	}
}

.popupHost {
	position: fixed;
	inset: 0;
	z-index: 2147483647;
	pointer-events: none;
}

:where(.popupHost > *) {
	pointer-events: auto;
}

.drawerEnterActive,
.drawerLeaveActive {
	> .surface {
		transition: transform 220ms ease-out, opacity 220ms ease-out;
	}

	&::backdrop {
		transition: opacity 220ms ease-out;
	}
}

.drawerEnterFrom,
.drawerLeaveTo {
	> .surface {
		transform: translateX(calc(100% + var(--MI-shellGap)));
		opacity: 0;
	}

	&::backdrop {
		opacity: 0;
	}
}

.tabs {
	--shell-tab-fg: var(--MI_THEME-pageHeaderFg);
	border-radius: inherit;
	border-bottom-left-radius: 0;
	border-bottom-right-radius: 0;
}

.tabScroll {
	display: flex;
	flex: 1;
	align-items: center;
	gap: 4px;
	min-width: 0;
	overflow-x: auto;
	scrollbar-width: none;

	&::-webkit-scrollbar {
		display: none;
	}
}

.tabWrap {
	display: inline-flex;
	flex-shrink: 0;
	align-items: center;
	height: var(--height);
	padding: 0 var(--tab-padding);
	// Safari 16.4–16.5 can crash when color mixes currentColor.
	color: color-mix(in srgb, var(--shell-tab-fg) 70%, transparent);

	&:hover, &.tabWrapActive {
		color: inherit;
	}

	&.tabWrapActive {
		background: linear-gradient(currentColor, currentColor) center bottom / calc(100% - 2 * var(--tab-padding)) 1px no-repeat;
	}
}

.tab {
	display: inline-flex;
	align-items: center;
	gap: 6px;
	max-width: 140px;
	height: 100%;
	color: inherit;
	white-space: nowrap;
}

.tabLabel {
	overflow: hidden;
	text-overflow: ellipsis;
}

.tabClose {
	display: none;
	align-items: center;
	justify-content: center;
	width: 22px;
	height: 22px;
	margin-left: 2px;
	border-radius: 6px;
	color: inherit;
	font-size: 0.85em;

	.tabWrap:hover &,
	.tabWrapActive & {
		display: flex;
	}

	&:hover {
		background: color-mix(in srgb, var(--MI_THEME-fg) 12%, transparent);
	}
}

.action {
	display: flex;
	flex-shrink: 0;
	align-items: center;
	justify-content: center;
	width: 32px;
	height: 32px;
	border-radius: var(--MI-radiusControl);
	color: color-mix(in srgb, var(--MI_THEME-fg) 60%, transparent);

	&:hover {
		background: var(--MI_THEME-panelHighlight);
		color: var(--MI_THEME-fg);
	}
}

.body {
	flex: 1;
	min-height: 0;
	padding: 16px;
	overflow: auto;
	overscroll-behavior: contain;
}

.browserBody {
	display: flex;
	flex-direction: column;
	padding: 12px;
	overflow: hidden;
}

.agentBody {
	display: flex;
	flex-direction: column;
	padding: 12px;
	overflow: hidden;
}

.empty {
	display: flex;
	flex-direction: column;
	align-items: center;
	justify-content: center;
	gap: 12px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 55%, transparent);
	text-align: center;
}

.resizer {
	position: absolute;
	top: 0;
	right: 100%;
	z-index: 2;
	width: var(--MI-shellGap);
	height: 100%;
	cursor: col-resize;
	touch-action: none;
	user-select: none;

	&:hover::after,
	&:active::after {
		content: "";
		position: absolute;
		inset: 12px 3px;
		border-radius: 2px;
		background: var(--MI_THEME-accent);
	}
}

@media (prefers-reduced-motion: reduce) {
	.drawerEnterActive,
	.drawerLeaveActive {
		> .surface,
		&::backdrop {
			transition: none;
		}
	}
}
</style>
