<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="{ [$style.vertical]: vertical }" role="radiogroup">
	<div :class="$style.label">
		<slot name="label"></slot>
	</div>

	<div :class="$style.body">
		<label
			v-for="option in options"
			:key="getKey(option.value)"
			v-adaptive-border
			:class="[$style.optionRoot, { [$style.disabled]: option.disabled, [$style.checked]: model === option.value }]"
		>
			<input
				type="radio"
				:name="groupName"
				:value="option.value ?? undefined"
				:checked="model === option.value"
				:disabled="option.disabled"
				:class="$style.optionInput"
				@change="model = option.value"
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
		</label>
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
import { useId } from 'vue';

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
const groupName = useId();

function getKey(value: OptionValue): PropertyKey {
	if (value === null) return '___null___';
	return value;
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
	padding: 2px;
	border-radius: 9px;
	background-color: color-mix(in srgb, var(--MI_THEME-fg) 4%, transparent);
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
	align-items: stretch;
}

.optionRoot {
	position: relative;
	display: inline-flex;
	flex: 1 0 auto;
	align-items: center;
	justify-content: center;
	box-sizing: border-box;
	min-width: 44px;
	max-width: 100%;
	min-height: 30px;
	padding: 4px 11px;
	border-radius: 7px;
	font-size: 90%;
	font-weight: 500;
	line-height: 1.3;
	text-align: left;
	color: color-mix(in srgb, var(--MI_THEME-fg) 72%, transparent);
	white-space: normal;
	overflow-wrap: anywhere;
	cursor: pointer;
	transition: background-color 0.15s ease, color 0.15s ease;
	user-select: none;

	@media (max-width: 340px) {
		min-width: 0;
		padding: 6px 8px;
	}

	&.disabled {
		opacity: 0.45;
		cursor: not-allowed !important;
	}

	&:hover {
		background-color: color-mix(in srgb, var(--MI_THEME-fg) 6%, transparent);
		color: var(--MI_THEME-fg);
	}

	&:has(.optionInput:focus-visible) {
		outline: 2px solid var(--MI_THEME-focus);
		outline-offset: 1px;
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

.vertical > .body > .optionRoot {
	flex: 0 0 auto;
	justify-content: flex-start;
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
	transition: color 0.15s ease;
}

.optionIcon {
	flex-shrink: 0;
}
</style>
