<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<form :class="$style.root" @submit.prevent="submit">
	<MkInput
		v-model="query"
		small
		type="search"
		:placeholder="i18n.ts.search"
		@enter.prevent="submit"
	>
		<template #prefix><i class="ti ti-search"></i></template>
	</MkInput>
</form>
</template>

<script lang="ts" setup>
import { ref, watch } from 'vue';
import MkInput from '@/components/MkInput.vue';
import { i18n } from '@/i18n.js';
import { useRouter } from '@/router.js';

const props = withDefaults(defineProps<{
	initialQuery?: string;
}>(), {
	initialQuery: '',
});

const router = useRouter();
const query = ref(props.initialQuery);

watch(() => props.initialQuery, value => {
	query.value = value;
});

function submit() {
	const q = query.value.trim();
	if (q === '') {
		router.push('/explore', { hash: 'search' });
	} else {
		router.push('/explore', { query: { q } });
	}
}
</script>

<style lang="scss" module>
.root {
	min-width: 0;
}
</style>
