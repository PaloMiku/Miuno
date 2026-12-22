<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<img
	v-if="!failed"
	:src="logoUrl"
	alt=""
	:class="styles.logo"
	draggable="false"
	loading="lazy"
	@error="failed = true"
/>
<template v-else-if="!hideFallback">
	<DeepSeekIcon v-if="slug === 'deepseek'" :class="styles.fallback"/>
	<i v-else class="ti ti-sparkles" :class="styles.fallback" aria-hidden="true"></i>
</template>
</template>

<script lang="ts" setup>
import { computed, ref, watch } from 'vue';
import DeepSeekIcon from './icons/DeepSeekIcon.vue';
import styles from './ModelLogo.module.css';

const props = withDefaults(defineProps<{
	provider: string
	modelId?: string
	hideFallback?: boolean
}>(), {
	hideFallback: false,
});

const failed = ref(false);
const slug = computed(() => {
	const id = props.modelId;
	if (id && id.includes('/')) {
		return id.slice(0, id.indexOf('/'));
	}
	return props.provider;
});
const logoUrl = computed(() =>
	`https://models.dev/logos/${encodeURIComponent(slug.value)}.svg`,
);

watch(slug, () => {
	failed.value = false;
});
</script>
