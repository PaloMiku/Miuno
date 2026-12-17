<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<span :class="styles.group">
	<SiteLogo
		v-for="source in sources.slice(0, 4)"
		:key="source.url"
		:url="source.siteIcon"
		:className="styles.thumbnail"
	/>
</span>
</template>

<script lang="ts" setup>
import SiteLogo from './SiteLogo.vue';
import styles from './SiteLogo.module.css';
import type { Source } from '../../services/chat/view.js';

defineProps<{ sources: Source[] }>();
</script>
