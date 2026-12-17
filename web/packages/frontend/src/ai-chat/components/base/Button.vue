<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<button type="button" :class="[styles.button, styles[variant], styles[size], block && styles.block]">
	<slot></slot>
</button>
</template>

<script lang="ts" setup>
import styles from './Button.module.css';

withDefaults(
	defineProps<{
		variant?: 'primary' | 'outlined' | 'danger' | 'dangerOutlined'
		size?: 'l' | 'm' | 's'
		block?: boolean
	}>(),
	{ variant: 'primary', size: 'l', block: false },
);
</script>
