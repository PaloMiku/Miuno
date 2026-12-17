<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<button
	ref="anchorRef"
	type="button"
	:class="[styles.trigger, open && styles.open, className]"
	:aria-label="ariaLabel"
	aria-haspopup="listbox"
	:aria-expanded="open"
	:disabled="disabled"
	@click="open = !open"
>
	<span v-if="current" :lang="current.lang">{{ current.label }}</span>
	<span v-else :class="styles.placeholder">{{ placeholder }}</span>
	<span :class="styles.arrow"><IconChevronDownOutline14/></span>
</button>
<Teleport v-if="open && !disabled && portal" :to="portal">
	<div
		ref="floatingRef"
		:class="styles.menu"
		:style="position ?? undefined"
		role="listbox"
		:aria-label="ariaLabel"
	>
		<div
			v-for="option in options"
			:key="option.value"
			role="option"
			:lang="option.lang"
			:aria-selected="option.value === value"
			:class="styles.option"
			@click="choose(option.value)"
		>
			<span>{{ option.label }}</span>
			<IconCheckOutline16 v-if="option.value === value"/>
		</div>
	</div>
</Teleport>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import { useAnchoredPosition, useDismiss } from './anchored.js';
import { IconCheckOutline16, IconChevronDownOutline14 } from './icons.js';
import { usePortalTarget } from './portal.js';
import styles from './Select.module.css';
import type { SelectOption } from './types.js';

const props = withDefaults(
	defineProps<{
		value: string
		options: SelectOption<string>[]
		placeholder?: string
		ariaLabel?: string
		className?: string
		disabled?: boolean
	}>(),
	{ disabled: false },
);

const emit = defineEmits<{ change: [value: string] }>();

const open = ref(false);
const portal = usePortalTarget();
const current = computed(() => props.options.find((option) => option.value === props.value));
const { anchorRef, floatingRef, position } = useAnchoredPosition<HTMLButtonElement, HTMLDivElement>(
	open,
	{ align: 'end', maxHeight: 320, minSpace: 160 },
);
useDismiss(
	open,
	[anchorRef, floatingRef],
	() => {
		open.value = false;
	},
	{ captureEscape: true },
);
const choose = (value: string) => {
	open.value = false;
	emit('change', value);
};
</script>
