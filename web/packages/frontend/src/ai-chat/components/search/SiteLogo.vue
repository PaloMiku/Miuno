<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<FallbackImage
	:key="url ?? ''"
	:src="url ?? ''"
	:className="[styles.logo, className].filter(Boolean).join(' ')"
	:imgClassName="styles.img"
	:skeletonClassName="styles.placeholder"
	:fallbackClassName="[styles.placeholder, styles.fallback].join(' ')"
	:style="style"
>
	<IconLinkOutline14/>
</FallbackImage>
</template>

<script lang="ts" setup>
import { IconLinkOutline14 } from '../base/icons.js';
import FallbackImage from './FallbackImage.vue';
import styles from './SiteLogo.module.css';
import type { CSSProperties } from 'vue';

defineProps<{
	url: string | null
	className?: string
	style?: CSSProperties
}>();
</script>
