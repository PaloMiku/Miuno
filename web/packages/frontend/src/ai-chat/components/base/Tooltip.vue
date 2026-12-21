<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<span
	ref="anchorRef"
	:class="styles.trigger"
	@mouseenter="schedule(true, ENTER_DELAY)"
	@mouseleave="schedule(false, 0)"
>
	<slot></slot>
</span>
<Teleport v-if="visible && portal" :to="portal">
	<div
		ref="floatingRef"
		:popover="supportsPopover ? 'manual' : undefined"
		role="tooltip"
		:class="styles.tooltip"
		:style="position ?? { top: 0, left: 0, visibility: 'hidden' }"
	>
		{{ content }}
	</div>
</Teleport>
</template>

<script lang="ts" setup>
import { computed, watch } from 'vue';
import { useIsMobile } from '../../app/viewport.js';
import { supportsPopover, useAnchoredPosition, useDelayedOpen } from './anchored.js';
import { usePortalTarget } from './portal.js';
import styles from './Tooltip.module.css';
import type { TooltipPlacement } from './types.js';

const ENTER_DELAY = 100;

const props = withDefaults(
	defineProps<{
		content: string | number | null | undefined
		placement?: TooltipPlacement
	}>(),
	{ placement: 'top' },
);

const isMobile = useIsMobile();
const portal = usePortalTarget();
const { open, setOpen, schedule, cancel } = useDelayedOpen();
const { anchorRef, floatingRef, position } = useAnchoredPosition<HTMLSpanElement, HTMLDivElement>(
	open,
	{
		side: props.placement,
		align: 'center',
		measureFirstChild: true,
		measureKey: () => props.content,
	},
);

watch(
	open,
	(isOpen, _previous, onCleanup) => {
		if (!isOpen) {
			return;
		}
		const onScroll = () => setOpen(false);
		window.addEventListener('scroll', onScroll, true);
		onCleanup(() => window.removeEventListener('scroll', onScroll, true));
	},
	{ immediate: true },
);

const visible = computed(() => open.value && !isMobile.value && Boolean(props.content));
</script>
