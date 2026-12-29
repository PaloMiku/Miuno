<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div v-if="show" ref="el">
	<MkTopBar>
		<slot name="leading"></slot>
		<MkA v-if="pageMenu" v-tooltip.noDelay="pageMenu.title" :to="pageMenu.to" :aria-label="pageMenu.title" :class="$style.button">
			<i class="ti ti-menu-2"></i>
		</MkA>
		<div v-if="!thin_ && (narrow || deviceKind === 'smartphone') && props.displayMyAvatar && $i" class="_button" @click="openAccountMenu">
			<MkAvatar :class="$style.avatar" :user="$i"/>
		</div>

		<template v-if="pageMetadata">
			<component
				:is="titleClick ? 'button' : 'div'"
				v-if="!hideTitle"
				:type="titleClick ? 'button' : undefined"
				:class="[$style.titleContainer, { _button: titleClick, [$style.interactive]: titleClick }]"
				@click="onTitleClick"
			>
				<div v-if="pageMetadata.avatar" :class="$style.titleAvatarContainer">
					<MkAvatar :class="$style.titleAvatar" :user="pageMetadata.avatar" indicator/>
				</div>
				<i v-else-if="pageMetadata.icon" :class="[$style.titleIcon, pageMetadata.icon]"></i>

				<div :class="$style.title">
					<div :class="$style.titleLine">
						<template v-if="pageSection">
							<span :class="$style.sectionTitle">{{ pageSection.title }}</span>
							<span :class="$style.separator">/</span>
						</template>
						<MkUserName v-if="pageMetadata.userName" :user="pageMetadata.userName" :nowrap="true"/>
						<span v-else-if="pageMetadata.title" class="_nowrap">{{ pageMetadata.title }}</span>
						<template v-if="pageMetadata.subpageTitle">
							<span :class="$style.separator">/</span>
							<span :class="[$style.subpageTitle, '_nowrap']">{{ pageMetadata.subpageTitle }}</span>
						</template>
					</div>
					<div v-if="pageMetadata.subtitle" :class="$style.subtitle">
						{{ pageMetadata.subtitle }}
					</div>
				</div>
				<i v-if="titleClick" class="ti ti-chevron-down" :class="$style.chevron" aria-hidden="true"></i>
			</component>
			<button v-if="compact" class="_button" :class="$style.picker" aria-haspopup="menu" @click.stop="openTabs">
				<i v-if="activeTab?.icon ?? pageMetadata.icon" :class="activeTab?.icon ?? pageMetadata.icon"></i>
				<span class="_nowrap">{{ activeTab?.title ?? pageMetadata.title }}</span>
				<i class="ti ti-chevron-down"></i>
			</button>
			<XTabs v-else-if="hasTabs && (!narrow || hideTitle)" :showAllTitles="!narrow" :class="$style.tabs" :tab="tab" :tabs="tabs" :rootEl="el" @update:tab="key => emit('update:tab', key)" @tabClick="onTabClick"/>
		</template>
		<div v-if="compact || hasActions || hasShellPanelToggle" :class="$style.buttons">
			<template v-for="action in actions">
				<MkA v-if="action.to" v-tooltip.noDelay="action.text" :to="action.to" :aria-label="action.text" class="_button" :class="[$style.button, { [$style.highlighted]: action.highlighted }]" @touchstart="preventDrag"><i :class="action.icon"></i></MkA>
				<button v-else v-tooltip.noDelay="action.text" :aria-label="action.text" class="_button" :class="[$style.button, { [$style.highlighted]: action.highlighted }]" @click.stop="action.handler?.($event)" @touchstart="preventDrag"><i :class="action.icon"></i></button>
			</template>
			<button v-if="hasShellPanelToggle && !mobile" v-tooltip.noDelay="i18n.ts.widgets" class="_button" :class="[$style.button, { [$style.highlighted]: shellPanelExpanded }]" :aria-label="i18n.ts.widgets" :aria-expanded="shellPanelExpanded" @click.stop="shellPanel?.toggle()"><i class="ti ti-layout-sidebar-right-expand"></i></button>
		</div>

		<template v-if="!compact && narrow && !hideTitle && hasTabs" #lower>
			<XTabs :class="$style.tabs" :tab="tab" :tabs="tabs" :rootEl="el" @update:tab="key => emit('update:tab', key)" @tabClick="onTabClick"/>
		</template>
	</MkTopBar>
</div>
</template>

<script lang="ts">
import type { PageHeaderItem } from '@/types/page-header.js';
import type { PageMetadata } from '@/page.js';
import type { Tab } from './MkPageHeader.tabs.vue';

export type PageHeaderProps = {
	overridePageMetadata?: PageMetadata;
	tabs?: Tab[];
	tab?: string;
	actions?: PageHeaderItem[] | null;
	compactTabs?: boolean;
	thin?: boolean;
	hideTitle?: boolean;
	canOmitTitle?: boolean;
	displayMyAvatar?: boolean;
	titleClick?: (ev: MouseEvent) => void;
};
</script>

<script lang="ts" setup>
import { onMounted, onUnmounted, ref, inject, useTemplateRef, computed } from 'vue';
import { scrollToTop } from '@@/js/scroll.js';
import MkTopBar from '@/components/MkTopBar.vue';
import XTabs from './MkPageHeader.tabs.vue';
import { getAccountMenu } from '@/accounts.js';
import { deviceKind } from '@/utility/device-kind.js';
import { $i } from '@/i.js';
import { DI } from '@/di.js';
import { i18n } from '@/i18n.js';
import * as os from '@/os.js';

const props = withDefaults(defineProps<PageHeaderProps>(), {
	tabs: () => ([] as Tab[]),
});

const emit = defineEmits<{
	(ev: 'update:tab', key: string): void;
}>();

//const viewId = inject(DI.viewId);
const injectedPageMetadata = inject(DI.pageMetadata, ref(null));
const pageMetadata = computed(() => props.overridePageMetadata ?? injectedPageMetadata.value);
const pageMenu = inject(DI.pageMenu, null);
const pageSection = inject(DI.pageSection, null);
const shellPanel = inject(DI.shellPanel, null);
const hasShellPanelToggle = computed(() => shellPanel?.available.value ?? false);
const shellPanelExpanded = computed(() => shellPanel?.expanded.value ?? false);

const hideTitle = computed(() => inject('shouldOmitHeaderTitle', false) || props.hideTitle || (props.canOmitTitle && props.tabs.length > 0));
const thin_ = props.thin || inject('shouldHeaderThin', false);

const el = useTemplateRef('el');
const narrow = ref(false);
const hasTabs = computed(() => props.tabs.length > 0);
const mobile = computed(() => narrow.value || deviceKind === 'smartphone');
const compact = computed(() => props.compactTabs && hasTabs.value && mobile.value);
const activeTab = computed(() => props.tabs.find(t => t.key === props.tab));

function openTabs(ev: PointerEvent): void {
	os.popupMenu(props.tabs.map(t => ({
		icon: t.key === props.tab ? 'ti ti-check' : t.icon,
		text: t.title,
		action: () => {
			if (t.onClick) t.onClick(ev);
			else if (t.key === props.tab) top();
			else emit('update:tab', t.key);
		},
	})), ev.currentTarget ?? ev.target);
}

const hasActions = computed(() => props.actions && props.actions.length > 0);
const show = computed(() => {
	return pageMenu?.value != null || !hideTitle.value || hasTabs.value || hasActions.value || hasShellPanelToggle.value;
});

const preventDrag = (ev: TouchEvent) => {
	ev.stopPropagation();
};

const top = () => {
	if (el.value) {
		scrollToTop(el.value as HTMLElement, { behavior: 'smooth' });
	}
};

function onTitleClick(ev: MouseEvent): void {
	if (props.titleClick) {
		props.titleClick(ev);
	} else {
		top();
	}
}

async function openAccountMenu(ev: PointerEvent) {
	const menuItems = await getAccountMenu({
		withExtraOperation: true,
	});

	os.popupMenu(menuItems, ev.currentTarget ?? ev.target);
}

function onTabClick(): void {
	top();
}

let ro: ResizeObserver | null;

onMounted(() => {
	if (el.value && el.value.parentElement) {
		narrow.value = el.value.parentElement.offsetWidth <= 500;
		ro = new ResizeObserver((entries, observer) => {
			if (el.value && el.value.parentElement && window.document.body.contains(el.value as HTMLElement)) {
				narrow.value = el.value.parentElement.offsetWidth <= 500;
			}
		});
		ro.observe(el.value.parentElement as HTMLElement);
	}
});

onUnmounted(() => {
	if (ro) ro.disconnect();
});
</script>

<style lang="scss" module>
.tabs {
	flex: 1;
	min-width: 0;
	text-align: left;
}

.buttons {
	flex-shrink: 0;
	display: flex;
	align-items: center;
	margin-left: auto;
}

.avatar {
	$size: 32px;
	display: inline-block;
	width: $size;
	height: $size;
	vertical-align: bottom;
	margin: 0 4px;
}

.button {
	flex-shrink: 0;
	display: flex;
	align-items: center;
	justify-content: center;
	height: var(--height);
	width: calc(var(--height) - 8px);
	box-sizing: border-box;
	position: relative;
	border-radius: 5px;

	&:hover {
		text-decoration: none;
		background: rgba(0, 0, 0, 0.05);
	}

	&.highlighted {
		color: var(--MI_THEME-accent);
	}
}

.fullButton {
	& + .fullButton {
		margin-left: 12px;
	}
}

@media (max-width: 1279px) {
	:global(html[data-theme-art=new-year]) .titleContainer::after {
		content: "";
		width: 38px;
		height: 22px;
		margin-left: 6px;
		background: var(--MI-newYearLanterns);
	}
}

.titleContainer {
	display: flex;
	align-items: center;
	min-width: 0;
	max-width: 100%;
	overflow: clip;
	white-space: nowrap;
	text-align: left;
	font-weight: bold;
	flex-shrink: 1;
	margin-left: 8px;

	&:has(+ .tabs) {
		max-width: min(40%, 400px);
	}
}

.interactive {
	padding: 7px 8px;
	margin-left: 0;
	border-radius: 8px;

	&:hover, &:focus-visible {
		background: var(--MI_THEME-buttonHoverBg);
	}
}

.chevron {
	margin-left: 6px;
	font-size: 0.85em;
	opacity: 0.65;
}

.titleAvatarContainer {
	$size: 32px;
	contain: strict;
	overflow: clip;
	width: $size;
	height: $size;
	margin-right: 8px;
	flex-shrink: 0;
}

.titleAvatar {
	width: 100%;
	height: 100%;
	pointer-events: none;
}

.titleIcon {
	margin-right: 8px;
	width: 16px;
	text-align: center;
}

.title {
	min-width: 0;
	line-height: 1.1;
}

.titleLine {
	display: flex;
	align-items: baseline;
	min-width: 0;
	overflow: hidden;
	white-space: nowrap;
}

.sectionTitle {
	flex-shrink: 0;
	opacity: 0.6;
	font-weight: normal;
}

.separator {
	flex-shrink: 0;
	margin: 0 6px;
	opacity: 0.4;
	font-weight: normal;
}

.subpageTitle {
	min-width: 0;
	opacity: 0.75;
	font-weight: normal;
}

.subtitle {
	opacity: 0.6;
	font-size: 0.8em;
	font-weight: normal;
	white-space: nowrap;
	overflow: hidden;
	text-overflow: ellipsis;

	&.activeTab {
		text-align: center;

		> .chevron {
			display: inline-block;
			margin-left: 6px;
		}
	}
}

.picker {
	display: flex;
	align-items: center;
	gap: 6px;
	min-width: 0;
	padding: 0 8px;
	height: var(--height);
	font-weight: 600;

	i {
		font-size: 14px;
	}
}
</style>
