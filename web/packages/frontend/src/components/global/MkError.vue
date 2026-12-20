<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkResult type="error">
	<MkButton primary rounded :class="$style.button" @click="() => emit('retry')">
		<span :class="$style.label"><i class="ti ti-refresh"></i><span>{{ i18n.ts.retry }}</span></span>
	</MkButton>
</MkResult>
</template>

<script lang="ts" setup>
import MkButton from '@/components/MkButton.vue';
import { i18n } from '@/i18n.js';

const emit = defineEmits<{
	(ev: 'retry'): void;
}>();
</script>

<style lang="scss" module>
.button {
	margin: 0 auto;
}

.label {
	display: inline-flex;
	align-items: center;
	gap: 6px;
}
</style>
