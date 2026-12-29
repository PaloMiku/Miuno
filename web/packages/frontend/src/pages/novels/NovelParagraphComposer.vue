<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkModal ref="modal" preferType="drawer" @opened="input?.focus()" @click="cancel" @esc="cancel" @closed="emit('closed')">
	<div :class="$style.sheet" role="dialog" aria-modal="true" :aria-label="t.writeParagraphComment">
		<header :class="$style.header">
			<strong>{{ t.writeParagraphComment }}</strong>
			<button class="_button" type="button" :disabled="saving" :aria-label="i18n.ts.close" @click="cancel">
				<i class="ti ti-x"></i>
			</button>
		</header>
		<blockquote :class="$style.quote">{{ quote }}</blockquote>
		<form v-if="$i" :class="$style.form" @submit.prevent="submit">
			<textarea
				ref="input"
				v-model="body"
				:class="$style.input"
				:aria-label="t.writeParagraphComment"
				:placeholder="t.commentPlaceholder"
				:disabled="saving"
				maxlength="2000"
				rows="1"
				@input="resizeInput"
				@keydown.esc.stop="cancel"
			></textarea>
			<MkButton
				type="submit" primary rounded iconOnly
				:class="$style.send"
				:disabled="saving || !body.trim()"
				:wait="saving"
				:aria-label="t.commentSubmit"
				:title="t.commentSubmit"
			>
				<i class="ti ti-send" aria-hidden="true"></i>
			</MkButton>
			<span v-if="failed" role="alert" :class="$style.error">{{ t.commentFailed }}</span>
		</form>
		<div v-else>
			{{ t.commentLoginRequired }}
			<MkA to="/signin" class="_link">{{ i18n.ts.login }}</MkA>
		</div>
	</div>
</MkModal>
</template>

<script lang="ts" setup>
import { ref, useTemplateRef } from 'vue';
import { createParagraphComment } from './books.js';
import MkA from '@/components/global/MkA.vue';
import MkButton from '@/components/MkButton.vue';
import MkModal from '@/components/MkModal.vue';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';

const props = defineProps<{ chapterId: string; index: number; quote: string }>();
const emit = defineEmits<{ posted: []; closed: [] }>();
const t = i18n.ts._novels;
const modal = useTemplateRef('modal');
const input = useTemplateRef('input');
const body = ref('');
const saving = ref(false);
const failed = ref(false);

function resizeInput(): void {
	const el = input.value;
	if (!el || window.CSS.supports('field-sizing', 'content')) return;
	el.style.height = 'auto';
	el.style.height = (el.scrollHeight + el.offsetHeight - el.clientHeight) + 'px';
}

function cancel(): void {
	if (!saving.value) modal.value?.close();
}

async function submit(): Promise<void> {
	const text = body.value.trim();
	if (!text || saving.value) return;
	saving.value = true;
	failed.value = false;
	try {
		await createParagraphComment(props.chapterId, props.index, text);
	} catch {
		saving.value = false;
		failed.value = true;
		return;
	}
	emit('posted');
	modal.value?.close({ useSendAnimation: true });
}
</script>

<style lang="scss" module>
.sheet {
	box-sizing: border-box;
	display: grid;
	gap: 8px;
	width: min(560px, 100%);
	margin-inline: auto;
	max-height: 90dvh;
	overflow: auto;
	padding: 10px 16px max(12px, env(safe-area-inset-bottom, 0px));
	border-radius: 16px 16px 0 0;
	background: var(--MI_THEME-panel);
	color: var(--MI_THEME-fg);
}

.header {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
}

.header button {
	width: 28px;
	height: 28px;
}

.quote {
	display: -webkit-box;
	-webkit-line-clamp: 2;
	-webkit-box-orient: vertical;
	overflow: hidden;
	overflow-wrap: anywhere;
	margin: 0;
	padding-inline-start: 10px;
	border-inline-start: 3px solid var(--MI_THEME-accent);
	font-size: 0.86em;
	line-height: 1.6;
	opacity: 0.7;
}

.form {
	display: grid;
	grid-template-columns: minmax(0, 1fr) auto;
	align-items: end;
	gap: 6px 8px;
	min-width: 0;
}

.form .send {
	width: 40px;
	height: 40px;
}

.input {
	box-sizing: border-box;
	width: 100%;
	min-width: 0;
	padding: 8px 10px;
	border: 1px solid var(--MI_THEME-divider);
	border-radius: 10px;
	background: var(--MI_THEME-bg);
	color: inherit;
	font: inherit;
	line-height: 1.4;
	resize: none;
	field-sizing: content;
	min-height: max(40px, 1lh + 18px);
	max-height: min(calc(6lh + 18px), 40dvh);
	overflow-y: auto;
	overscroll-behavior: contain;

	&:placeholder-shown {
		height: calc(1lh + 18px);
	}

	&:focus {
		outline: 1px solid var(--MI_THEME-accent);
	}
}

.error {
	grid-column: 1 / -1;
	font-size: 0.8em;
	color: var(--MI_THEME-error);
}
</style>
