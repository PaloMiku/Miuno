<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<span ref="anchorRef" :class="styles.anchor">
	<slot :open="open" :toggle="toggle"></slot>
</span>
<Teleport v-if="open && portal" :to="portal">
	<div
		ref="floatingRef"
		:popover="supportsPopover ? 'manual' : undefined"
		:class="[styles.menu, menuClassName]"
		:style="position ?? undefined"
		role="menu"
	>
		<template v-for="option in options" :key="option.key">
			<div v-if="option.separated" :class="styles.separator" role="separator"></div>
			<div v-if="option.render" :class="styles.slot">
				<component :is="option.render" v-bind="option.renderProps" @select="close"/>
			</div>
			<div
				v-else
				:role="option.role ?? 'menuitem'"
				:aria-checked="option.checked"
				:class="[styles.option, option.danger && styles.danger]"
				@click="select(option)"
			>
				<span :class="styles.icon"><component :is="option.icon" v-if="option.icon"/></span>
				<span :class="styles.label">{{ option.label }}</span>
				<span v-if="option.checked" :class="styles.check"><IconCheckOutline16/></span>
			</div>
		</template>
	</div>
</Teleport>
</template>

<script lang="ts" setup>
import { ref } from 'vue';
import { supportsPopover, useAnchoredPosition, useDismiss } from './anchored.js';
import { IconCheckOutline16 } from './icons.js';
import { usePortalTarget } from './portal.js';
import styles from './Menu.module.css';
import type { Component } from 'vue';
import type { MenuOption } from './types.js';

const props = defineProps<{
	options: MenuOption[]
	menuClassName?: string
}>();

const open = ref(false);
const portal = usePortalTarget();
const close = () => {
	open.value = false;
};
const toggle = () => {
	open.value = !open.value;
};
const select = (option: MenuOption) => {
	open.value = false;
	option.onSelect?.();
};

// 左侧对齐并再左移 5px，让菜单文字与触发元素图标对齐
const { anchorRef, floatingRef, position } = useAnchoredPosition<HTMLSpanElement, HTMLDivElement>(
	open,
	{
		align: 'start',
		alignOffset: -5,
		offset: 4,
		maxHeight: 'auto',
	},
);
useDismiss(open, [anchorRef, floatingRef], close);
void props;
</script>
