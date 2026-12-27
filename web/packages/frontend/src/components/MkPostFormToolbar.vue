<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
	<div :class="$style.content">
		<div :class="$style.footerLeft">
			<button v-tooltip="i18n.ts.attachFile + ' (' + i18n.ts.upload + ')'" class="_button" :class="$style.footerButton" @click="emit('chooseFileFromPc', $event)">
				<i class="ti ti-photo-plus"></i>
			</button>
			<button v-tooltip="i18n.ts.attachFile + ' (' + i18n.ts.fromDrive + ')'" class="_button" :class="$style.footerButton" @click="emit('chooseFileFromDrive', $event)">
				<i class="ti ti-cloud-download"></i>
			</button>
			<button v-tooltip="i18n.ts.poll" class="_button" :class="[$style.footerButton, { [$style.footerButtonActive]: hasPoll }]" @click="emit('togglePoll')">
				<i class="ti ti-chart-arrows"></i>
			</button>
			<button v-tooltip="i18n.ts.useCw" class="_button" :class="[$style.footerButton, { [$style.footerButtonActive]: useCw }]" @click="emit('toggleCw')">
				<i class="ti ti-eye-off"></i>
			</button>
			<button v-if="showHashtags" v-tooltip="i18n.ts.hashtags" class="_button" :class="[$style.footerButton, { [$style.footerButtonActive]: withHashtags }]" @click="emit('toggleHashtags')">
				<i class="ti ti-hash"></i>
			</button>
			<button v-tooltip="i18n.ts.mention" class="_button" :class="$style.footerButton" @click="emit('insertMention')"><i class="ti ti-at"></i></button>
			<button v-if="showAddMfmFunction" v-tooltip="i18n.ts.addMfmFunction" class="_button" :class="$style.footerButton" @click="emit('insertMfmFunction', $event)">
				<i class="ti ti-palette"></i>
			</button>
			<button v-if="hasActions" v-tooltip="i18n.ts.plugins" class="_button" :class="$style.footerButton" @click="emit('showActions', $event)"><i class="ti ti-plug"></i></button>
		</div>
		<div :class="$style.footerRight">
			<button v-tooltip="i18n.ts.emoji" class="_button" :class="$style.footerButton" @click="emit('insertEmoji', $event)"><i class="ti ti-mood-happy"></i></button>
			<slot name="footerRight"></slot>
		</div>
	</div>
</template>

<script lang="ts" setup>
import { i18n } from '@/i18n.js';

defineProps<{
	hasPoll: boolean;
	useCw: boolean;
	withHashtags: boolean;
	showHashtags: boolean;
	showAddMfmFunction: boolean;
	hasActions: boolean;
}>();

const emit = defineEmits<{
	(ev: 'chooseFileFromPc', event: PointerEvent): void;
	(ev: 'chooseFileFromDrive', event: PointerEvent): void;
	(ev: 'togglePoll'): void;
	(ev: 'toggleCw'): void;
	(ev: 'toggleHashtags'): void;
	(ev: 'insertMention'): void;
	(ev: 'insertMfmFunction', event: PointerEvent): void;
	(ev: 'showActions', event: PointerEvent): void;
	(ev: 'insertEmoji', event: PointerEvent): void;
}>();
</script>

<style lang="scss" module>
.content {
	display: flex;
	flex: 1;
	align-items: flex-end;
}

.footerLeft {
	flex: 1;
	display: grid;
	grid-auto-flow: row;
	grid-template-columns: repeat(auto-fill, minmax(42px, 1fr));
	grid-auto-rows: 40px;
}

.footerRight {
	flex: 0;
	margin-left: auto;
	display: flex;
	flex-direction: row-reverse;
	align-items: stretch;

	> button {
		width: 42px;
		height: 40px;
	}
}

.footerButton {
	display: inline-block;
	padding: 0;
	margin: 0;
	font-size: 1em;
	width: auto;
	height: 100%;
	border-radius: 6px;

	&[aria-disabled='true'] {
		opacity: 0.45;
		cursor: not-allowed;
	}

	&:hover {
		background: var(--MI-overlay05);
	}

	&.footerButtonActive {
		color: var(--MI_THEME-accent);
	}
}

@container (max-width: 400px) {
	.footerLeft {
		grid-template-columns: repeat(auto-fill, minmax(34px, 1fr));
	}
	.footerRight > button {
		width: 36px;
	}
}

@media (max-width: 500px) {
	.content {
		min-width: 0;
	}

	.footerLeft {
		display: flex;
		overflow-x: auto;
		scrollbar-width: none;
	}

	.footerButton {
		flex: 0 0 44px;
		height: 44px;
	}
}
</style>
