<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="$style.footer">
	<div
		class="_spacer"
		:class="$style.footerLayout"
		style="--MI_SPACER-w: 820px; --MI_SPACER-min: 12px; --MI_SPACER-max: 20px;"
	>
		<div :class="$style.footerStatus">
			<span
				:class="$style.ring"
				role="progressbar"
				aria-valuemin="0"
				:aria-valuemax="limit"
				:aria-valuenow="clampedCount"
				:aria-valuetext="progressLabel"
				:title="percent + '%'"
			>
				<svg viewBox="0 0 24 24" aria-hidden="true">
					<circle :class="$style.ringTrack" cx="12" cy="12" r="9"/>
					<circle
						:class="[$style.ringValue, { [$style.over]: over, [$style.ringEmpty]: count <= 0 }]"
						cx="12"
						cy="12"
						r="9"
						:stroke-dasharray="RING_CIRCUMFERENCE"
						:stroke-dashoffset="ringOffset"
						transform="rotate(-90 12 12)"
					/>
				</svg>
			</span>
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

const RING_RADIUS = 9;
const RING_CIRCUMFERENCE = 2 * Math.PI * RING_RADIUS;

const over = computed(() => props.count > props.limit);
const clampedCount = computed(() => Math.min(props.count, props.limit));
const ratio = computed(() => props.limit > 0 ? Math.min(Math.max(props.count / props.limit, 0), 1) : 0);
const percent = computed(() => Math.round(ratio.value * 100));
const ringOffset = computed(() => RING_CIRCUMFERENCE * (1 - ratio.value));
const progressLabel = computed(() => `${props.count.toLocaleString()} / ${props.limit.toLocaleString()} ${props.charactersLabel}`);
</script>

<style lang="scss" module>
.footer {
	container-type: inline-size;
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
	gap: 10px 8px;
	padding-block: 10px;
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

.ring {
	display: inline-flex;
	flex: 0 0 20px;
	width: 20px;
	height: 20px;
	color: var(--MI_THEME-accent);
}

.ring svg {
	display: block;
	width: 100%;
	height: 100%;
}

.ringTrack {
	fill: none;
	stroke: color-mix(in srgb, currentColor 20%, transparent);
	stroke-width: 2.5;
}

.ringValue {
	fill: none;
	stroke: currentColor;
	stroke-width: 2.5;
	stroke-linecap: round;
	transition: stroke-dashoffset 0.25s ease, opacity 0.2s ease;
}

.ringEmpty {
	opacity: 0;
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

@container (max-width: 330px) {
	.footerStatus {
		font-size: 0.78em;
	}

	.footerActions > :first-child {
		min-width: 0;
		padding-inline: 10px;
	}
}
</style>
