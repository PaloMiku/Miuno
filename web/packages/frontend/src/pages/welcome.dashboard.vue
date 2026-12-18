<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="[$style.contents, { [$style.classic]: classic }]">
	<img :class="$style.miu" src="/client-assets/miuno/miu.webp" alt="Miu" draggable="false"/>
	<MkVisitorDashboard/>
</div>
</template>

<script lang="ts" setup>
import MkVisitorDashboard from '@/components/MkVisitorDashboard.vue';

defineProps<{
	classic?: boolean;
}>();
</script>

<style lang="scss" module>
.contents {
	position: relative;
	width: min(430px, calc(100% - 32px));
	margin: auto;
	padding: 100px 0;
}

.miu {
	position: fixed;
	top: 50%;
	left: calc(50% + 231px);
	translate: 0 -50%;
	width: min(30svh, 320px, 50vw - 247px);
	pointer-events: none;
	user-select: none;
	filter: drop-shadow(0 4px 10px rgb(35 18 56 / 25%));
}

@media (width > 1200px) {
	.classic {
		margin-left: 128px;

		.miu {
			left: 574px;
			width: min(30svh, 320px, max(176px, 100vw - 1154px));
		}
	}
}

@media (max-width: 800px) {
	.contents {
		padding-top: 120px;
	}

	.miu {
		position: absolute;
		inset: 8px 16px auto auto;
		translate: none;
		width: 148px;
		height: 112px;
		object-fit: cover;
		object-position: top;
	}
}
</style>
