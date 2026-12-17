<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<Teleport v-if="portal" :to="portal">
	<div :class="styles.overlay" @mousedown="onOverlayMouseDown">
		<div
			:class="[styles.content, className]"
			role="dialog"
			aria-modal="true"
			:aria-labelledby="titleId"
		>
			<div :class="styles.header">
				<div :id="titleId" :class="styles.title">
					<slot name="title">{{ title }}</slot>
				</div>
				<IconButton
					v-if="closable"
					:class="styles.close"
					tone="primary"
					:icon="IconCloseOutline16"
					:aria-label="t('close')"
					@click="emit('close')"
				/>
			</div>
			<div v-if="$slots.default" :class="[styles.main, mainClassName]">
				<slot></slot>
			</div>
			<div v-if="$slots.footer" :class="styles.footer">
				<slot name="footer"></slot>
			</div>
		</div>
	</div>
</Teleport>
</template>

<script lang="ts" setup>
import { onBeforeUnmount, onMounted, useId } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { IconCloseOutline16 } from './icons.js';
import IconButton from './IconButton.vue';
import { usePortalTarget } from './portal.js';
import styles from './Modal.module.css';

/** 当前打开的弹窗，后打开的在末尾；叠放时 Esc 只关闭最上层 */
const openModals: object[] = [];

const props = withDefaults(
	defineProps<{
		title: string
		closable?: boolean
		className?: string
		mainClassName?: string
	}>(),
	{ closable: false },
);

const emit = defineEmits<{ close: [] }>();

const t = useTranslate();
const portal = usePortalTarget();
const titleId = useId();

const token = {};
const onKeyDown = (event: KeyboardEvent) => {
	if (event.key === 'Escape' && openModals.at(-1) === token) {
		emit('close');
	}
};
onMounted(() => {
	openModals.push(token);
	window.document.addEventListener('keydown', onKeyDown);
});
onBeforeUnmount(() => {
	const index = openModals.indexOf(token);
	if (index >= 0) {
		openModals.splice(index, 1);
	}
	window.document.removeEventListener('keydown', onKeyDown);
});

const onOverlayMouseDown = (event: MouseEvent) => {
	if (event.target === event.currentTarget) {
		emit('close');
	}
};
void props;
</script>
