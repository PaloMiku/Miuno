<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<Teleport :to="teleportTarget">
	<dialog
		ref="dialogEl"
		:class="styles.overlay"
		:aria-labelledby="titleId"
		tabindex="-1"
		@mousedown="onOverlayMouseDown"
		@cancel.prevent="onCancel"
	>
		<div :class="[styles.content, className]">
			<div v-if="title || closable || $slots.title" :class="styles.header">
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
		<div ref="layerPortalTarget" :class="styles.layerPortalTarget"></div>
	</dialog>
</Teleport>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, useId, useTemplateRef, watch } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { IconCloseOutline16 } from './icons.js';
import IconButton from './IconButton.vue';
import {
	providePortalTarget,
	registerTopLayerTarget,
	usePortalTarget,
} from './portal.js';
import styles from './Modal.module.css';

const props = withDefaults(
	defineProps<{
		title?: string
		closable?: boolean
		className?: string
		mainClassName?: string
	}>(),
	{ closable: false },
);

const emit = defineEmits<{ close: [] }>();

const t = useTranslate();
const portal = usePortalTarget();
const teleportTarget = computed(() => portal.value ?? 'body');
const dialogEl = useTemplateRef('dialogEl');
const layerPortalTarget = useTemplateRef('layerPortalTarget');
providePortalTarget(layerPortalTarget);
const titleId = useId();

let releaseTopLayerTarget: (() => void) | null = null;

function openDialog() {
	const el = dialogEl.value;
	if (!(el instanceof HTMLDialogElement) || el.open || !el.isConnected) return;
	el.showModal();
	if (layerPortalTarget.value != null) {
		releaseTopLayerTarget = registerTopLayerTarget(layerPortalTarget.value);
	}
}

function closeDialog() {
	const el = dialogEl.value;
	if (el instanceof HTMLDialogElement && el.open) {
		el.close();
	}
	releaseTopLayerTarget?.();
	releaseTopLayerTarget = null;
}

watch(dialogEl, (el) => {
	if (el != null) openDialog();
}, { flush: 'post' });

onMounted(() => {
	openDialog();
});
onBeforeUnmount(() => {
	closeDialog();
});

const onCancel = () => {
	emit('close');
};

const onOverlayMouseDown = (event: MouseEvent) => {
	if (event.target === event.currentTarget) {
		emit('close');
	}
};
void props;
</script>
