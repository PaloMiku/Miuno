<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader>
	<MkClipsList/>
</PageWithHeader>
</template>

<script lang="ts" setup>
import MkClipsList from '@/components/MkClipsList.vue';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';

definePage(() => ({
	title: i18n.ts.clips,
	icon: 'ti ti-folder',
}));
</script>
