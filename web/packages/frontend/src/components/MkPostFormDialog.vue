<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkModal
	ref="modal"
	:preferType="'dialog'"
	@click="onBgClick()"
	@closed="onModalClosed()"
	@esc="onEsc"
>
	<MkPostForm
		ref="form"
		:class="$style.form"
		class="_popup"
		v-bind="props"
		autofocus
		freezeAfterPosted
		@posted="onPosted"
		@cancel="_close()"
		@esc="_close()"
	/>
</MkModal>
</template>

<script lang="ts" setup>
import { onMounted, onBeforeUnmount, ref, useTemplateRef } from 'vue';
import type { PostFormProps } from '@/types/post-form.js';
import MkModal from '@/components/MkModal.vue';
import MkPostForm from '@/components/MkPostForm.vue';

const props = withDefaults(defineProps<PostFormProps & {
	instant?: boolean;
	fixed?: boolean;
	autofocus?: boolean;
}>(), {
	initialLocalOnly: undefined,
});

const emit = defineEmits<{
	(ev: 'closed'): void;
}>();

const modal = useTemplateRef('modal');
const form = useTemplateRef('form');

const viewport = window.visualViewport;
const viewportHeight = ref('100dvh');
const viewportTop = ref('0px');

function fitKeyboard(): void {
	if (!viewport || viewport.scale !== 1) return;
	viewportHeight.value = viewport.height + 'px';
	viewportTop.value = viewport.offsetTop + 'px';
}

onMounted(() => {
	fitKeyboard();
	viewport?.addEventListener('resize', fitKeyboard);
	viewport?.addEventListener('scroll', fitKeyboard);
});

onBeforeUnmount(() => {
	viewport?.removeEventListener('resize', fitKeyboard);
	viewport?.removeEventListener('scroll', fitKeyboard);
});

function onPosted() {
	modal.value?.close({
		useSendAnimation: true,
	});
}

async function _close() {
	const canClose = await form.value?.canClose();
	if (!canClose) return;
	form.value?.abortUploader();
	modal.value?.close();
}

function onEsc() {
	_close();
}

function onBgClick() {
	_close();
}

function onModalClosed() {
	emit('closed');
}
</script>

<style lang="scss" module>
.form {
	width: 100%;
	max-width: 520px;
	margin: 0 auto auto auto;
}

@media (max-width: 500px) {
	.form {
		position: absolute;
		--sheet-height: min(max(50dvh, 300px), v-bind(viewportHeight));
		--composer-min-height: max(110px, var(--sheet-height) - 220px);
		top: calc(v-bind(viewportTop) + v-bind(viewportHeight) - var(--sheet-height));
		left: 0;
		height: var(--sheet-height);
		box-sizing: border-box;
		margin: 0;
		border-radius: 20px 20px 0 0;
		padding-bottom: env(safe-area-inset-bottom, 0px);
		display: flex;
		flex-direction: column;
		overflow-y: auto;
		font-size: 16px;
		overscroll-behavior: contain;

		> * {
			flex-shrink: 0;
		}

		> header, > footer {
			position: sticky;
			background: var(--MI_THEME-popup);
		}

		> header {
			top: 0;
		}

		> footer {
			margin-top: auto;
			bottom: 0;
			z-index: 2;
			border-top: 1px solid var(--MI_THEME-divider);
		}
	}
}
</style>
