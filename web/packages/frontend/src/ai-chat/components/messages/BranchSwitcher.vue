<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div
	v-if="ids.length > 1"
	ref="anchorRef"
	:class="styles.switcher"
	:aria-label="t('messageVersions')"
	:data-message-version="ids[index]"
>
	<IconButton
		:icon="IconChevronRightOutline14"
		:class="styles.previous"
		:aria-label="t('previousVersion')"
		:disabled="disabled || index <= 0"
		@click="select(ids[index - 1])"
	/>
	<span :class="styles.count">{{ index + 1 }} / {{ ids.length }}</span>
	<IconButton
		:icon="IconChevronRightOutline14"
		:aria-label="t('nextVersion')"
		:disabled="disabled || index >= ids.length - 1"
		@click="select(ids[index + 1])"
	/>
</div>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { IconChevronRightOutline14 } from '../base/icons.js';
import IconButton from '../base/IconButton.vue';
import styles from './BranchSwitcher.module.css';
import type { MessageVersions } from '../../services/chat/branches.js';
import type { SelectMessageVersion } from './types.js';

const props = defineProps<{
	versions: MessageVersions
	disabled: boolean
	onSelect: SelectMessageVersion
}>();

const t = useTranslate();
const anchorRef = ref<HTMLDivElement | null>(null);
const ids = computed(() => props.versions.ids);
const index = computed(() => props.versions.index);
const select = (messageId: string) => {
	if (anchorRef.value) {
		props.onSelect(messageId, anchorRef.value.getBoundingClientRect().top);
	}
};
</script>
