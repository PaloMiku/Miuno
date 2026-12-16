<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="$style.root">
	<div :class="$style.row"><slot></slot></div>
	<div v-if="$slots.lower" :class="$style.row"><slot name="lower"></slot></div>
</div>
</template>

<style lang="scss" module>
.root {
	--height: var(--MI-shellTopBarHeight);
	--tab-padding: clamp(4px, 5cqi - 22px, 10px);

	flex-shrink: 0;
	min-width: 0;
	background: color(from var(--MI_THEME-pageHeaderBg) srgb r g b / 0.75);
	-webkit-backdrop-filter: var(--MI-blur, blur(15px));
	backdrop-filter: var(--MI-blur, blur(15px));
	color: var(--MI_THEME-pageHeaderFg);
	box-shadow: inset 0 -1px var(--MI_THEME-divider);
	font-size: 13px;
}

.row {
	display: flex;
	align-items: center;
	gap: 8px;
	height: var(--height);
	padding: 0 8px;
}
</style>
