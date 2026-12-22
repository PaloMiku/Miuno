<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div>
	<div :class="$style.label" @click="focus"><slot name="label"></slot></div>
	<div :class="[$style.input, { [$style.inline]: inline, [$style.disabled]: disabled || readonly, [$style.focused]: focused }]">
		<div :class="$style.prefix"><slot name="prefix"></slot></div>
		<select
			ref="nativeEl"
			v-model="model"
			v-adaptive-border
			:class="[$style.nativeSelect, { [$style.withPrefix]: $slots.prefix }]"
			:disabled="disabled || readonly"
			:required="required"
			@focus="focused = true"
			@blur="focused = false"
		>
			<template v-for="(item, itemIndex) in items" :key="itemIndex">
				<optgroup v-if="item.type === 'group'" :label="item.label ?? ''">
					<option v-for="(option, optionIndex) in item.items" :key="optionIndex" :value="option.value" :title="option.caption">{{ option.label }}</option>
				</optgroup>
				<option v-else :value="item.value" :title="item.caption">{{ item.label }}</option>
			</template>
		</select>
		<div :class="$style.suffix"><i class="ti ti-chevron-down" :class="$style.chevron"></i></div>
	</div>
	<div :class="$style.caption"><slot name="caption"></slot></div>
</div>
</template>

<script lang="ts">
import type { OptionValue } from '@/types/option-value.js';

export type ItemOption<T extends OptionValue = OptionValue> = {
	type?: 'option';
	value: T;
	label: string;
	caption?: string;
};

export type ItemGroup<T extends OptionValue = OptionValue> = {
	type: 'group';
	label?: string;
	items: ItemOption<T>[];
};

export type MkSelectItem<T extends OptionValue = OptionValue> = ItemOption<T> | ItemGroup<T>;

export type GetMkSelectValueType<T extends MkSelectItem> = T extends ItemGroup
	? T['items'][number]['value']
	: T extends ItemOption
		? T['value']
		: never;

export type GetMkSelectValueTypesFromDef<T extends MkSelectItem[]> = T[number] extends MkSelectItem
	? GetMkSelectValueType<T[number]>
	: never;
</script>

<script lang="ts" setup generic="const ITEMS extends MkSelectItem[], MODELT extends OptionValue">
import { onMounted, nextTick, ref, toRefs, useTemplateRef } from 'vue';

const props = defineProps<{
	items: ITEMS;
	required?: boolean;
	readonly?: boolean;
	disabled?: boolean;
	placeholder?: string;
	autofocus?: boolean;
	inline?: boolean;
	small?: boolean;
	large?: boolean;
}>();

type ModelTChecked = MODELT & (
	MODELT extends GetMkSelectValueTypesFromDef<ITEMS>
		? unknown
		: 'Error: The type of model does not match the type of items.'
);

const model = defineModel<ModelTChecked>({ required: true });

const { autofocus } = toRefs(props);
const focused = ref(false);
const nativeEl = useTemplateRef<HTMLSelectElement>('nativeEl');
const height =
	props.small ? 33 :
	props.large ? 39 :
	36;

const focus = () => {
	nativeEl.value?.focus();
};

onMounted(() => {
	nextTick(() => {
		if (autofocus.value) {
			focus();
		}
	});
});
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

.caption {
	font-size: 0.85em;
	padding: 8px 0 0 0;
	color: color(from var(--MI_THEME-fg) srgb r g b / 0.75);

	&:empty {
		display: none;
	}
}

.input {
	position: relative;
	cursor: pointer;

	&.inline {
		display: inline-block;
		margin: 0;
	}

	&.focused {
		> .nativeSelect {
			border-color: var(--MI_THEME-accent) !important;
			//box-shadow: 0 0 0 4px var(--MI_THEME-focus);
		}
	}

	&.disabled {
		opacity: 0.7;

		&,
		> .nativeSelect {
			cursor: not-allowed !important;
		}
	}

	&:focus {
		outline: none;
	}

	&:hover {
		> .nativeSelect {
			border-color: var(--MI_THEME-inputBorderHover) !important;
		}
	}
}

.nativeSelect {
	appearance: none;
	-webkit-appearance: none;
	display: block;
	width: 100%;
	height: v-bind("height + 'px'");
	margin: 0;
	padding: 0 36px 0 12px;
	font: inherit;
	font-weight: normal;
	font-size: 1em;
	color: var(--MI_THEME-fg);
	background: var(--MI_THEME-panel);
	border: solid 1px var(--MI_THEME-panel);
	border-radius: 6px;
	outline: none;
	box-shadow: none;
	box-sizing: border-box;
	text-overflow: ellipsis;
	transition: border-color 0.1s ease-out;
	cursor: pointer;

	&.withPrefix {
		padding-left: 36px;
	}
}

.nativeSelect:disabled {
	cursor: not-allowed;
}

.nativeSelect option,
.nativeSelect optgroup {
	color: var(--MI_THEME-fg);
	background: var(--MI_THEME-panel);
}

.prefix,
.suffix {
	display: flex;
	align-items: center;
	position: absolute;
	z-index: 1;
	top: 0;
	padding: 0 12px;
	font-size: 1em;
	height: v-bind("height + 'px'");
	min-width: 16px;
	max-width: 150px;
	overflow: hidden;
	white-space: nowrap;
	text-overflow: ellipsis;
	box-sizing: border-box;
	pointer-events: none;

	&:empty {
		display: none;
	}
}

.prefix {
	left: 0;
	padding-right: 6px;
}

.suffix {
	right: 0;
	padding-left: 6px;
}

.chevron {
	transition: transform 0.1s ease-out;
}
</style>
