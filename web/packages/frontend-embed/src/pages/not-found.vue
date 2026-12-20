<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="$style.root" role="alert">
	<i class="ti ti-help" :class="$style.icon" aria-hidden="true"></i>
	<p :class="$style.text">{{ i18n.ts.notFoundDescription }}</p>
	<a href="/" target="_top" class="_buttonPrimary _buttonRounded" :class="$style.button">
		<i class="ti ti-home"></i>
		<span>{{ i18n.ts.home }}</span>
	</a>
</div>
</template>

<script lang="ts" setup>
import { i18n } from '@/i18n.js';
</script>

<style lang="scss" module>
.root {
	padding: 24px 16px;
	text-align: center;
}

.icon {
	font-size: 2em;
	opacity: 0.6;
}

.text {
	margin: 10px 0 16px;
	line-height: 1.5;
}

.button {
	display: inline-flex;
	align-items: center;
	gap: 6px;
	text-decoration: none;
}
</style>
