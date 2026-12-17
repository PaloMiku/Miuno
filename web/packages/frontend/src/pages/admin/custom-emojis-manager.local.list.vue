<!--
SPDX-FileCopyrightText: syuilo and other misskey contributors
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkStickyContainer>
	<template #header>
		<MkPageHeader :overridePageMetadata="headerPageMetadata" :actions="headerActions"/>
	</template>
	<template #default>
		<div class="_gaps" :class="$style.main">
			<div v-if="gridItems.length > 0 || !initialLoading" :class="$style.toolbar">
				<div :class="$style.viewSwitch" role="group">
					<button
						class="_button"
						:class="[$style.viewButton, emojiViewMode === 'card' && $style.viewButtonActive]"
						:title="i18n.ts._customEmojisManager._local._list.viewCard"
						@click="setEmojiViewMode('card')"
					><i class="ti ti-layout-grid"></i></button>
					<button
						class="_button"
						:class="[$style.viewButton, emojiViewMode === 'table' && $style.viewButtonActive]"
						:title="i18n.ts._customEmojisManager._local._list.viewTable"
						@click="setEmojiViewMode('table')"
					><i class="ti ti-table"></i></button>
				</div>
				<MkButton v-if="emojiViewMode === 'card'" small :active="selectMode" @click="selectMode = !selectMode">
					{{ selectMode ? i18n.ts._customEmojisManager._local._list.selectModeOff : i18n.ts._customEmojisManager._local._list.selectModeOn }}
				</MkButton>
				<div :class="$style.toolbarSpacer"></div>
				<span v-if="selectMode && deleteItemsCount > 0" :class="$style.toolbarCount">
					{{ i18n.tsx._customEmojisManager._local._list.selectedCount({ count: deleteItemsCount }) }}
				</span>
			</div>

			<EmojiFilterChips
				v-if="activeFilters.length > 0 || sortLabel != null"
				:filters="activeFilters"
				:sortLabel="sortLabel"
				showClearAll
				@clear="onClearFilter"
				@clearAll="onClearSearchButtonClicked"
			/>

			<div v-if="initialLoading" :class="$style.loading">
				<MkLoading/>
			</div>

			<template v-else>
				<div v-if="listError && gridItems.length === 0" :class="$style.errorPanel">
					<div :class="$style.errorTitle">
						<i class="ti ti-alert-triangle"></i> {{ i18n.ts._customEmojisManager._gridCommon.loadFailedTitle }}
					</div>
					<div>{{ listError.message }}</div>
					<div v-if="listError.code || listError.errorId" :class="$style.errorDetail">
						<span v-if="listError.code">{{ listError.code }}</span>
						<span v-if="listError.errorId">ID: {{ listError.errorId }}</span>
					</div>
					<div :class="$style.errorActions">
						<MkButton v-if="listError.retryable" primary @click="loadList()">{{ i18n.ts.retry }}</MkButton>
						<MkButton @click="onClearSearchButtonClicked">{{ i18n.ts._customEmojisManager._gridCommon.clearSearch }}</MkButton>
					</div>
				</div>

				<div v-else-if="listError" :class="$style.errorBanner">
					<div :class="$style.errorBannerText">
						<i class="ti ti-alert-triangle"></i>
						{{ i18n.ts._customEmojisManager._gridCommon.refreshFailed }}
						<span :class="$style.errorDetail">{{ listError.message }}<template v-if="listError.code"> ({{ listError.code }})</template></span>
					</div>
					<MkButton v-if="listError.retryable" small @click="loadList()">{{ i18n.ts.retry }}</MkButton>
				</div>

				<div v-if="gridItems.length === 0 && !listError" :class="$style.empty">
					<div>{{ i18n.ts._customEmojisManager._gridCommon.emptyResult }}</div>
					<MkButton @click="onClearSearchButtonClicked">{{ i18n.ts._customEmojisManager._gridCommon.clearSearch }}</MkButton>
				</div>

				<div v-else-if="gridItems.length > 0 && emojiViewMode === 'card'" :class="$style.grid">
					<EmojiCardView
						:items="cardItems"
						:changedIds="changedIds"
						:selectMode="selectMode"
						@open="openEditPanel"
						@toggle="toggleCardSelection"
					/>
				</div>

				<div v-else-if="gridItems.length > 0" :class="$style.grid">
					<MkGrid :data="gridItems" :settings="setupGrid()" @event="onGridEvent"/>
				</div>
			</template>
		</div>
	</template>

	<template #footer>
		<div v-if="gridItems.length > 0" :class="$style.footer">
			<div :class="$style.left">
				<MkButton danger :disabled="submitting || deleting" @click="onDeleteButtonClicked">
					{{ i18n.ts.delete }} ({{ deleteItemsCount }})
				</MkButton>
			</div>

			<div :class="$style.center">
				<MkPagingButtons :current="currentPage" :max="Math.max(allPages, 1)" :buttonCount="5" @pageChanged="onPageChanged"/>
			</div>

			<div :class="$style.right">
				<MkButton primary :disabled="updateButtonDisabled || submitting || deleting" @click="onUpdateButtonClicked">
					{{ i18n.ts.update }} ({{ updatedItemsCount }})
				</MkButton>
				<MkButton :disabled="submitting || deleting" @click="onGridResetButtonClicked">{{ i18n.ts.reset }}</MkButton>
			</div>
		</div>
	</template>
</MkStickyContainer>

<EmojiEditPanel
	v-if="editingRow != null"
	ref="editPanel"
	:item="editingRow"
	:otherNames="otherEmojiNames"
	:saving="editingSaving"
	:deleting="deleting"
	:error="editingError"
	@save="onEditPanelSave"
	@delete="onEditPanelDelete"
	@closed="onEditPanelClosed"
/>
</template>

<script lang="ts">
import type { SortOrder } from '@/components/MkSortOrderEditor.define.js';
import type { GridSortOrderKey } from './custom-emojis-manager.impl.js';
import type { PageHeaderItem } from '@/types/page-header.js';

export type { EmojiSearchQuery } from './custom-emojis-manager.impl.js';
</script>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useCssModule, useTemplateRef } from 'vue';
import * as Misskey from 'misskey-js';
import type { RequestLogItem } from '@/pages/admin/custom-emojis-manager.impl.js';
import type { GridCellValidationEvent, GridCellValueChangeEvent, GridEvent } from '@/components/grid/grid-event.js';
import type { GridSetting } from '@/components/grid/grid.js';
import * as os from '@/os.js';
import { toast } from '@/os.js';
import {
	applyEditPatch,
	buildListSignature,
	cloneGridItem,
	cloneSearchQuery,
	cloneSortOrders,
	createEmptySearchQuery,
	describeApiError,
	gridItemChanged,
	expectedUpdatedAtOf,
	gridItemToUpdatePayload,
	isDraftBasedOnOlderServerRow,
	runWithConcurrency,
	sortOrdersToSortKeys,
	toCardItem,
	toGridItem,
	triStateToBooleanFilter,
	updatePayloadMatchesServer,
	roleIdsParser,
} from '@/pages/admin/custom-emojis-manager.impl.js';
import type {
	ApiErrorView,
	EmojiCardItem,
	EmojiEditPatch,
	EmojiSearchQuery,
	EmojiUpdatePayload,
	GridItem,
} from '@/pages/admin/custom-emojis-manager.impl.js';
import { useUnsavedDraftGuard } from '@/pages/admin/custom-emojis-manager.guard.js';
import { emojiDraftStore } from '@/pages/admin/custom-emojis-manager.drafts.js';
import { emojiOperations } from '@/pages/admin/custom-emojis-manager.operations.js';
import { countSelected, selectedIdsOf, toggleId } from '@/pages/admin/custom-emojis-manager.selection.js';
import { emojiViewMode, setEmojiViewMode } from '@/pages/admin/custom-emojis-manager.view-state.js';
import { activeLocalFilters, clearLocalFilter, describeSortOrders } from '@/pages/admin/custom-emojis-manager.filters.js';
import type { ActiveEmojiFilterField } from '@/pages/admin/custom-emojis-manager.filters.js';
import MkGrid from '@/components/grid/MkGrid.vue';
import EmojiCardView from './custom-emojis-manager.card-view.vue';
import EmojiEditPanel from './custom-emojis-manager.edit-panel.vue';
import EmojiFilterChips from './custom-emojis-manager.filter-chips.vue';
import { i18n } from '@/i18n.js';
import MkButton from '@/components/MkButton.vue';
import MkLoading from '@/components/global/MkLoading.vue';
import { validators } from '@/components/grid/cell-validators.js';
import { $i } from '@/i.js';
import { host } from '@@/js/config.js';
import MkPagingButtons from '@/components/MkPagingButtons.vue';
import { selectFile } from '@/utility/drive.js';
import { copyGridDataToClipboard, removeDataFromGrid } from '@/components/grid/grid-utils.js';

/**
 * Drafts are kept by Emoji id and outside the component so that tab changes,
 * in-app navigation and page reloads of the list merge them back instead of
 * silently dropping edits. They live for the browser session only.
 *
 * The store owns the account/instance scope: a different signed-in user must
 * never inherit another person's unsaved edits.
 */
const persistedDrafts = emojiDraftStore.drafts;
const persistedDraftBases = emojiDraftStore.bases;
const staleDraftIds = emojiDraftStore.stale;

function enforceDraftScope(): void {
	if (emojiDraftStore.enforce(host, $i?.id ?? null)) {
		draftsById.value = new Map();
	}
}

const UPDATE_CONCURRENCY = 4;

function setupGrid(): GridSetting {
	const $style = useCssModule();

	const required = validators.required();
	const regex = validators.regex(/^[a-zA-Z0-9_]+$/);
	const unique = validators.unique();
	return {
		root: {
			noOverflowStyle: false,
			rounded: false,
			outerBorder: false,
		},
		row: {
			showNumber: true,
			selectable: true,
			// グリッドの行数をあらかじめ100行確保する
			minimumDefinitionCount: 100,
			styleRules: [
				{
					// 初期値から変わっていたら背景色を変更
					condition: ({ row }) => {
						const item = gridItems.value[row.index];
						if (item == null) return false;
						const origin = baselineById.get(item.id);
						return origin != null && gridItemChanged(item, origin);
					},
					applyStyle: { className: $style.changedRow },
				},
				{
					// バリデーションに引っかかっていたら背景色を変更
					condition: ({ cells }) => cells.some(it => !it.violation.valid),
					applyStyle: { className: $style.violationRow },
				},
			],
			// 行のコンテキストメニュー設定
			contextMenuFactory: (row, context) => {
				return [
					{
						type: 'button',
						text: i18n.ts._customEmojisManager._gridCommon.copySelectionRows,
						icon: 'ti ti-copy',
						action: () => copyGridDataToClipboard(gridItems, context),
					},
					{
						type: 'button',
						text: i18n.ts._customEmojisManager._local._list.markAsDeleteTargetRows,
						icon: 'ti ti-trash',
						action: () => {
							for (const rangedRow of context.rangedRows) {
								gridItems.value[rangedRow.index].checked = true;
							}
						},
					},
				];
			},
			events: {
				delete(rows) {
					// 行削除時は元データの行を消さず、削除対象としてマークするのみにする
					for (const row of rows) {
						gridItems.value[row.index].checked = true;
					}
				},
			},
		},
		cols: [
			{ bindTo: 'checked', icon: 'ti-trash', type: 'boolean', editable: true, width: 34 },
			{
				bindTo: 'url', icon: 'ti-icons', type: 'image', editable: true, width: 'auto', validators: [required],
				async customValueEditor(row, col, value, cellElement) {
					const file = await selectFile({
						anchorElement: cellElement,
						multiple: false,
					});
					gridItems.value[row.index].url = file.url;
					gridItems.value[row.index].fileId = file.id;
					syncDraft(row.index);

					return file.url;
				},
			},
			{
				bindTo: 'name', title: i18n.ts.name, type: 'text', editable: true, width: 140,
				validators: [required, regex, unique],
			},
			{ bindTo: 'category', title: i18n.ts.category, type: 'text', editable: true, width: 140 },
			{ bindTo: 'aliases', title: i18n.ts._customEmojisManager._filter.aliases, type: 'text', editable: true, width: 140 },
			{ bindTo: 'license', title: i18n.ts.license, type: 'text', editable: true, width: 140 },
			{ bindTo: 'isSensitive', title: i18n.ts.sensitive, type: 'boolean', editable: true, width: 90 },
			{ bindTo: 'localOnly', title: i18n.ts.localOnly, type: 'boolean', editable: true, width: 90 },
			{
				bindTo: 'roleIdsThatCanBeUsedThisEmojiAsReaction', title: i18n.ts.role, type: 'text', editable: true, width: 140,
				valueTransformer(row) {
					// バックエンドからからはIDと名前のペア配列で受け取るが、表示にIDがあると煩雑なので名前だけにする
					return gridItems.value[row.index].roleIdsThatCanBeUsedThisEmojiAsReaction
						.map((it) => it.name)
						.join(',');
				},
				async customValueEditor(row) {
					// ID直記入は体験的に最悪なのでモーダルを使って入力する
					const current = gridItems.value[row.index].roleIdsThatCanBeUsedThisEmojiAsReaction;
					const result = await os.selectRole({
						initialRoleIds: current.map(it => it.id),
						title: i18n.ts.rolesThatCanBeUsedThisEmojiAsReaction,
						infoMessage: i18n.ts.rolesThatCanBeUsedThisEmojiAsReactionEmptyDescription,
						publicOnly: true,
					});
					if (result.canceled) {
						return current;
					}

					const transform = result.result.map(it => ({ id: it.id, name: it.name }));
					gridItems.value[row.index].roleIdsThatCanBeUsedThisEmojiAsReaction = transform;
					syncDraft(row.index);

					return transform;
				},
				events: {
					paste: roleIdsParser,
					delete(cell) {
						// デフォルトはundefinedになるが、このプロパティは空配列にしたい
						gridItems.value[cell.row.index].roleIdsThatCanBeUsedThisEmojiAsReaction = [];
						syncDraft(cell.row.index);
					},
				},
			},
			{ bindTo: 'type', type: 'text', editable: false, width: 90 },
			{ bindTo: 'updatedAt', type: 'text', editable: false, width: 'auto' },
			{ bindTo: 'publicUrl', type: 'text', editable: false, width: 180 },
			{ bindTo: 'originalUrl', type: 'text', editable: false, width: 180 },
		],
		cells: {
			// セルのコンテキストメニュー設定
			contextMenuFactory(col, row, value, context) {
				return [
					{
						type: 'button',
						text: i18n.ts._customEmojisManager._gridCommon.copySelectionRanges,
						icon: 'ti ti-copy',
						action: () => {
							return copyGridDataToClipboard(gridItems, context);
						},
					},
					{
						type: 'button',
						text: i18n.ts._customEmojisManager._gridCommon.deleteSelectionRanges,
						icon: 'ti ti-trash',
						action: () => {
							removeDataFromGrid(context, (cell) => {
								(gridItems.value[cell.row.index] as any)[cell.column.setting.bindTo] = undefined;
							});
						},
					},
					{
						type: 'button',
						text: i18n.ts._customEmojisManager._local._list.markAsDeleteTargetRanges,
						icon: 'ti ti-trash',
						action: () => {
							for (const rowIdx of [...new Set(context.rangedCells.map(it => it.row.index)).values()]) {
								gridItems.value[rowIdx].checked = true;
							}
						},
					},
				];
			},
		},
	};
}

const serverEmojis = ref<Misskey.entities.EmojiDetailedAdmin[]>([]);
const allCount = ref(0);
const allPages = ref(0);
const currentPage = ref(1);

const searchQuery = ref<EmojiSearchQuery>(createEmptySearchQuery(100));
const sortOrders = ref<SortOrder<GridSortOrderKey>[]>([]);
const appliedSignature = ref<string | undefined>(undefined);

const requestLogs = ref<RequestLogItem[]>([]);

const gridItems = ref<GridItem[]>([]);
/** The last server snapshot for the rows currently on screen, by id. */
const baselineById = new Map<string, GridItem>();
const baselineVersion = ref(0);
const draftsById = ref<Map<string, GridItem>>(new Map(persistedDrafts));

const updateButtonDisabled = ref(false);
const submitting = ref(false);
const deleting = ref(false);
const initialLoading = ref(true);
const listError = ref<ApiErrorView | null>(null);

let listSequence = 0;
let listAbortController: AbortController | null = null;
let unmounted = false;
let searchWindowOpening = false;

const updatedItemsCount = computed(() => {
	baselineVersion.value;
	return gridItems.value.filter(it => !it.checked && isDirty(it)).length;
});
const deleteItemsCount = computed(() => countSelected(gridItems.value));

const cardItems = computed<EmojiCardItem[]>(() => gridItems.value.map(toCardItem));
const changedIds = computed(() => {
	baselineVersion.value;
	const ids = new Set<string>();
	for (const item of gridItems.value) {
		if (isDirty(item)) ids.add(item.id);
	}
	return ids;
});

/** Card view needs an explicit select mode; the table has checkboxes. */
const selectMode = ref(false);

const editingRowId = ref<string | null>(null);
const editingSaving = ref(false);
const editingError = ref<string | null>(null);

const editingRow = computed<GridItem | undefined>(() => {
	const id = editingRowId.value;
	if (id == null) return undefined;
	return gridItems.value.find(it => it.id === id);
});

const otherEmojiNames = computed(() => {
	const id = editingRowId.value;
	return gridItems.value.filter(it => it.id !== id).map(it => it.name);
});

useUnsavedDraftGuard(() => draftsById.value.size > 0);

function isDirty(item: GridItem): boolean {
	const origin = baselineById.get(item.id);
	return origin != null && gridItemChanged(item, origin);
}

function setDraft(item: GridItem): void {
	const draft = cloneGridItem(item);
	draft.checked = false;
	if (!persistedDraftBases.has(item.id)) {
		persistedDraftBases.set(item.id, baselineById.get(item.id)?.updatedAt ?? null);
	}
	persistedDrafts.set(item.id, draft);
	draftsById.value = new Map(persistedDrafts);
}

/**
 * The moment of the server row a draft was made from, as the guard of the
 * write. A draft keeps the moment of the first edit, so a row another
 * administrator changed afterwards is refused by the server instead of being
 * overwritten with the older draft.
 */
function versionGuardOf(id: string): number | undefined {
	return expectedUpdatedAtOf(persistedDraftBases.get(id) ?? baselineById.get(id)?.updatedAt ?? null);
}

function dropDraft(id: string): void {
	persistedDrafts.delete(id);
	persistedDraftBases.delete(id);
	staleDraftIds.delete(id);
	draftsById.value = new Map(persistedDrafts);
}

function clearAllDrafts(): void {
	persistedDrafts.clear();
	persistedDraftBases.clear();
	staleDraftIds.clear();
	draftsById.value = new Map(persistedDrafts);
}

function syncDraft(rowIndex: number): void {
	enforceDraftScope();
	const item = gridItems.value[rowIndex];
	if (item == null) return;
	const origin = baselineById.get(item.id);
	if (origin == null) return;
	if (gridItemChanged(item, origin)) {
		setDraft(item);
	} else {
		dropDraft(item.id);
	}
}

function buildQuery(): Misskey.entities.V2AdminEmojiListRequest['query'] {
	return {
		name: undefinedIfEmpty(searchQuery.value.name),
		type: undefinedIfEmpty(searchQuery.value.type),
		aliases: undefinedIfEmpty(searchQuery.value.aliases),
		category: undefinedIfEmpty(searchQuery.value.category),
		license: undefinedIfEmpty(searchQuery.value.license),
		isSensitive: triStateToBooleanFilter(searchQuery.value.sensitive),
		localOnly: triStateToBooleanFilter(searchQuery.value.localOnly),
		updatedAtFrom: undefinedIfEmpty(searchQuery.value.updatedAtFrom),
		updatedAtTo: undefinedIfEmpty(searchQuery.value.updatedAtTo),
		roleIds: searchQuery.value.roles.map(it => it.id),
		hostType: 'local',
	};
}

function undefinedIfEmpty(value: string | null): string | undefined {
	return value ? value : undefined;
}

async function fetchPage(page: number, signal: AbortSignal) {
	return await emojiOperations.list({
		query: buildQuery(),
		limit: searchQuery.value.limit,
		page,
		sortKeys: sortOrdersToSortKeys(sortOrders.value) as string[],
	}, signal) as Misskey.entities.V2AdminEmojiListResponse;
}

/**
 * Loads the list. The signature covers filters, sort and limit, so any change
 * that invalidates the offset returns to page 1. Only the newest request may
 * write state; older requests are aborted.
 */
async function loadList(options: { resetPage?: boolean } = {}): Promise<boolean> {
	enforceDraftScope();
	const query = buildQuery();
	const signature = buildListSignature(query, sortOrdersToSortKeys(sortOrders.value), searchQuery.value.limit);
	let page = currentPage.value;

	if (options.resetPage || signature !== appliedSignature.value) {
		page = 1;
	}
	appliedSignature.value = signature;
	currentPage.value = page;

	const sequence = ++listSequence;
	listAbortController?.abort();
	const controller = new AbortController();
	listAbortController = controller;

	if (serverEmojis.value.length === 0) initialLoading.value = true;
	listError.value = null;

	try {
		for (let attempt = 0; attempt < 2; attempt++) {
			const result = await fetchPage(page, controller.signal);
			if (unmounted || sequence !== listSequence) return false;

			if (result.allPages > 0 && page > result.allPages) {
				page = result.allPages;
				currentPage.value = page;
				continue;
			}
			if (result.allPages === 0) currentPage.value = 1;

			serverEmojis.value = result.emojis;
			allPages.value = result.allPages;
			allCount.value = result.allCount;
			applyLoadedPage(result.emojis);
			return true;
		}
		return false;
	} catch (error) {
		if (unmounted || sequence !== listSequence) return false;
		const view = describeApiError(error);
		if (view.kind === 'aborted') return false;
		listError.value = view;
		return false;
	} finally {
		if (sequence === listSequence) {
			initialLoading.value = false;
		}
	}
}

function applyLoadedPage(emojis: Misskey.entities.EmojiDetailedAdmin[]): void {
	const checkedBefore = new Set(gridItems.value.filter(it => it.checked).map(it => it.id));
	const caughtUpDraftIds: string[] = [];
	const stale = new Set<string>();

	baselineById.clear();
	baselineVersion.value++;
	const rows = emojis.map((emoji) => {
		const baseline = toGridItem(emoji);
		// Keep a copy: the row handed to the grid is edited in place, and the
		// baseline must not change with it.
		baselineById.set(baseline.id, cloneGridItem(baseline));

		const draft = draftsById.value.get(baseline.id);
		if (draft == null) {
			baseline.checked = checkedBefore.has(baseline.id);
			return baseline;
		}

		if (isDraftBasedOnOlderServerRow(baseline.updatedAt ?? null, persistedDraftBases.get(baseline.id) ?? null)) {
			stale.add(baseline.id);
		}

		const merged = cloneGridItem(draft);
		merged.checked = checkedBefore.has(baseline.id);
		if (!gridItemChanged(merged, baseline)) {
			// The server already holds the value the draft wanted; nothing to keep.
			caughtUpDraftIds.push(baseline.id);
			baseline.checked = merged.checked;
			return baseline;
		}
		return merged;
	});

	for (const id of caughtUpDraftIds) dropDraft(id);
	staleDraftIds.clear();
	for (const id of stale) staleDraftIds.add(id);

	gridItems.value = rows;
}

function onGridEvent(event: GridEvent) {
	switch (event.type) {
		case 'cell-validation':
			onGridCellValidation(event);
			break;
		case 'cell-value-change':
			onGridCellValueChange(event);
			break;
	}
}

function onGridCellValidation(event: GridCellValidationEvent) {
	updateButtonDisabled.value = event.all.filter(it => !it.valid).length > 0;
}

function onGridCellValueChange(event: GridCellValueChangeEvent) {
	const { row, column, newValue } = event;
	if (gridItems.value.length > row.index && column.setting.bindTo in gridItems.value[row.index]) {
		(gridItems.value[row.index] as any)[column.setting.bindTo] = newValue;
		syncDraft(row.index);
	}
}

/**
 * Re-reads the rows about to be submitted and reports rows changed by someone
 * else since this page was loaded. It does not replace the drafts: the user
 * decides what to do with a conflict.
 */
async function findConflictingIds(items: GridItem[]): Promise<Set<string>> {
	const controller = new AbortController();
	const result = await fetchPage(currentPage.value, controller.signal);
	const latest = new Map(result.emojis.map(it => [it.id, it]));
	const conflicts = new Set<string>();

	for (const item of items) {
		const baseline = baselineById.get(item.id);
		const server = latest.get(item.id);
		if (baseline == null || server == null || server.updatedAt !== baseline.updatedAt || staleDraftIds.has(item.id)) {
			conflicts.add(item.id);
		}
	}

	return conflicts;
}

async function onUpdateButtonClicked() {
	if (submitting.value) return;

	const dirtyItems = gridItems.value.filter(it => !it.checked && isDirty(it));
	if (dirtyItems.length === 0) {
		await os.alert({
			type: 'info',
			text: i18n.ts._customEmojisManager._local._list.alertUpdateEmojisNothingDescription,
		});
		return;
	}

	const { canceled } = await os.confirm({
		type: 'info',
		text: i18n.tsx._customEmojisManager._local._list.confirmUpdateEmojisDescription({ count: dirtyItems.length }),
	});
	if (canceled) return;

	submitting.value = true;
	try {
		let conflicts: Set<string>;
		try {
			conflicts = await findConflictingIds(dirtyItems);
		} catch (error) {
			const view = describeApiError(error);
			if (view.kind !== 'aborted') {
				await os.alert({
					type: 'error',
					text: `${i18n.ts._customEmojisManager._gridCommon.loadFailedTitle}\n${view.message}`,
				});
			}
			return;
		}

		const conflictItems = dirtyItems.filter(it => conflicts.has(it.id));
		const attempts = dirtyItems
			.filter(it => !conflicts.has(it.id))
			.map(it => ({ item: cloneGridItem(it), payload: gridItemToUpdatePayload(it, versionGuardOf(it.id)) }));

		requestLogs.value = conflictItems.map(it => ({
			failed: true,
			result: 'skipped',
			url: it.url,
			name: it.name,
			error: i18n.ts._customEmojisManager._local._list.updateConflictSkipped,
		}));

		if (attempts.length === 0) {
			await os.alert({
				type: 'error',
				text: i18n.tsx._customEmojisManager._local._list.updateConflictNotice({ count: conflictItems.length }),
			});
			return;
		}

		type UpdateAttempt = { item: GridItem; payload: EmojiUpdatePayload };
		type UpdateOutcome = UpdateAttempt & { success: boolean; error?: unknown };

		const outcomes = await runWithConcurrency<UpdateAttempt, UpdateOutcome>(
			attempts,
			UPDATE_CONCURRENCY,
			async (attempt) => {
				try {
					await emojiOperations.update(attempt.payload);
					return { ...attempt, success: true };
				} catch (error) {
					return { ...attempt, success: false, error };
				}
			},
			() => !unmounted,
		);

		const finished = outcomes.filter((it): it is UpdateOutcome => it != null);
		const skippedCount = outcomes.length - finished.length;

		for (const outcome of finished) {
			if (!outcome.success) continue;
			const current = gridItems.value.find(it => it.id === outcome.payload.id);
			// If the row was edited again while the request was in flight, its
			// newer draft must not be dropped by this older success.
			if (current != null && JSON.stringify(gridItemToUpdatePayload(current)) !== JSON.stringify(outcome.payload)) continue;
			dropDraft(outcome.payload.id);
			// Keep the accepted value as the local baseline even when the refresh
			// below fails: the write succeeded, so it must not be resubmitted.
			if (current != null) {
				baselineById.set(outcome.payload.id, cloneGridItem(current));
				baselineVersion.value++;
			}
		}

		// A refused write of a version is not a plain failure: the emoji changed
		// while the draft was open. The write landed nothing, so the draft is
		// kept and the row is counted as skipped rather than failed.
		const conflictOutcomes = new Set<string>();
		const logByItem = new Map<string, RequestLogItem>();
		for (const outcome of finished) {
			const conflicted = !outcome.success && describeApiError(outcome.error).kind === 'conflict';
			if (conflicted) conflictOutcomes.add(outcome.payload.id);
			logByItem.set(outcome.payload.id, {
				failed: !outcome.success,
				result: outcome.success ? 'success' : conflicted ? 'skipped' : 'failed',
				url: outcome.item.url,
				name: outcome.item.name,
				error: outcome.success
					? undefined
					: conflicted
						? `${i18n.ts._customEmojisManager._local._list.updateVersionConflict}\n${formatError(outcome.error)}`
						: formatError(outcome.error),
			});
		}

		// Refresh to learn the authoritative server state. Drafts of failed items
		// are merged back by applyLoadedPage, so a partial failure keeps its edits.
		const loaded = await loadList();

		if (loaded) {
			const serverById = new Map(serverEmojis.value.map(it => [it.id, it]));
			for (const outcome of finished) {
				if (outcome.success) continue;
				const server = serverById.get(outcome.payload.id);
				const current = gridItems.value.find(it => it.id === outcome.payload.id);
				if (server == null) continue;

				// A write refused for its version landed nothing, so it cannot be
				// reconciled as a success even when the draft happens to match.
				if (conflictOutcomes.has(outcome.payload.id)) continue;
				const rowPayloadMatches = updatePayloadMatchesServer(outcome.payload, server, outcome.item.url);
				const editedSince = current != null && JSON.stringify(gridItemToUpdatePayload(current)) !== JSON.stringify(outcome.payload);
				if (rowPayloadMatches && !editedSince) {
					// The write landed, but the response reported a failure (for
					// example an audit side effect). Treat it as done, not retryable.
					dropDraft(outcome.payload.id);
					logByItem.set(outcome.payload.id, {
						failed: false,
						result: 'success',
						url: outcome.item.url,
						name: outcome.item.name,
					});
				}
			}
		}

		const logs = [
			...conflictItems.map(it => ({
				failed: true,
				result: 'skipped' as const,
				url: it.url,
				name: it.name,
				error: i18n.ts._customEmojisManager._local._list.updateConflictSkipped,
			})),
			...attempts.map(it => logByItem.get(it.payload.id)).filter((it): it is RequestLogItem => it != null),
		];
		requestLogs.value = logs;

		const successCount = logs.filter(it => it.result === 'success').length;
		const failedCount = logs.filter(it => it.result === 'failed').length;
		const skipped = logs.filter(it => it.result === 'skipped').length + skippedCount;

		const summary = { success: successCount, failed: failedCount, skipped };
		let text = i18n.tsx._customEmojisManager._local._list.updateResultSummary(summary);
		if (conflictItems.length > 0) {
			text += `\n${i18n.tsx._customEmojisManager._local._list.updateConflictNotice({ count: conflictItems.length })}`;
		}
		if (conflictOutcomes.size > 0) {
			text += `\n${i18n.tsx._customEmojisManager._local._list.updateVersionConflictNotice({ count: conflictOutcomes.size })}`;
		}

		await os.alert({
			type: failedCount > 0 || skipped > 0 ? 'error' : 'info',
			text,
		});
	} finally {
		submitting.value = false;
	}
}

async function onDeleteButtonClicked() {
	if (deleting.value || submitting.value) return;

	const selectedIds = new Set(selectedIdsOf(gridItems.value));
	const deleteItems = gridItems.value.filter(it => selectedIds.has(it.id));
	if (deleteItems.length === 0) {
		await os.alert({
			type: 'info',
			text: i18n.ts._customEmojisManager._local._list.alertDeleteEmojisNothingDescription,
		});
		return;
	}

	await deleteRows(deleteItems);
}

/**
 * Deletes the given rows after confirming the count. Shared by the footer
 * action and the edit panel so both paths keep the same guarantees.
 */
async function deleteRows(deleteItems: GridItem[]): Promise<boolean> {
	if (deleting.value || submitting.value) return false;
	if (deleteItems.length === 0) return false;

	const { canceled } = await os.confirm({
		type: 'info',
		text: i18n.tsx._customEmojisManager._local._list.confirmDeleteEmojisDescription({ count: deleteItems.length }),
	});
	if (canceled) return false;

	deleting.value = true;
	try {
		const ids = deleteItems.map(it => it.id);
		try {
			// delete-bulk removes every id in one statement, so success is all-or-nothing.
			await emojiOperations.deleteBulk(ids);
		} catch (error) {
			const view = describeApiError(error);
			// A timeout or a dropped connection leaves the write result unknown:
			// the deletion may already be committed. Reload and report what the
			// server actually holds instead of claiming every row failed.
			if (view.kind === 'timeout' || view.kind === 'network') {
				await loadList();
				const visible = new Set(gridItems.value.map(it => it.id));
				const removed = deleteItems.filter(it => !visible.has(it.id));
				for (const item of removed) {
					baselineById.delete(item.id);
					dropDraft(item.id);
				}
				requestLogs.value = deleteItems.map(it => ({
					failed: visible.has(it.id),
					result: visible.has(it.id) ? 'failed' : 'success',
					url: it.url,
					name: it.name,
					error: visible.has(it.id) ? view.message : undefined,
				}));
				await os.alert({
					type: removed.length === 0 ? 'error' : 'info',
					text: removed.length === 0
						? `${i18n.ts._customEmojisManager._local._list.deleteFailed}\n${view.message}`
						: `${i18n.tsx._customEmojisManager._local._list.deletedSummary({ count: removed.length })}\n${view.message}`,
				});
				return removed.length > 0;
			}
			requestLogs.value = deleteItems.map(it => ({
				failed: true,
				result: 'failed',
				url: it.url,
				name: it.name,
				error: view.message,
			}));
			await os.alert({
				type: 'error',
				text: `${i18n.ts._customEmojisManager._local._list.deleteFailed}\n${view.message}`,
			});
			return false;
		}

		const idSet = new Set(ids);
		gridItems.value = gridItems.value.filter(it => !idSet.has(it.id));
		for (const id of ids) {
			baselineById.delete(id);
			dropDraft(id);
		}
		baselineVersion.value++;

		allCount.value = Math.max(0, allCount.value - ids.length);
		allPages.value = allCount.value === 0 ? 0 : Math.ceil(allCount.value / searchQuery.value.limit);
		if (gridItems.value.length === 0 && currentPage.value > 1) {
			currentPage.value--;
		}

		requestLogs.value = deleteItems.map(it => ({
			failed: false,
			result: 'success',
			url: it.url,
			name: it.name,
		}));

		await os.alert({
			type: 'info',
			text: i18n.tsx._customEmojisManager._local._list.deletedSummary({ count: ids.length }),
		});

		await loadList();
		return true;
	} finally {
		deleting.value = false;
	}
}

function openEditPanel(id: string): void {
	editingError.value = null;
	editingRowId.value = id;
}

const editPanel = useTemplateRef('editPanel');

/**
 * The panel owns its MkModal so closing goes through the focus trap release;
 * the row is unmounted only once the leave transition finished (`@closed`).
 */
function closeEditPanel(): void {
	editPanel.value?.close();
}

function onEditPanelClosed(): void {
	editingRowId.value = null;
	editingError.value = null;
}

async function toggleCardSelection(id: string): Promise<void> {
	const selected = toggleId(new Set(selectedIdsOf(gridItems.value)), id);
	for (const row of gridItems.value) {
		row.checked = selected.has(row.id);
	}
}

/**
 * Applies a panel edit to the row, stores it as a draft and saves just that
 * Emoji. The draft is only dropped when the write is confirmed, so a failure
 * leaves the panel (and the table or card) showing the unsaved version.
 */
async function onEditPanelSave(patch: EmojiEditPatch): Promise<void> {
	const row = editingRow.value;
	if (row == null || editingSaving.value) return;

	editingSaving.value = true;
	editingError.value = null;
	try {
		applyEditPatch(row, patch);
		syncDraft(gridItems.value.indexOf(row));

		if (!isDirty(row)) {
			closeEditPanel();
			return;
		}

		const payload = gridItemToUpdatePayload(row, versionGuardOf(row.id));
		try {
			await emojiOperations.update(payload);
		} catch (error) {
			const view = describeApiError(error);
			// A conflict is not a plain failure: the emoji changed while the
			// panel was open, so the draft stays and the user decides whether to
			// reload the newer version or to keep the edit.
			editingError.value = view.kind === 'conflict'
				? `${i18n.ts._customEmojisManager._local._list.editPanelConflict}\n${view.message}`
				: `${i18n.ts._customEmojisManager._local._list.editPanelSaveFailed}\n${view.message}`;
			requestLogs.value = [{
				failed: true,
				result: 'failed',
				url: row.url,
				name: row.name,
				error: view.code ? `${view.message} (${view.code})` : view.message,
			}];
			return;
		}

		baselineById.set(row.id, cloneGridItem(row));
		baselineVersion.value++;
		dropDraft(row.id);
		requestLogs.value = [{
			failed: false,
			result: 'success',
			url: row.url,
			name: row.name,
		}];

		toast(i18n.ts._customEmojisManager._local._list.editPanelSaved);
		closeEditPanel();
		await loadList();
	} finally {
		editingSaving.value = false;
	}
}

async function onEditPanelDelete(): Promise<void> {
	const row = editingRow.value;
	if (row == null) return;
	const deleted = await deleteRows([row]);
	if (deleted) {
		closeEditPanel();
		toast(i18n.ts._customEmojisManager._local._list.editPanelDeleted);
	}
}

async function onGridResetButtonClicked() {
	const dirtyRows = gridItems.value.filter(it => isDirty(it));
	if (dirtyRows.length === 0) {
		await os.alert({
			type: 'info',
			text: i18n.ts._customEmojisManager._local._list.alertUpdateEmojisNothingDescription,
		});
		return;
	}

	const { canceled } = await os.confirm({
		type: 'warning',
		title: i18n.ts.resetAreYouSure,
		text: i18n.ts._customEmojisManager._local._list.confirmResetDescription,
	});
	if (canceled) return;

	for (const row of dirtyRows) {
		const baseline = baselineById.get(row.id);
		if (baseline == null) continue;
		const checked = row.checked;
		Object.assign(row, cloneGridItem(baseline));
		row.checked = checked;
		dropDraft(row.id);
	}
}

async function onDiscardAllDraftsButtonClicked() {
	const count = draftsById.value.size;
	if (count === 0) return;

	const { canceled } = await os.confirm({
		type: 'warning',
		title: i18n.ts.resetAreYouSure,
		text: i18n.ts._customEmojisManager._local._list.confirmDiscardAllDrafts,
	});
	if (canceled) return;

	clearAllDrafts();
	for (const row of gridItems.value) {
		const baseline = baselineById.get(row.id);
		if (baseline == null) continue;
		const checked = row.checked;
		Object.assign(row, cloneGridItem(baseline));
		row.checked = checked;
	}
}

async function onSearchSubmit(value: { query: EmojiSearchQuery; sortOrders: SortOrder<GridSortOrderKey>[] }) {
	searchQuery.value = cloneSearchQuery(value.query);
	sortOrders.value = cloneSortOrders(value.sortOrders);
	await loadList({ resetPage: true });
}

const activeFilters = computed(() => activeLocalFilters(searchQuery.value));
const sortLabel = computed(() => (sortOrders.value.length > 0 ? describeSortOrders(sortOrders.value) : null));

async function onClearFilter(field: ActiveEmojiFilterField) {
	if (field === 'sort') {
		sortOrders.value = [];
	} else {
		searchQuery.value = clearLocalFilter(searchQuery.value, field);
	}
	await loadList({ resetPage: true });
}

async function onClearSearchButtonClicked() {
	searchQuery.value = createEmptySearchQuery(searchQuery.value.limit);
	sortOrders.value = [];
	await loadList({ resetPage: true });
}

async function onPageChanged(pageNumber: number) {
	if (pageNumber === currentPage.value) return;
	currentPage.value = pageNumber;
	await loadList();
}

async function changeSearchLimit(to: number) {
	if (searchQuery.value.limit === to) return;
	searchQuery.value = { ...searchQuery.value, limit: to };
	await loadList({ resetPage: true });
}

function formatError(error: unknown): string {
	const view = describeApiError(error);
	return view.code ? `${view.message} (${view.code})` : view.message;
}

onMounted(async () => {
	await loadList();
});

onBeforeUnmount(() => {
	unmounted = true;
	listAbortController?.abort();
});

const headerPageMetadata = computed(() => ({
	title: i18n.ts._customEmojisManager._local.tabTitleList,
	icon: 'ti ti-icons',
}));

const headerActions = computed<PageHeaderItem[]>(() => {
	const actions: PageHeaderItem[] = [{
		icon: 'ti ti-search',
		text: i18n.ts.search,
		handler: async () => {
			searchWindowOpening = true;
			try {
				const { dispose } = await os.popupAsyncWithDialog(import('./custom-emojis-manager.local.list.search.vue').then(x => x.default), {
					query: cloneSearchQuery(searchQuery.value),
					sortOrders: cloneSortOrders(sortOrders.value),
				}, {
					submit: (value: { query: EmojiSearchQuery; sortOrders: SortOrder<GridSortOrderKey>[] }) => {
						onSearchSubmit(value);
					},
					closed: () => {
						dispose();
						searchWindowOpening = false;
					},
				});
			} catch (error) {
				searchWindowOpening = false;
				throw error;
			}
		},
	}, {
		icon: 'ti ti-list-numbers',
		text: i18n.ts._customEmojisManager._gridCommon.searchLimit,
		handler: (ev) => {
			os.popupMenu([{
				type: 'radioOption',
				text: '25',
				active: computed(() => searchQuery.value.limit === 25),
				action: () => changeSearchLimit(25),
			}, {
				type: 'radioOption',
				text: '50',
				active: computed(() => searchQuery.value.limit === 50),
				action: () => changeSearchLimit(50),
			}, {
				type: 'radioOption',
				text: '100',
				active: computed(() => searchQuery.value.limit === 100),
				action: () => changeSearchLimit(100),
			}], ev.currentTarget ?? ev.target);
		},
	}, {
		icon: 'ti ti-notes',
		text: i18n.ts._customEmojisManager._gridCommon.registrationLogs,
		handler: async () => {
			const { dispose } = await os.popupAsyncWithDialog(import('./custom-emojis-manager.local.list.logs.vue').then(x => x.default), {
				logs: requestLogs.value,
			}, {
				closed: () => {
					dispose();
				},
			});
		},
	}];

	if (draftsById.value.size > 0) {
		actions.push({
			icon: 'ti ti-eraser',
			text: i18n.tsx._customEmojisManager._local._list.discardAllDrafts({ count: draftsById.value.size }),
			handler: onDiscardAllDraftsButtonClicked,
		});
	}

	return actions;
});
</script>

<style module lang="scss">
.changedRow {
	background-color: var(--MI_THEME-infoBg) !important;
}

.violationRow {
	background-color: var(--MI_THEME-infoWarnBg) !important;
}

.main {
	height: calc(100dvh - var(--MI-stickyTop) - var(--MI-stickyBottom));
	overflow-y: auto;
	overflow-x: hidden;
	min-width: 0;
}

.toolbar {
	display: flex;
	align-items: center;
	gap: 8px;
	flex-wrap: wrap;
	padding: 4px 2px;
}

.viewSwitch {
	display: inline-flex;
	border: 1px solid var(--MI_THEME-divider);
	border-radius: 999px;
	overflow: hidden;
}

.viewButton {
	padding: 4px 12px;
	font-size: 14px;
	color: var(--MI_THEME-fgTransparentWeak);

	& + & {
		border-inline-start: 1px solid var(--MI_THEME-divider);
	}
}

.viewButtonActive {
	color: var(--MI_THEME-accent);
	background-color: var(--MI_THEME-accentedBg);
}

.toolbarSpacer {
	flex: 1;
}

.toolbarCount {
	font-size: 85%;
	color: var(--MI_THEME-fgTransparentWeak);
}

.grid {
	width: 100%;
	max-width: 100%;
	min-width: 0;
	border-bottom: 1px solid var(--MI_THEME-divider);
	overflow-x: auto;
}

.loading {
	display: flex;
	justify-content: center;
	padding: 32px 0;
}

.empty {
	display: flex;
	flex-direction: column;
	align-items: center;
	gap: 12px;
	padding: 32px 16px;
	text-align: center;
}

.errorPanel {
	display: flex;
	flex-direction: column;
	align-items: flex-start;
	gap: 12px;
	margin: 16px;
	padding: 16px;
	border: 1px solid var(--MI_THEME-divider);
	border-radius: var(--MI-radius);
	background-color: var(--MI_THEME-infoWarnBg);
}

.errorTitle {
	display: flex;
	align-items: center;
	gap: 8px;
	font-weight: bold;
}

.errorBanner {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
	flex-wrap: wrap;
	margin: 8px 16px 0;
	padding: 8px 12px;
	border-radius: var(--MI-radius);
	background-color: var(--MI_THEME-infoWarnBg);
}

.errorBannerText {
	display: flex;
	align-items: center;
	gap: 8px;
	flex-wrap: wrap;
	min-width: 0;
}

.errorDetail {
	font-family: var(--MI-font-monospace);
	font-size: 90%;
	opacity: 0.8;
	overflow-wrap: anywhere;
}

.errorActions {
	display: flex;
	flex-wrap: wrap;
	gap: 8px;
}

.footer {
	background-color: var(--MI_THEME-bg);

	padding: var(--MI-margin);
	padding-bottom: max(var(--MI-margin), env(safe-area-inset-bottom));
	border-top: 1px solid var(--MI_THEME-divider);

	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 8px;

	& .left {
		display: flex;
		align-items: center;
		justify-content: flex-start;
		gap: 8px;
		flex: 1 1 auto;
	}

	& .center {
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 8px;
		flex: 1 1 auto;
	}

	& .right {
		display: flex;
		align-items: center;
		justify-content: flex-end;
		flex-wrap: wrap;
		gap: 8px;
		flex: 1 1 auto;
	}
}

@media (max-width: 600px) {
	.main {
		/* The app's bottom bar offsets the sticky footer; reserve that height so
		   the footer never sits on top of the last grid row. */
		height: calc(100dvh - var(--MI-stickyTop) - var(--MI-stickyBottom) - 68px);
	}

	.footer {
		gap: 6px;

		& .left,
		& .right {
			flex: 1 1 100%;
			justify-content: center;
		}
	}
}

.divider {
	margin: 8px 0;
	border-top: solid 0.5px var(--MI_THEME-divider);
}

</style>
