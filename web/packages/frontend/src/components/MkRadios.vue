<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="{ [$style.vertical]: vertical }">
	<div :class="$style.label">
		<slot name="label"></slot>
	</div>

	<div :class="$style.body">
		<div
			v-for="option in options"
			:key="getKey(option.value)"
			v-adaptive-border
			:class="[$style.optionRoot, { [$style.disabled]: option.disabled, [$style.checked]: model === option.value }]"
			:aria-checked="model === option.value"
			:aria-disabled="option.disabled"
			role="checkbox"
			@click="toggle(option)"
		>
			<input
				type="radio"
				:disabled="option.disabled"
				:class="$style.optionInput"
			>
			<span :class="$style.optionButton">
				<span></span>
			</span>
			<div :class="$style.optionContent">
				<i v-if="option.icon" :class="[$style.optionIcon, option.icon]" :style="option.iconStyle"></i>
				<div>
					<slot v-if="option.slotId != null" :name="`option-${option.slotId as SlotNames}`"></slot>
					<template v-else>
						<div :style="option.labelStyle">{{ option.label ?? option.value }}</div>
						<div v-if="option.caption" :class="$style.optionCaption">{{ option.caption }}</div>
					</template>
				</div>
			</div>
		</div>
	</div>

	<div :class="$style.caption">
		<slot name="caption"></slot>
	</div>
</div>
</template>

<script lang="ts">
import type { StyleValue } from 'vue';
import type { OptionValue } from '@/types/option-value.js';

export type MkRadiosOption<T = OptionValue, S = string> = {
	value: T;
	slotId?: S;
	label?: string;
	labelStyle?: StyleValue;
	icon?: string;
	iconStyle?: StyleValue;
	caption?: string;
	disabled?: boolean;
};
</script>

<script setup lang="ts" generic="const T extends MkRadiosOption">
defineProps<{
	options: T[];
	vertical?: boolean;
}>();

type SlotNames = NonNullable<T extends MkRadiosOption<any, infer U> ? U : never>;

defineSlots<{
	label?: () => void;
	caption?: () => void;
} & {
	[K in `option-${SlotNames}`]: () => void;
}>();

const model = defineModel<T['value']>({ required: true });

function getKey(value: OptionValue): PropertyKey {
	if (value === null) return '___null___';
	return value;
}

function toggle(o: MkRadiosOption): void {
	if (o.disabled) return;
	model.value = o.value;
}
</script>

<style lang="scss" module>
.label {
	font-size: 0.85em;
	padding: 0 0 8px 0;
	user-select: none;

	&:empty {
		display: none;
	}
}

.body {
	display: inline-flex;
	flex-wrap: wrap;
	gap: 2px;
	max-width: 100%;
	box-sizing: border-box;
	padding: 3px;
	border-radius: var(--MI-radiusControl);
	background-color: var(--MI_THEME-panel);
	box-shadow: inset 0 0 0 1px var(--MI_THEME-divider);
}

.caption {
	font-size: 0.85em;
	padding: 8px 0 0 0;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.75);

	&:empty {
		display: none;
	}
}

.vertical > .body {
	flex-direction: column;
	flex-wrap: nowrap;
	border-radius: var(--MI-radius);
}

.optionRoot {
	position: relative;
	display: inline-flex;
	flex: 1 0 auto;
	align-items: center;
	justify-content: center;
	text-align: left;
	cursor: pointer;
	box-sizing: border-box;
	padding: 6px 12px;
	min-width: 48px;
	max-width: 100%;
	border-radius: var(--MI-radiusControl);
	font-size: 90%;
	white-space: normal;
	overflow-wrap: anywhere;
	transition: background-color 0.2s, color 0.2s;
	user-select: none;

	@media (max-width: 340px) {
		min-width: 0;
		padding: 6px 8px;
	}

	&.disabled {
		opacity: 0.6;
		cursor: not-allowed !important;
	}

	&:hover {
		background-color: color-mix(in srgb, var(--MI_THEME-fg) 6%, transparent);
	}

	&:focus-within {
		outline: none;
		box-shadow: 0 0 0 2px var(--MI_THEME-focus);
	}

	&.checked {
		background-color: var(--MI_THEME-accentedBg) !important;
		color: var(--MI_THEME-accent);
		cursor: default !important;

		.optionCaption {
			color: color(from var(--MI_THEME-accent) srgb r g b / 0.75);
		}
	}
}

.optionInput {
	position: absolute;
	width: 0;
	height: 0;
	opacity: 0;
	margin: 0;
}

.optionButton {
	display: none;
}

.optionContent {
	display: flex;
	align-items: center;
	min-width: 0;
	gap: 6px;

	> div {
		min-width: 0;
	}
}

.optionCaption {
	font-size: 0.85em;
	padding: 2px 0 0 0;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.75);
	transition: all 0.2s;
}

.optionIcon {
	flex-shrink: 0;
}
</style>
