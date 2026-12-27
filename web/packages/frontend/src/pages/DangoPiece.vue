<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<g>
	<defs>
		<radialGradient :id="id" cx=".35" cy=".22" r=".8">
			<stop :stop-color="palette[0]"/>
			<stop offset=".64" :stop-color="palette[1]"/>
			<stop offset="1" :stop-color="palette[2]"/>
		</radialGradient>
		<radialGradient :id="id + 'blush'">
			<stop stop-color="#ef766f" stop-opacity=".72"/>
			<stop offset="1" stop-color="#ec7b77" stop-opacity="0"/>
		</radialGradient>
	</defs>
	<ellipse cy="15" rx="23" ry="3" fill="#4e2537" opacity=".13"/>
	<path d="M-28 4C-27-10-16-17-1-17C15-18 27-10 28 4C29 14 18 17 0 17S-29 14-28 4" :fill="'url(#' + id + ')'" stroke="#84504a" stroke-opacity=".38" stroke-width=".6"/>
	<path d="M-23-3Q-17-15 0-14Q-15-12-23-3" fill="#fff" opacity=".65"/>
	<g fill="#fff" opacity=".52">
		<ellipse cx="-15" cy="-9" rx="2.6" ry="1.1" transform="rotate(-24 -15 -9)"/>
		<circle cx="-20" cy="-5" r=".8"/>
		<circle v-for="n in 17" :key="n" :cx="(n * 41 % 43) - 18" :cy="(n * 11 % 17) - 8" :r="n % 3 * .14 + .12"/>
	</g>
	<g :fill="'url(#' + id + 'blush)'">
		<ellipse cx="-14" cy="6" rx="6" ry="3"/>
		<ellipse cx="14" cy="6" rx="6" ry="3"/>
	</g>
	<g fill="#52323b">
		<g v-if="scared" fill="none" stroke="#52323b" stroke-width="1.4" stroke-linecap="round">
			<path d="M-11 0l3 2-3 1.5M11 0L8 2l3 1.5"/>
			<ellipse cy="5" rx="1.4" ry="1.8"/>
		</g>
		<g v-else>
			<g v-for="x in [-9, 9]" :key="x">
				<ellipse :cx="x" cy="1" rx="1.65" ry="2.15"/>
				<circle :cx="x - .5" cy=".3" r=".57" fill="#fff"/>
			</g>
			<path d="M-2 4Q0 6.5 2 4" fill="none" stroke="#59343b" stroke-width="1.1" stroke-linecap="round"/>
		</g>
	</g>
	<g v-if="level % 3 === 1" transform="translate(17 -10) rotate(24)">
		<path v-for="i in 5" :key="i" :transform="'rotate(' + i * 72 + ')'" d="M0 0Q-4-5-1-6L0-5L1-6Q4-5 0 0" fill="#fff0da" stroke="#edaca0" stroke-width=".3"/>
		<circle r="1.35" fill="#ed995b"/>
	</g>
	<g v-else transform="translate(-13 -13) rotate(-8)">
		<path d="M0 1Q-8 4-12-5Q-2-7 0 1Q3-8 9-6Q7 1 0 1" fill="#639065"/>
		<path d="M-9-4L0 1L6-4" fill="none" stroke="#b4cf77" stroke-width=".8"/>
	</g>
</g>
</template>

<script lang="ts" setup>
import { computed, useId } from 'vue';

const { level, scared } = defineProps<{ level: number; scared?: boolean }>();
const id = useId();
const palette = computed(() => {
	if (level >= 5 && level % 5 === 0) return ['#efffcf', '#bdd888', '#7eaa61'];
	if (level >= 5 && level % 5 === 4) return ['#ffdfa7', '#e2a36b', '#ae6044'];
	return [
		['#fffefa', '#fff1db', '#edc3aa'],
		['#fff1e9', '#ffbdc2', '#de8797'],
		['#fbf4ff', '#d7c5ed', '#ac92cd'],
	][level % 3];
});
</script>
