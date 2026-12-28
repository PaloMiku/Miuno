<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="[$style.root, { [$style.iconOnly]: iconOnly, [$style.drawer]: props.asDrawer }]">
	<div :class="$style.body">
		<div :class="$style.top">
			<button v-tooltip.noDelay.right="instance.name ?? i18n.ts.instance" class="_button" :class="$style.instance" :aria-label="instance.name ?? i18n.ts.instance" @click="openInstanceMenu">
				<img :src="instance.iconUrl || MIUNO_SYMBOL_URL" alt="" :class="$style.instanceIcon" style="view-transition-name: navbar-serverIcon;"/>
			</button>
			<div :class="$style.tools">
				<button v-tooltip.noDelay.right="i18n.ts.realtimeMode" class="_button" :class="[$style.toolButton, store.r.realtimeMode.value ? $style.on : null]" :aria-label="i18n.ts.realtimeMode" :aria-pressed="store.r.realtimeMode.value" @click="toggleRealtimeMode">
					<i v-if="store.r.realtimeMode.value" class="ti ti-bolt ti-fw"></i>
					<i v-else class="ti ti-bolt-off ti-fw"></i>
				</button>
				<button v-if="!forceIconOnly && prefer.r.showNavbarSubButtons.value" v-tooltip.noDelay.right="i18n.ts.navbar" class="_button" :class="$style.toolButton" :aria-label="i18n.ts.navbar" @click="menuEdit">
					<i class="ti ti-settings-2 ti-fw"></i>
				</button>
				<button v-if="!props.asDrawer && !forceIconOnly" v-tooltip.noDelay.right="iconOnly ? i18n.ts._menuDisplay.sideFull : i18n.ts._menuDisplay.sideIcon" class="_button" :class="$style.toolButton" :aria-label="iconOnly ? i18n.ts._menuDisplay.sideFull : i18n.ts._menuDisplay.sideIcon" :aria-expanded="!iconOnly" @click="toggleIconOnly">
					<i :class="iconOnly ? 'ti ti-layout-sidebar-left-expand' : 'ti ti-layout-sidebar-left-collapse'"></i>
				</button>
			</div>
		</div>
		<div :class="$style.middle">
			<MkA v-tooltip.noDelay.right="i18n.ts.timeline" :class="$style.item" :activeClass="$style.active" to="/" exact>
				<i :class="$style.itemIcon" class="ti ti-home ti-fw" style="view-transition-name: navbar-homeIcon;"></i><span :class="$style.itemText">{{ i18n.ts.timeline }}</span>
			</MkA>
			<template v-for="item in prefer.r.menu.value">
				<div v-if="item === '-'" :class="$style.divider"></div>
				<component
					:is="navbarItemDef[item].to ? 'MkA' : 'button'"
					v-else-if="isNavbarItemVisible(item)"
					v-tooltip.noDelay.right="navbarItemDef[item].title"
					class="_button"
					:class="[$style.item]"
					:activeClass="$style.active"
					:to="navbarItemDef[item].to"
					v-on="navbarItemDef[item].action ? { click: navbarItemDef[item].action } : {}"
				>
					<i class="ti-fw" :class="[$style.itemIcon, navbarItemDef[item].icon]" :style="{ viewTransitionName: 'navbar-item-' + item }"></i><span :class="$style.itemText">{{ navbarItemDef[item].title }}</span>
					<span v-if="navbarItemDef[item].indicated" :class="$style.itemIndicator" class="_blink">
						<span v-if="navbarItemDef[item].indicateValue" class="_indicateCounter" :class="$style.itemIndicateValueIcon">{{ navbarItemDef[item].indicateValue }}</span>
						<i v-else class="_indicatorCircle"></i>
					</span>
				</component>
			</template>
			<div :class="$style.divider"></div>
			<MkA v-if="$i != null && ($i.isAdmin || $i.isModerator)" v-tooltip.noDelay.right="i18n.ts.controlPanel" :class="$style.item" :activeClass="$style.active" to="/admin">
				<i :class="$style.itemIcon" class="ti ti-dashboard ti-fw" style="view-transition-name: navbar-controlPanel;"></i><span :class="$style.itemText">{{ i18n.ts.controlPanel }}</span>
			</MkA>
			<button v-tooltip.noDelay.right="i18n.ts.more" class="_button" :class="$style.item" :aria-expanded="moreExpanded" @click="toggleMore">
				<i :class="$style.itemIcon" class="ti ti-grid-dots ti-fw" style="view-transition-name: navbar-more;"></i><span :class="$style.itemText">{{ i18n.ts.more }}</span>
				<i v-if="!iconOnly" :class="[$style.moreChevron, { [$style.moreChevronOpen]: moreExpanded }]" class="ti ti-chevron-down"></i>
				<span v-if="otherMenuItemIndicated" :class="$style.itemIndicator" class="_blink"><i class="_indicatorCircle"></i></span>
			</button>
			<template v-if="moreExpanded">
				<component
					:is="navbarItemDef[item].to ? 'MkA' : 'button'"
					v-for="item in moreMenuItems"
					:key="item"
					v-tooltip.noDelay.right="navbarItemDef[item].title"
					class="_button"
					:class="[$style.item, $style.subItem]"
					:activeClass="$style.active"
					:to="navbarItemDef[item].to"
					@click="onMoreItemClick(item, $event)"
				>
					<i class="ti-fw" :class="[$style.itemIcon, navbarItemDef[item].icon]" :style="{ viewTransitionName: 'navbar-item-' + item }"></i><span :class="$style.itemText">{{ navbarItemDef[item].title }}</span>
					<span v-if="navbarItemDef[item].indicated" :class="$style.itemIndicator" class="_blink">
						<span v-if="navbarItemDef[item].indicateValue" class="_indicateCounter" :class="$style.itemIndicateValueIcon">{{ navbarItemDef[item].indicateValue }}</span>
						<i v-else class="_indicatorCircle"></i>
					</span>
				</component>
			</template>
			<MkA v-tooltip.noDelay.right="i18n.ts.settings" :class="$style.item" :activeClass="$style.active" to="/settings">
				<i :class="$style.itemIcon" class="ti ti-settings ti-fw" style="view-transition-name: navbar-settings;"></i><span :class="$style.itemText">{{ i18n.ts.settings }}</span>
			</MkA>
		</div>
		<div :class="$style.bottom">
			<button v-tooltip.noDelay.right="i18n.ts.note" class="_button" :class="[$style.post]" data-testid="open-post-form" @click="() => { os.post(); }">
				<i class="ti ti-pencil ti-fw" :class="$style.postIcon"></i><span :class="$style.postText">{{ i18n.ts.note }}</span>
			</button>
			<button v-if="$i != null" v-tooltip.noDelay.right="`${i18n.ts.account}: @${$i.username}`" class="_button" :class="[$style.account]" @click="openAccountMenu">
				<MkAvatar :user="$i" :class="$style.avatar" style="view-transition-name: navbar-avatar;"/><MkAcct class="_nowrap" :class="$style.acct" :user="$i"/>
				<span v-if="$i.hasPendingReceivedFollowRequest" :class="$style.itemIndicator" class="_blink"><i class="_indicatorCircle"></i></span>
			</button>
		</div>
	</div>
</div>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { openInstanceMenu } from './common.js';
import { MIUNO_SYMBOL_URL } from '@@/js/brand.js';
import * as os from '@/os.js';
import { isNavbarItemVisible, navbarItemDef, isMoreMenuItem } from '@/navbar.js';
import { store } from '@/store.js';
import { i18n } from '@/i18n.js';
import { instance } from '@/instance.js';
import { useRouter } from '@/router.js';
import { prefer } from '@/preferences.js';
import { getAccountMenu } from '@/accounts.js';
import { $i } from '@/i.js';

const router = useRouter();

const props = defineProps<{
	asDrawer?: boolean;
}>();

const forceIconOnly = ref(!props.asDrawer && window.innerWidth <= 1279);
const iconOnly = computed(() => {
	return !props.asDrawer && (forceIconOnly.value || (store.r.menuDisplay.value === 'sideIcon'));
});

const moreExpanded = ref(false);

const moreMenuItems = computed(() => {
	const items: string[] = [];
	for (const def in navbarItemDef) {
		if (!isMoreMenuItem(def)) continue;
		if (prefer.r.menu.value.includes(def)) continue;
		items.push(def);
	}
	return items;
});

const otherMenuItemIndicated = computed(() => {
	for (const def in navbarItemDef) {
		if (!isMoreMenuItem(def)) continue;
		if (prefer.r.menu.value.includes(def)) continue;
		if (navbarItemDef[def].indicated) return true;
	}
	return false;
});

function calcViewState() {
	forceIconOnly.value = window.innerWidth <= 1279;
}

onMounted(() => {
	window.addEventListener('resize', calcViewState);
});

onBeforeUnmount(() => {
	window.removeEventListener('resize', calcViewState);
});

watch(store.r.menuDisplay, () => {
	calcViewState();
});

function toggleIconOnly() {
	if (window.document.startViewTransition && prefer.s.animation) {
		window.document.startViewTransition(() => {
			store.set('menuDisplay', iconOnly.value ? 'sideFull' : 'sideIcon');
		});
	} else {
		store.set('menuDisplay', iconOnly.value ? 'sideFull' : 'sideIcon');
	}
}

function toggleRealtimeMode(ev: PointerEvent) {
	os.popupMenu([{
		type: 'label',
		text: i18n.ts.realtimeMode,
	}, {
		text: store.s.realtimeMode ? i18n.ts.turnItOff : i18n.ts.turnItOn,
		icon: store.s.realtimeMode ? 'ti ti-bolt-off' : 'ti ti-bolt',
		action: () => {
			store.set('realtimeMode', !store.s.realtimeMode);
			window.location.reload();
		},
	}], ev.currentTarget ?? ev.target);
}

async function openAccountMenu(ev: PointerEvent) {
	const menuItems = await getAccountMenu({
		withExtraOperation: true,
	});

	os.popupMenu(menuItems, ev.currentTarget ?? ev.target);
}

function toggleMore() {
	moreExpanded.value = !moreExpanded.value;
}

function onMoreItemClick(key: string, ev: MouseEvent) {
	const def = navbarItemDef[key];
	if (def.action) {
		def.action(ev as PointerEvent);
	} else {
		moreExpanded.value = false;
	}
}

function menuEdit() {
	router.push('/settings/navbar');
}
</script>

<style lang="scss" module>
.root {
	--nav-width: 220px;
	--nav-icon-only-width: 72px;
	--nav-bg-transparent: color(from var(--MI_THEME-navBg) srgb r g b / 0.5);

	flex: 0 0 var(--nav-width);
	width: var(--nav-width);
	box-sizing: border-box;
}

.body {
	position: relative;
	width: var(--nav-icon-only-width);
	height: 100%;
	box-sizing: border-box;
	overflow: auto;
	overflow-x: clip;
	overscroll-behavior: contain;
	scrollbar-width: none;
	-ms-overflow-style: none;
	background: var(--MI-shellSidebarBg, var(--MI-paper), var(--MI_THEME-navBg));
	contain: strict;

	/* 画面が縦に長い、設置している項目数が少ないなどの環境においても確実にbottomを最下部に表示するため */
	display: flex;
	flex-direction: column;

	&::-webkit-scrollbar {
		display: none;
	}
}

.top {
	flex-shrink: 0;
	direction: ltr;

	/* 疑似progressive blur */
	&::before {
		position: absolute;
		z-index: -1;
		inset: 0;
		content: "";
		backdrop-filter: blur(8px);
		mask-image: linear-gradient(
			to top,
			rgb(0 0 0 / 0%) 0%,
			rgb(0 0 0 / 4.9%) 7.75%,
			rgb(0 0 0 / 10.4%) 11.25%,
			rgb(0 0 0 / 45%) 23.55%,
			rgb(0 0 0 / 55%) 26.45%,
			rgb(0 0 0 / 89.6%) 38.75%,
			rgb(0 0 0 / 95.1%) 42.25%,
			rgb(0 0 0 / 100%) 50%
		);
	}

	&::after {
		position: absolute;
		z-index: -1;
		inset: 0;
		bottom: 25%;
		content: "";
		backdrop-filter: blur(16px);
		mask-image: linear-gradient(
			to top,
			rgb(0 0 0 / 0%) 0%,
			rgb(0 0 0 / 4.9%) 15.5%,
			rgb(0 0 0 / 10.4%) 22.5%,
			rgb(0 0 0 / 45%) 47.1%,
			rgb(0 0 0 / 55%) 52.9%,
			rgb(0 0 0 / 89.6%) 77.5%,
			rgb(0 0 0 / 95.1%) 91.9%,
			rgb(0 0 0 / 100%) 100%
		);
	}
}

.tools {
	display: flex;
	align-items: center;
	gap: 2px;
	margin-left: auto;
}

.toolButton {
	display: inline-flex;
	align-items: center;
	justify-content: center;
	width: 28px;
	height: 28px;
	border-radius: 6px;
	font-size: 14px;
	color: var(--MI_THEME-navFg);

	&:hover {
		background: color-mix(in srgb, var(--MI_THEME-fg) 5%, transparent);
	}

	&:focus-visible {
		outline: 2px solid var(--MI_THEME-focus);
		outline-offset: -2px;
	}

	&.on {
		color: var(--MI_THEME-accent);
		background: color-mix(in srgb, var(--MI_THEME-accent) 9%, transparent);
	}
}

.middle {
	flex: 1;
	direction: ltr;
}

.bottom {
	flex-shrink: 0;
	direction: ltr;

	/* 疑似progressive blur */
	&::before {
		position: absolute;
		z-index: -1;
		inset: -30px 0 0 0;
		content: "";
		backdrop-filter: blur(8px);
		mask-image: linear-gradient(
			to bottom,
			rgb(0 0 0 / 0%) 0%,
			rgb(0 0 0 / 4.9%) 7.75%,
			rgb(0 0 0 / 10.4%) 11.25%,
			rgb(0 0 0 / 45%) 23.55%,
			rgb(0 0 0 / 55%) 26.45%,
			rgb(0 0 0 / 89.6%) 38.75%,
			rgb(0 0 0 / 95.1%) 42.25%,
			rgb(0 0 0 / 100%) 50%
		);
		pointer-events: none;
	}

	&::after {
		position: absolute;
		z-index: -1;
		inset: 0;
		top: 25%;
		content: "";
		backdrop-filter: blur(16px);
		mask-image: linear-gradient(
			to bottom,
			rgb(0 0 0 / 0%) 0%,
			rgb(0 0 0 / 4.9%) 15.5%,
			rgb(0 0 0 / 10.4%) 22.5%,
			rgb(0 0 0 / 45%) 47.1%,
			rgb(0 0 0 / 55%) 52.9%,
			rgb(0 0 0 / 89.6%) 77.5%,
			rgb(0 0 0 / 95.1%) 91.9%,
			rgb(0 0 0 / 100%) 100%
		);
	}
}

.root:not(.iconOnly) {
	--nav-row-height: 34px;

	&.drawer {
		--nav-row-height: 36px;
	}

	.body {
		width: var(--nav-width);
	}

	.top {
		--top-height: 48px;

		position: sticky;
		top: 0;
		z-index: 1;
		display: flex;
		align-items: center;
		height: var(--top-height);
		padding: 0 10px;
	}

	.instance {
		display: flex;
		align-items: center;
		padding: 0 5px;
		height: 30px;
		border-radius: 6px;

		&:hover {
			background: color-mix(in srgb, var(--MI_THEME-fg) 5%, transparent);
		}
	}

	.instance::after {
		content: "";
		width: 52px;
		height: 28px;
		background: var(--MI-newYearLanterns, url('./miuno-cat.svg') center / contain no-repeat);
	}

	.tools {
		gap: 4px;
	}

	.instanceIcon {
		display: inline-block;
		width: 26px;
		aspect-ratio: 1;
		border-radius: 6px;
	}

	.bottom {
		position: sticky;
		bottom: 0;
		padding: 8px 0;
	}

	.post {
		position: relative;
		display: block;
		width: 100%;
		height: var(--nav-row-height);
		font-size: 13px;
		color: var(--MI_THEME-fgOnAccent);
		font-weight: bold;
		text-align: left;

		&::before {
			content: "";
			display: block;
			width: calc(100% - 20px);
			height: 100%;
			margin: auto;
			position: absolute;
			top: 0;
			left: 0;
			right: 0;
			bottom: 0;
			border-radius: 8px;
			background: linear-gradient(90deg, var(--MI_THEME-buttonGradateA), var(--MI_THEME-buttonGradateB));
		}

		&:focus-visible {
			outline: none;

			&::before {
				outline: 2px solid var(--MI_THEME-fgOnAccent);
				outline-offset: -4px;
			}
		}

		&:hover, &.active {
			&::before {
				background: hsl(from var(--MI_THEME-accent) h s calc(l + 10));
			}
		}
	}

	.postIcon {
		position: relative;
		margin-left: 22px;
		margin-right: 8px;
		width: 16px;
		font-size: 16px;
	}

	.postText {
		position: relative;
	}

	.account {
		position: relative;
		display: flex;
		align-items: center;
		padding: 10px 22px 6px;
		font-size: 14px;
		width: 100%;
		text-align: left;
		box-sizing: border-box;
		overflow: clip;

		&:focus-visible {
			outline: none;

			> .avatar {
				box-shadow: 0 0 0 4px var(--MI_THEME-focus);
			}
		}
	}

	.avatar {
		display: block;
		flex-shrink: 0;
		position: relative;
		width: 32px;
		aspect-ratio: 1;
		margin-right: 8px;
	}

	.acct {
		display: block;
		flex-shrink: 1;
		padding-right: 8px;
	}

	.divider {
		margin: 8px 22px;
		border-top: solid 0.5px var(--MI_THEME-divider);
	}

	.item {
		position: relative;
		display: flex;
		align-items: center;
		gap: 10px;
		height: var(--nav-row-height);
		margin: 0 10px 1px;
		padding: 0 12px;
		border-radius: 8px;
		white-space: nowrap;
		width: calc(100% - 20px);
		text-align: left;
		box-sizing: border-box;
		color: var(--MI_THEME-navFg);

		&:hover {
			text-decoration: none;
			background: color-mix(in srgb, var(--MI_THEME-fg) 5%, transparent);
		}

		&:focus-visible {
			outline: 2px solid var(--MI_THEME-focus);
			outline-offset: -2px;
		}

		&.active {
			color: var(--MI_THEME-fg);
			background: color-mix(in srgb, var(--MI_THEME-panel) 85%, transparent);
			box-shadow: inset 0 0 0 0.5px var(--MI_THEME-divider), 0 1px 3px var(--MI_THEME-shadow);
		}
	}

	.itemIcon {
		flex-shrink: 0;
		width: 16px;
		font-size: 16px;
		// Safari 16.4–16.5 can crash when color mixes currentColor.
		color: inherit;
		opacity: 0.75;
	}

	.itemIndicator {
		position: absolute;
		top: 0;
		left: 24px;
		color: var(--MI_THEME-navIndicator);
		font-size: 8px;

		&:has(.itemIndicateValueIcon) {
			animation: none;
			top: 50%;
			left: auto;
			right: 10px;
			font-size: 10px;
			transform: translateY(-50%);
		}
	}

	.itemText {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		font-size: 13px;
	}

	.moreChevron {
		flex-shrink: 0;
		margin-left: auto;
		font-size: 11px;
		opacity: 0.6;
		transition: transform 0.15s ease;
	}

	.moreChevronOpen {
		transform: rotate(180deg);
	}

	.subItem {
		padding-left: 28px;
	}
}

.root.iconOnly {
	flex: 0 0 var(--nav-icon-only-width);
	width: var(--nav-icon-only-width);

	.body {
		width: var(--nav-icon-only-width);
	}

	.top {
		position: sticky;
		top: 0;
		z-index: 1;
		padding: 8px 0;
	}

	.instance {
		display: block;
		text-align: center;
		width: 100%;

		&:focus-visible {
			outline: none;

			> .instanceIcon {
				outline: 2px solid var(--MI_THEME-focus);
				outline-offset: 2px;
			}
		}
	}

	.instanceIcon {
		display: inline-block;
		width: 26px;
		aspect-ratio: 1;
		border-radius: 8px;
	}

	.tools {
		flex-direction: column;
		margin: 2px 0 0;
	}

	.toolButton {
		width: 36px;
		height: 34px;
		border-radius: 8px;
	}

	.bottom {
		position: sticky;
		bottom: 0;
		padding: 8px 0;
	}

	.post {
		display: block;
		position: relative;
		width: 100%;
		height: 34px;
		text-align: center;

		&::before {
			content: "";
			display: block;
			position: absolute;
			top: 0;
			left: 0;
			right: 0;
			bottom: 0;
			margin: auto;
			width: 36px;
			aspect-ratio: 1/1;
			border-radius: 8px;
			background: linear-gradient(90deg, var(--MI_THEME-buttonGradateA), var(--MI_THEME-buttonGradateB));
		}

		&:focus-visible {
			outline: none;

			&::before {
				outline: 2px solid var(--MI_THEME-fgOnAccent);
				outline-offset: -4px;
			}
		}

		&:hover, &.active {
			&::before {
				background: hsl(from var(--MI_THEME-accent) h s calc(l + 10));
			}
		}
	}

	.postIcon {
		position: relative;
		color: var(--MI_THEME-fgOnAccent);
	}

	.postText {
		display: none;
	}

	.account {
		position: relative;
		display: block;
		text-align: center;
		padding: 8px 0;
		width: 100%;
		overflow: clip;

		&:focus-visible {
			outline: none;

			> .avatar {
				box-shadow: 0 0 0 4px var(--MI_THEME-focus);
			}
		}
	}

	.avatar {
		display: inline-block;
		width: 26px;
		aspect-ratio: 1;
	}

	.acct {
		display: none;
	}

	.divider {
		margin: 8px auto;
		width: calc(100% - 32px);
		border-top: solid 0.5px var(--MI_THEME-divider);
	}

	.item {
		display: flex;
		position: relative;
		align-items: center;
		justify-content: center;
		height: 34px;
		width: 36px;
		margin: 0 auto 1px;
		border-radius: 8px;
		color: var(--MI_THEME-navFg);

		&:focus-visible {
			outline: 2px solid var(--MI_THEME-focus);
			outline-offset: -2px;
		}

		&:hover {
			text-decoration: none;
			background: color-mix(in srgb, var(--MI_THEME-fg) 5%, transparent);
		}

		&.active {
			color: var(--MI_THEME-fg);
			background: color-mix(in srgb, var(--MI_THEME-panel) 85%, transparent);
			box-shadow: inset 0 0 0 0.5px var(--MI_THEME-divider), 0 1px 3px var(--MI_THEME-shadow);
		}
	}

	.itemIcon {
		font-size: 16px;
		opacity: 0.75;
	}

	.itemText {
		display: none;
	}

	.itemIndicator {
		position: absolute;
		top: 6px;
		left: 24px;
		color: var(--MI_THEME-navIndicator);
		font-size: 8px;

		&:has(.itemIndicateValueIcon) {
			animation: none;
			top: 50%;
			left: auto;
			right: 4px;
			font-size: 10px;
			transform: translateY(-50%);
		}
	}
}
</style>
