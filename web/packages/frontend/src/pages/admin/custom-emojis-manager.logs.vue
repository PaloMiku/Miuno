<!--
SPDX-FileCopyrightText: syuilo and other misskey contributors
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div>
	<div v-if="logs.length > 0" style="display:flex; flex-direction: column; overflow-y: scroll; gap: 16px;">
		<MkSwitch v-model="showingSuccessLogs">
			<template #label>{{ i18n.ts._customEmojisManager._logs.showSuccessLogSwitch }}</template>
		</MkSwitch>
		<div>
			<div v-if="filteredLogs.length > 0">
				<MkGrid
					:data="filteredLogs"
					:settings="setupGrid()"
				/>
			</div>
			<div v-else>
				{{ i18n.ts._customEmojisManager._logs.failureLogNothing }}
			</div>
		</div>
	</div>
	<div v-else>
		{{ i18n.ts._customEmojisManager._logs.logNothing }}
	</div>
</div>
</template>

<script setup lang="ts">
import { computed, ref, toRefs } from 'vue';
import { i18n } from '@/i18n.js';
import MkGrid from '@/components/grid/MkGrid.vue';
import MkSwitch from '@/components/MkSwitch.vue';
import { copyGridDataToClipboard } from '@/components/grid/grid-utils.js';

import type { RequestLogItem } from '@/pages/admin/custom-emojis-manager.impl.js';
import type { GridSetting } from '@/components/grid/grid.js';

function setupGrid(): GridSetting {
	return {
		row: {
			showNumber: false,
			selectable: false,
			contextMenuFactory: (row, context) => {
				return [
					{
						type: 'button',
						text: i18n.ts._customEmojisManager._gridCommon.copySelectionRows,
						icon: 'ti ti-copy',
						action: () => copyGridDataToClipboard(logs, context),
					},
				];
			},
		},
		cols: [
			{
				bindTo: 'failed', title: i18n.ts._customEmojisManager._archive.failed, type: 'boolean', editable: false, width: 50,
				valueTransformer(row) {
					return logs.value[row.index].failed;
				},
			},
			{
				bindTo: 'result', title: i18n.ts._adminPanel._emoji.result, type: 'text', editable: false, width: 90,
				valueTransformer(row) {
					const log = logs.value[row.index];
					return log.result ?? (log.failed ? 'failed' : 'success');
				},
			},
			{ bindTo: 'url', icon: 'ti-icons', type: 'image', editable: false, width: 'auto' },
			{ bindTo: 'name', title: i18n.ts.name, type: 'text', editable: false, width: 140 },
			{ bindTo: 'error', title: i18n.ts.logs, type: 'text', editable: false, width: 'auto' },
		],
		cells: {
			contextMenuFactory: (col, row, value, context) => {
				return [
					{
						type: 'button',
						text: i18n.ts._customEmojisManager._gridCommon.copySelectionRanges,
						icon: 'ti ti-copy',
						action: () => copyGridDataToClipboard(logs, context),
					},
				];
			},
		},
	};
}

const props = defineProps<{
	logs: RequestLogItem[];
}>();

const { logs } = toRefs(props);
const showingSuccessLogs = ref<boolean>(false);

const filteredLogs = computed(() => {
	const forceShowing = showingSuccessLogs.value;
	return logs.value.filter((log) => forceShowing || log.failed);
});
</script>
