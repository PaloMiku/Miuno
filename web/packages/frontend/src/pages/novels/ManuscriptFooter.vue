<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="$style.footer">
	<div
		class="_spacer"
		:class="$style.footerLayout"
		style="--MI_SPACER-w: 820px; --MI_SPACER-min: 12px; --MI_SPACER-max: 12px;"
	>
		<div :class="$style.footerStatus">
			<span :class="[$style.footerCount, { [$style.over]: over }]">
				{{ count.toLocaleString() }} / {{ limit.toLocaleString() }} {{ charactersLabel }}
			</span>
		</div>
		<div :class="$style.footerActions">
			<slot></slot>
		</div>
	</div>
</div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';

const props = defineProps<{
	count: number;
	limit: number;
	charactersLabel: string;
}>();

const over = computed(() => props.count > props.limit);
</script>

<style lang="scss" module>
.footer {
	color: var(--MI_THEME-fg);
	background: color-mix(in srgb, var(--MI_THEME-bg) 88%, transparent);
	-webkit-backdrop-filter: var(--MI-blur, blur(15px));
	backdrop-filter: var(--MI-blur, blur(15px));
	border-top: solid 0.5px var(--MI_THEME-divider);
}

.footerLayout {
	display: flex;
	align-items: center;
	justify-content: space-between;
	flex-wrap: wrap;
	gap: 10px 12px;
}

.footerStatus {
	display: flex;
	align-items: center;
	gap: 8px;
	min-width: 0;
	color: color-mix(in srgb, var(--MI_THEME-fg) 66%, transparent);
	font-size: 0.84em;
	font-variant-numeric: tabular-nums;
}

.footerCount {
	white-space: nowrap;
}

.footerActions {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	justify-content: flex-end;
	gap: 8px;
	margin-left: auto;
}

.over {
	color: var(--MI_THEME-error);
}

@media (max-width: 560px) {
	.footerLayout {
		align-items: stretch;
		gap: 8px;
	}

	.footerStatus {
		padding: 0 2px;
	}

	.footerLayout .footerActions {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		width: 100%;
		margin-left: 0;
	}

	.footerLayout .footerActions > * {
		width: 100%;
		min-width: 0;
	}

	.footerLayout .footerActions > :nth-child(3) {
		grid-column: 1 / -1;
	}
}
</style>
