<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<IconButton
	:icon="copied ? IconCheckOutline16 : IconCopyOutline16"
	:tooltip="t('copy')"
	tooltipPlacement="bottom"
	@click="copy"
/>
</template>

<script lang="ts" setup>
import { onBeforeUnmount, ref } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { IconCheckOutline16, IconCopyOutline16 } from '../base/icons.js';
import IconButton from '../base/IconButton.vue';
import { showToast } from '../base/toastState.js';
import { copyText } from '../../utils/clipboard.js';

/** 复制成功后图标换成对勾 1 秒，期间再次点击不重复复制 */
const props = defineProps<{ text: string }>();
const t = useTranslate();
const copied = ref(false);
let timer: number | undefined;
onBeforeUnmount(() => window.clearTimeout(timer));

const copy = async () => {
	if (copied.value) {
		return;
	}
	if (!(await copyText(props.text))) {
		showToast({ key: 'copyFailed' });
		return;
	}
	copied.value = true;
	timer = window.setTimeout(() => {
		copied.value = false;
	}, 1000);
};
</script>
