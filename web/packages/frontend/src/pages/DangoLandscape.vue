<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<g>
	<defs>
		<linearGradient :id="id" x2="0" y2="1">
			<stop :stop-color="sky[0]"/>
			<stop offset=".48" :stop-color="sky[1]"/>
			<stop offset=".76" :stop-color="sky[2]"/>
			<stop offset="1" stop-color="#ccb2b3"/>
		</linearGradient>
		<radialGradient :id="id + 'halo'">
			<stop stop-color="#ffedbd" stop-opacity=".85"/>
			<stop offset="1" stop-color="#ffb68c" stop-opacity="0"/>
		</radialGradient>
		<linearGradient :id="id + 'lake'" x2="0" y2="1">
			<stop stop-color="#ffdab5"/>
			<stop offset="1" stop-color="#7891a1"/>
		</linearGradient>
		<g :id="id + 'flowers'">
			<path d="M-16 0q-6-7 3-9q4-10 12-4q6-7 12 1q13 2 5 11q-4 8-12 4q-10 6-20-3" fill="#dd8a94"/>
			<g v-for="n in 16" :key="n" :transform="'translate(' + (n * 13 % 35 - 17) + ' ' + (n * 7 % 15 - 12) + ') rotate(' + n * 23 + ')'">
				<path v-for="j in 5" :key="j" :transform="'rotate(' + j * 72 + ')'" d="M0 0Q-3-3-.7-4L0-3L.7-4Q3-3 0 0" :fill="['#ffded0', '#ffb6b1', '#fda49f'][n % 3]"/>
				<circle r=".75" fill="#fff1b5"/>
			</g>
		</g>
	</defs>
	<rect width="220" height="260" :fill="'url(#' + id + ')'"/>
	<g>
		<circle cx="165" cy="96" r="83" :fill="'url(#' + id + 'halo)'"/>
		<circle cx="165" cy="96" r="21" fill="#fff5cd"/>
		<path d="M89 105h122m-68 5h54m-16-26h53M-160 93H67m-34 4h48" stroke="#fff4d5" stroke-linecap="round" opacity=".66"/>
	</g>
	<g fill="#fff7d9">
		<circle v-for="n in 55" :key="n" :cx="n * 97 % 439" :cy="n * 67 % 146" :r=".25 + n % 4 * .13" :opacity=".3 + n % 6 * .11"/>
	</g>
	<g :transform="'translate(0 ' + Math.min(score * 2, 150) + ')'">
		<path fill="#ad8da0" d="M0 150Q28 146 59 117L67 117Q111 154 164 154L220 145V190H0"/>
		<path fill="#ffe2cf" d="M34 136L59 117H67L95 137L74 128L77 133L65 123L60 130L59 125L49 133L52 127Z"/>
		<path fill="#887e99" d="M0 150L33 136L65 155L92 146L133 162L188 140L220 134V190H0"/>
		<path fill="#636586" d="M0 153Q34 150 98 178Q166 168 220 145V190H0"/>
		<rect y="178" width="220" height="82" :fill="'url(#' + id + 'lake)'"/>
		<g fill="#fff1c6">
			<ellipse v-for="n in 20" :key="n" :cx="151 + n * 17 % 29" :cy="177 + n * 2" :rx="n % 6 * 3 + 2" ry=".65" opacity=".72"/>
		</g>
		<g fill="#594c69">
			<path d="M0 169L26 165L46 170L77 178L0 180ZM22 170V132H44V170ZM10 157Q27 154 33 145Q39 154 56 157L48 159H18ZM14 145Q27 142 33 133Q39 142 52 145L47 147H19ZM16 133Q28 130 33 119Q38 130 50 133L45 135H21ZM32 124L33 108L34 124Z"/>
			<path v-for="n in 4" :key="n" :transform="'translate(' + (21 + n * 4) + ' 0)'" d="M0 137h2v4H0zM0 149h2v4H0zM0 161h2v4H0z" fill="#ffca87"/>
		</g>
	</g>
	<g v-if="score < 20">
		<g v-for="side in [0, 1]" :key="side" :transform="side ? 'translate(220 36) scale(-.78 .78)' : 'translate(-5 0)'">
			<path d="M0 16Q12 42 52 51L72 66L46 55L24 51L0 39ZM0 38Q18 75 37 79L15 75L0 61" fill="#664359"/>
			<use v-for="(pair, n) in flowers" :key="n" :href="'#' + id + 'flowers'" :transform="'translate(' + pair + ') scale(' + (1 - n * .07) + ')'"/>
		</g>
		<path v-for="n in 15" :key="n" :transform="'translate(' + n * 79 % 220 + ' ' + (75 + n * 47 % 143) + ') rotate(' + n * 39 + ')'" d="M0 0Q-4-3 1-5Q4-2 0 0" fill="#ffe4da" opacity=".85"/>
	</g>
</g>
</template>

<script lang="ts" setup>
import { computed, useId } from 'vue';

const { score } = defineProps<{ score: number }>();
const id = useId();
const flowers = ['9 25', '26 41', '5 55', '46 51', '24 74', '64 60', '41 82'];
const sky = computed(() => score < 10 ? ['#777eb2', '#efacaa', '#ffdfaa'] : score < 30 ? ['#416499', '#c796bb', '#ffb58b'] : ['#22244f', '#635196', '#d18dad']);
</script>
