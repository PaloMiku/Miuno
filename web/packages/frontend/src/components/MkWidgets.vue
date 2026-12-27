<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="$style.root" class="_gaps_s">
	<template v-if="edit">
		<header :class="$style.editHeader">
			<div :class="$style.editHeaderTitle"><i class="ti ti-apps"></i><span>{{ i18n.ts.editWidgets }}</span></div>
			<MkSelect v-model="widgetAdderSelected" :items="widgetAdderSelectedDef" data-testid="widget-select">
				<template #label>{{ i18n.ts.selectWidget }}</template>
			</MkSelect>
			<div :class="$style.editHeaderButtons">
				<MkButton primary data-testid="widget-add" :disabled="widgetAdderSelected == null" @click="addWidget"><i class="ti ti-plus"></i> {{ i18n.ts.add }}</MkButton>
				<MkButton @click="emit('exit')"><i class="ti ti-check"></i> {{ i18n.ts.close }}</MkButton>
			</div>
		</header>
		<MkDraggable
			:modelValue="props.widgets"
			direction="vertical"
			withGaps
			group="MkWidgets"
			@update:modelValue="v => emit('updateWidgets', v)"
		>
			<template #default="{ item }">
				<div v-if="hasWidgetPermission(item.name)" :class="$style.customizeContainer" data-testid="customize-container">
					<div :class="$style.customizeToolbar">
						<i class="ti ti-grip-vertical" :class="$style.customizeHandle"></i>
						<span :class="$style.customizeName">{{ widgetName(item) }}</span>
						<button v-tooltip.noDelay="i18n.ts.settings" :class="$style.customizeButton" :aria-label="i18n.ts.settings" @click.prevent.stop="configWidget(item.id)"><i class="ti ti-settings"></i></button>
						<button v-tooltip.noDelay="i18n.ts.remove" :class="[$style.customizeButton, $style.customizeRemoveButton]" data-testid="customize-container-remove" :aria-label="i18n.ts.remove" @click.prevent.stop="removeWidget(item)"><i class="ti ti-trash"></i></button>
					</div>
					<component :is="`widget-${item.name}`" :ref="(el: any) => widgetRefs[item.id] = el" :class="[$style.widget, $style.customizeWidget]" :widget="item" @updateProps="updateWidget(item.id, $event)"/>
				</div>
			</template>
		</MkDraggable>
	</template>
	<component :is="`widget-${widget.name}`" v-for="widget in _widgets" v-else :key="widget.id" :ref="(el: any) => widgetRefs[widget.id] = el" :class="$style.widget" :widget="widget" @updateProps="updateWidget(widget.id, $event)" @contextmenu.stop="onContextmenu(widget, $event)"/>
</div>
</template>

<script lang="ts">
export type Widget = {
	name: string;
	id: string;
	data: Record<string, any>;
};
export type DefaultStoredWidget = {
	place: string | null;
} & Widget;
</script>

<script lang="ts" setup>
import { computed } from 'vue';
import { isLink } from '@@/js/is-link.js';
import type { Component } from 'vue';
import { genId } from '@/utility/id.js';
import MkSelect from '@/components/MkSelect.vue';
import MkButton from '@/components/MkButton.vue';
import MkDraggable from '@/components/MkDraggable.vue';
import { widgets as widgetDefs, federationWidgets, moderatorWidgets } from '@/widgets/index.js';
import * as os from '@/os.js';
import { iAmModerator } from '@/i.js';
import { i18n } from '@/i18n.js';
import { instance } from '@/instance.js';
import { useMkSelect } from '@/composables/use-mkselect.js';

const props = defineProps<{
	widgets: Widget[];
	edit: boolean;
}>();

const hasWidgetPermission = (name: string) => iAmModerator || !moderatorWidgets.some(x => x === name);

const _widgetDefs = computed(() => {
	const permitted = widgetDefs.filter(hasWidgetPermission);
	if (instance.federation === 'none') {
		return permitted.filter(x => !federationWidgets.includes(x as any));
	} else {
		return permitted;
	}
});

const _widgets = computed(() => props.widgets.filter(x => _widgetDefs.value.includes(x.name as any)));

const emit = defineEmits<{
	(ev: 'updateWidgets', widgets: Widget[]): void;
	(ev: 'addWidget', widget: Widget): void;
	(ev: 'removeWidget', widget: Widget): void;
	(ev: 'updateWidget', widget: { id: Widget['id']; data: Widget['data']; }): void;
	(ev: 'exit'): void;
}>();

const widgetRefs = {} as Record<string, Component & { configure: () => void }>;

function widgetName(widget: Widget): string {
	return i18n.ts._widgets[widget.name as typeof widgetDefs[number]];
}

function configWidget(id: string) {
	widgetRefs[id]?.configure();
}

const {
	model: widgetAdderSelected,
	def: widgetAdderSelectedDef,
} = useMkSelect({
	items: computed(() => [{ label: i18n.ts.none, value: null }, ..._widgetDefs.value.map(x => ({ label: i18n.ts._widgets[x], value: x }))]),
	initialValue: null,
});

function addWidget() {
	if (widgetAdderSelected.value == null) return;

	emit('addWidget', {
		name: widgetAdderSelected.value,
		id: genId(),
		data: {},
	});

	widgetAdderSelected.value = null;
}

function removeWidget(widget: Widget) {
	emit('removeWidget', widget);
}

function updateWidget(id: Widget['id'], data: Widget['data']) {
	emit('updateWidget', { id, data });
}

function onContextmenu(widget: Widget, ev: PointerEvent) {
	const element = ev.target as HTMLElement | null;
	if (element && isLink(element)) return;
	if (element && (['INPUT', 'TEXTAREA', 'IMG', 'VIDEO', 'CANVAS'].includes(element.tagName) || element.attributes.getNamedItem('contenteditable') != null)) return;
	if (window.getSelection()?.toString() !== '') return;

	os.contextMenu([{
		type: 'label',
		text: widgetName(widget),
	}, {
		icon: 'ti ti-settings',
		text: i18n.ts.settings,
		action: () => {
			configWidget(widget.id);
		},
	}], ev);
}
</script>

<style lang="scss" module>
.root {
	container-type: inline-size;
}

.widget {
	contain: content;
}

.editHeader {
	display: flex;
	flex-direction: column;
	gap: 10px;
	padding: 12px;
	border-radius: var(--MI-radius);
	background: var(--MI_THEME-panel);
	box-shadow: 0 0 0 1px var(--MI_THEME-divider);
}

.editHeaderTitle {
	display: flex;
	align-items: center;
	gap: 6px;
	font-weight: bold;
	color: var(--MI_THEME-fg);
}

.editHeaderButtons {
	display: flex;
	gap: 8px;

	> * {
		flex: 1;
		min-width: 0;
	}
}

.customizeContainer {
	display: flex;
	flex-direction: column;
	gap: 6px;
	cursor: move;
	border-radius: var(--MI-radius);
	transition: box-shadow 0.2s ease;

	&:hover {
		box-shadow: 0 0 0 1.5px color-mix(in srgb, var(--MI_THEME-accent) 60%, transparent);
	}
}

.customizeToolbar {
	display: flex;
	align-items: center;
	gap: 4px;
	padding: 4px 4px 4px 10px;
	border-radius: var(--MI-radiusControl);
	background: var(--MI_THEME-panel);
	box-shadow: 0 0 0 1px var(--MI_THEME-divider);
	color: var(--MI_THEME-fg);
	font-size: 0.9em;
}

.customizeHandle {
	flex-shrink: 0;
	color: color-mix(in srgb, var(--MI_THEME-fg) 45%, transparent);
}

.customizeName {
	flex: 1;
	min-width: 0;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
	font-weight: bold;
}

.customizeButton {
	appearance: none;
	display: flex;
	align-items: center;
	justify-content: center;
	flex-shrink: 0;
	width: 28px;
	height: 28px;
	padding: 0;
	margin: 0;
	border: none;
	border-radius: 8px;
	background: transparent;
	color: color-mix(in srgb, var(--MI_THEME-fg) 65%, transparent);
	font: inherit;
	cursor: pointer;
	user-select: none;
	touch-action: manipulation;
	transition: background 0.15s ease, color 0.15s ease;

	&:hover {
		background: var(--MI_THEME-panelHighlight);
		color: var(--MI_THEME-fg);
	}
}

.customizeRemoveButton {
	&:hover {
		background: color-mix(in srgb, var(--MI_THEME-error) 14%, transparent);
		color: var(--MI_THEME-error);
	}
}

.customizeWidget {
	pointer-events: none;
	user-select: none;
	opacity: 0.65;
	transition: opacity 0.2s ease;
}
</style>
