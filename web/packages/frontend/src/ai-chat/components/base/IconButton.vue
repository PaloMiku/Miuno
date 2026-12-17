<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<Tooltip v-if="tooltip" :content="tooltip" :placement="tooltipPlacement">
	<button
		v-bind="$attrs"
		type="button"
		:class="[styles.button, styles[size], styles[tone]]"
		:aria-label="tooltip"
	>
		<slot><component :is="icon" v-if="icon"/></slot>
	</button>
</Tooltip>
<button
	v-else
	v-bind="$attrs"
	type="button"
	:class="[styles.button, styles[size], styles[tone]]"
>
	<slot><component :is="icon" v-if="icon"/></slot>
</button>
</template>

<script lang="ts" setup>
import Tooltip from './Tooltip.vue';
import styles from './IconButton.module.css';
import type { Component } from 'vue';
import type { TooltipPlacement } from './types.js';

defineOptions({ inheritAttrs: false });

withDefaults(
	defineProps<{
		icon?: Component
		size?: 'xs' | 'm' | 'xl'
		tone?: 'tertiary' | 'primary'
		tooltip?: string
		tooltipPlacement?: TooltipPlacement
	}>(),
	{ size: 'xs', tone: 'tertiary' },
);
</script>
