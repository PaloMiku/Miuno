<!--
SPDX-FileCopyrightText: syuilo and other misskey contributors
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkWindow
	ref="uiWindow"
	:initialWidth="400"
	:initialHeight="500"
	:canResize="true"
	@closed="emit('closed')"
>
	<template #header>
		<i class="ti ti-search" style="margin-right: 0.5em;"></i> {{ i18n.ts.search }}
	</template>
	<div :class="$style.root">
		<div class="_spacer">
			<div class="_gaps">
				<div class="_gaps_s">
					<MkInput
						v-model="model.name"
						type="search"
						autocapitalize="off"
					>
						<template #label>{{ i18n.ts.name }}</template>
					</MkInput>
					<MkInput
						v-model="model.category"
						type="search"
						autocapitalize="off"
					>
						<template #label>{{ i18n.ts.category }}</template>
					</MkInput>
					<MkInput
						v-model="model.aliases"
						type="search"
						autocapitalize="off"
					>
						<template #label>{{ i18n.ts._customEmojisManager._filter.aliases }}</template>
					</MkInput>

					<MkInput
						v-model="model.type"
						type="search"
						autocapitalize="off"
					>
						<template #label>{{ i18n.ts._adminPanel._emoji.type }}</template>
					</MkInput>
					<MkInput
						v-model="model.license"
						type="search"
						autocapitalize="off"
					>
						<template #label>{{ i18n.ts.license }}</template>
					</MkInput>
					<MkSelect
						v-model="model.sensitive"
						:items="[
							{ label: '-', value: null },
							{ label: 'true', value: 'true' },
							{ label: 'false', value: 'false' },
						]"
					>
						<template #label>{{ i18n.ts.sensitive }}</template>
					</MkSelect>

					<MkSelect
						v-model="model.localOnly"
						:items="[
							{ label: '-', value: null },
							{ label: 'true', value: 'true' },
							{ label: 'false', value: 'false' },
						]"
					>
						<template #label>{{ i18n.ts.localOnly }}</template>
					</MkSelect>
					<MkInput
						v-model="model.updatedAtFrom"
						type="date"
						autocapitalize="off"
					>
						<template #label>{{ i18n.ts._customEmojisManager._filter.updatedAtFrom }}</template>
					</MkInput>
					<MkInput
						v-model="model.updatedAtTo"
						type="date"
						autocapitalize="off"
					>
						<template #label>{{ i18n.ts._customEmojisManager._filter.updatedAtTo }}</template>
					</MkInput>

					<MkInput
						v-model="queryRolesText"
						type="text"
						readonly
						autocapitalize="off"
						@click="onQueryRolesEditClicked"
					>
						<template #label>{{ i18n.ts.role }}</template>
						<template #suffix><i class="ti ti-pencil"></i></template>
					</MkInput>
				</div>
				<MkFolder :spacerMax="8" :spacerMin="8">
					<template #icon><i class="ti ti-arrows-sort"></i></template>
					<template #label>{{ i18n.ts._customEmojisManager._gridCommon.sortOrder }}</template>
					<MkSortOrderEditor
						:baseOrderKeyNames="gridSortOrderKeys"
						:currentOrders="sortOrders"
						:maxOrders="MAX_SORT_KEYS"
						@update="onSortOrderUpdate"
					/>
					<p v-if="sortOrders.length >= MAX_SORT_KEYS" :class="$style.sortLimit">
						{{ i18n.tsx._customEmojisManager._gridCommon.sortOrderLimit({ max: MAX_SORT_KEYS }) }}
					</p>
				</MkFolder>
			</div>
		</div>
		<div :class="$style.footerActions">
			<MkButton primary @click="onSearchRequest">
				{{ i18n.ts.search }}
			</MkButton>
			<MkButton @click="onQueryResetButtonClicked">
				{{ i18n.ts.reset }}
			</MkButton>
		</div>
	</div>
</MkWindow>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import MkWindow from '@/components/MkWindow.vue';
import MkInput from '@/components/MkInput.vue';
import MkSelect from '@/components/MkSelect.vue';
import MkButton from '@/components/MkButton.vue';
import MkFolder from '@/components/MkFolder.vue';
import MkSortOrderEditor from '@/components/MkSortOrderEditor.vue';

import {
	cloneSearchQuery,
	cloneSortOrders,
	createEmptySearchQuery,
	gridSortOrderKeys,
	MAX_SORT_KEYS,
} from './custom-emojis-manager.impl.js';

import { i18n } from '@/i18n.js';
import * as os from '@/os.js';

import type { EmojiSearchQuery } from './custom-emojis-manager.impl.js';
import type { SortOrder } from '@/components/MkSortOrderEditor.define.js';
import type { GridSortOrderKey } from './custom-emojis-manager.impl.js';

export type EmojiSearchSubmit = {
	query: EmojiSearchQuery;
	sortOrders: SortOrder<GridSortOrderKey>[];
};

const props = defineProps<{
	query: EmojiSearchQuery;
	sortOrders: SortOrder<GridSortOrderKey>[];
}>();

const emit = defineEmits<{
	(ev: 'closed'): void;
	(ev: 'submit', value: EmojiSearchSubmit): void;
}>();

// A draft copy: typing and sorting here must not change the applied query
// until Search (or Reset) is pressed. Closing the window discards the draft.
const uiWindow = ref<InstanceType<typeof MkWindow>>();
const model = ref<EmojiSearchQuery>(cloneSearchQuery(props.query));
const sortOrders = ref<SortOrder<GridSortOrderKey>[]>(cloneSortOrders(props.sortOrders));
const queryRolesText = computed(() => model.value.roles.map(it => it.name).join(','));

function onSortOrderUpdate(orders: SortOrder<GridSortOrderKey>[]) {
	sortOrders.value = cloneSortOrders(orders);
}

function apply(query: EmojiSearchQuery, orders: SortOrder<GridSortOrderKey>[]) {
	emit('submit', {
		query: cloneSearchQuery(query),
		sortOrders: cloneSortOrders(orders),
	});
	uiWindow.value?.close();
}

function onSearchRequest() {
	apply(model.value, sortOrders.value);
}

// Reset is an explicit action, so it applies immediately: clearing the fields
// only in this window while the list kept filtering would show stale results.
function onQueryResetButtonClicked() {
	model.value = createEmptySearchQuery(model.value.limit);
	sortOrders.value = [];
	apply(model.value, sortOrders.value);
}

async function onQueryRolesEditClicked() {
	const result = await os.selectRole({
		initialRoleIds: model.value.roles.map(it => it.id),
		title: i18n.ts._customEmojisManager._local._list.dialogSelectRoleTitle,
		publicOnly: true,
	});
	if (result.canceled) {
		return;
	}

	model.value.roles = result.result;
}
</script>

<style module>
.root {
	position: relative;
}

.footerActions {
	position: sticky;
	bottom: 0;
	padding: var(--MI-margin);
	background-color: var(--MI_THEME-bg);
	display: flex;
	gap: 8px;
	z-index: 1;
}

.sortLimit {
	margin: 8px 0 0;
	font-size: 0.85em;
	opacity: 0.75;
}
</style>
