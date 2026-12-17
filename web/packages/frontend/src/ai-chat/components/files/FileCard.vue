<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div
	:class="[
		styles.card,
		onRemove && styles.editable,
		status === 'error' && (onRemove || onRetry) && styles.failed,
		(onClick || fileLink || open) && styles.clickable,
	]"
	:role="open ? 'button' : undefined"
	:tabindex="open ? 0 : undefined"
	:title="titleText"
	@keydown="onKeyDown"
	@click="handleClick"
>
	<div :class="[styles.icon, status === 'error' && onRetry && styles.retry]">
		<span v-if="status === 'uploading'" :class="styles.spinner"></span>
		<IconRefreshOutline16 v-else-if="status === 'error' && onRetry"/>
		<FileIcon v-else :ext="ext"/>
	</div>
	<div :class="styles.content">
		<div :class="styles.caption">{{ name }}</div>
		<div :class="styles.subCaption">{{ description }}</div>
	</div>
	<a v-if="fileLink" v-bind="fileLink" :aria-label="name"></a>
	<button
		v-if="onRemove"
		type="button"
		:class="[styles.remove, status === 'error' && !onRetry && styles.invalidRemove]"
		:aria-label="t('delete')"
		@click.stop="onRemove"
	>
		<IconCloseFill14/>
	</button>
</div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { formatSize, getExtension } from '../../services/attachments.js';
import { IconCloseFill14, IconRefreshOutline16 } from '../base/icons.js';
import FileIcon from './FileIcon.vue';
import styles from './FileCard.module.css';

const props = withDefaults(
	defineProps<{
		name: string
		size: number
		status?: 'uploading' | 'done' | 'error'
		error?: string
		note?: string
		onRetry?: () => void
		onRemove?: () => void
		onOpen?: () => void
		link?: Record<string, unknown>
	}>(),
	{ status: 'done' },
);

const t = useTranslate();
const ext = computed(() => getExtension(props.name));
const description = computed(() => {
	if (props.note) {
		return props.note;
	}
	if (props.status === 'uploading') {
		return t('uploadFileStatusUploading');
	}
	if (props.status === 'error') {
		return props.error ?? t('uploadFileStatusFailed');
	}
	return [ext.value, formatSize(props.size)].filter(Boolean).join(' ');
});
const onClick = computed(() => (props.status === 'error' ? props.onRetry : undefined));
const fileLink = computed(() => (props.status === 'done' ? props.link : undefined));
const open = computed(() => (props.status === 'done' ? props.onOpen : undefined));
const titleText = computed(() =>
	props.status === 'error'
		? props.onRetry
			? t('uploadRetry', { message: description.value })
			: description.value
		: props.name,
);
const handleClick = () => {
	;(onClick.value ?? open.value)?.();
};
const onKeyDown = (event: KeyboardEvent) => {
	if (open.value && (event.key === 'Enter' || event.key === ' ')) {
		event.preventDefault();
		open.value();
	}
};
</script>
