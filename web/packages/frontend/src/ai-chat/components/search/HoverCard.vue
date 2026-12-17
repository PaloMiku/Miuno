<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<span
	ref="anchorRef"
	style="display: contents"
	@mouseenter="schedule(true, ENTER_DELAY)"
	@mouseleave="schedule(false, LEAVE_DELAY)"
>
	<slot></slot>
</span>
<Teleport v-if="open && portal" :to="portal">
	<div
		ref="floatingRef"
		:class="styles.card"
		:style="position ?? { top: 0, left: 0, visibility: 'hidden' }"
		@mouseenter="cancel"
		@mouseleave="schedule(false, LEAVE_DELAY)"
	>
		<slot name="content"></slot>
	</div>
</Teleport>
</template>

<script lang="ts" setup>
import { useAnchoredPosition, useDelayedOpen } from '../base/anchored.js';
import { usePortalTarget } from '../base/portal.js';
import styles from './HoverCard.module.css';

const ENTER_DELAY = 300;
const LEAVE_DELAY = 100;
const GAP = 6;

const portal = usePortalTarget();
const { open, schedule, cancel } = useDelayedOpen();
const { anchorRef, floatingRef, position } = useAnchoredPosition<HTMLSpanElement, HTMLDivElement>(
	open,
	{ align: 'center', offset: GAP, measureFirstChild: true },
);
</script>
