<!--
SPDX-FileCopyrightText: syuilo and other misskey contributors
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkStickyContainer>
	<template #default>
		<div :class="$style.root" class="_gaps">
			<MkFolder>
				<template #icon><i class="ti ti-search"></i></template>
				<template #label>{{ i18n.ts._customEmojisManager._gridCommon.searchSettings }}</template>
				<template #caption>
					{{ i18n.ts._customEmojisManager._gridCommon.searchSettingCaption }}
				</template>

				<div class="_gaps">
					<div :class="$style.searchArea">
						<MkInput
							v-model="queryName"
							type="search"
							autocapitalize="off"
							@enter="onSearchRequest"
						>
							<template #label>{{ i18n.ts.name }}</template>
						</MkInput>
						<MkInput
							v-model="queryHost"
							type="search"
							autocapitalize="off"
							@enter="onSearchRequest"
						>
							<template #label>{{ i18n.ts.host }}</template>
						</MkInput>
						<MkInput
							v-model="queryLicense"
							type="search"
							autocapitalize="off"
							@enter="onSearchRequest"
						>
							<template #label>{{ i18n.ts.license }}</template>
						</MkInput>
						<MkInput
							v-model="queryUri"
							type="search"
							autocapitalize="off"
							@enter="onSearchRequest"
						>
							<template #label>{{ i18n.ts._customEmojisManager._filter.uri }}</template>
						</MkInput>
						<MkInput
							v-model="queryPublicUrl"
							type="search"
							autocapitalize="off"
							@enter="onSearchRequest"
						>
							<template #label>{{ i18n.ts._customEmojisManager._filter.publicUrl }}</template>
						</MkInput>
					</div>

					<hr>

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

					<MkInput
						v-model="queryLimit"
						type="number"
						:max="100"
					>
						<template #label>{{ i18n.ts._customEmojisManager._gridCommon.searchLimit }}</template>
					</MkInput>

					<div :class="$style.searchButtons">
						<MkButton primary @click="onSearchRequest">
							{{ i18n.ts.search }}
						</MkButton>
						<MkButton @click="onQueryResetButtonClicked">
							{{ i18n.ts.reset }}
						</MkButton>
					</div>
				</div>
			</MkFolder>

			<MkFolder>
				<template #icon><i class="ti ti-notes"></i></template>
				<template #label>{{ i18n.ts._customEmojisManager._gridCommon.registrationLogs }}</template>
				<template #caption>
					{{ i18n.ts._customEmojisManager._gridCommon.registrationLogsCaption }}
				</template>
				<XRegisterLogs :logs="requestLogs"/>
			</MkFolder>

			<EmojiFilterChips
				v-if="activeFilters.length > 0 || sortLabel != null"
				:filters="activeFilters"
				:sortLabel="sortLabel"
				showClearAll
				@clear="onClearFilter"
				@clearAll="onQueryResetButtonClicked"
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
						<MkButton @click="onQueryResetButtonClicked">{{ i18n.ts._customEmojisManager._gridCommon.clearSearch }}</MkButton>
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
					<div>{{ i18n.ts._customEmojisManager._local._list.emojisNothing }}</div>
					<MkButton @click="onQueryResetButtonClicked">{{ i18n.ts._customEmojisManager._gridCommon.clearSearch }}</MkButton>
				</div>

				<template v-else-if="gridItems.length > 0">
					<p :class="$style.licenseNotice">
						<i class="ti ti-info-circle"></i>
						{{ i18n.ts._customEmojisManager._remote.licenseNotice }}
					</p>

					<div :class="$style.toolbar">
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
					</div>

					<div :class="$style.gridArea">
						<EmojiCardView
							v-if="emojiViewMode === 'card'"
							:items="cardItems"
							:changedIds="emptyChangedIds"
							:selectMode="selectMode"
							@open="showDetail"
							@toggle="toggleCardSelection"
						/>
						<MkGrid v-else :data="gridItems" :settings="setupGrid()" @event="onGridEvent"/>
					</div>

					<div :class="$style.footer">
						<div :class="$style.left"></div>

						<div :class="$style.center">
							<MkPagingButtons :current="currentPage" :max="Math.max(allPages, 1)" :buttonCount="5" @pageChanged="onPageChanged"/>
						</div>

						<div :class="$style.right">
							<MkButton primary :disabled="importing" @click="onImportClicked">
								{{ i18n.ts._customEmojisManager._remote.importEmojisButton }} ({{ checkedItemsCount }})
							</MkButton>
						</div>
					</div>
				</template>
			</template>
		</div>
	</template>
</MkStickyContainer>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useCssModule } from 'vue';
import * as Misskey from 'misskey-js';
import type { GridSortOrderKey, RequestLogItem } from '@/pages/admin/custom-emojis-manager.impl.js';
import type { GridCellValueChangeEvent, GridEvent } from '@/components/grid/grid-event.js';
import type { GridSetting } from '@/components/grid/grid.js';
import type { SortOrder } from '@/components/MkSortOrderEditor.define.js';
import MkRemoteEmojiEditDialog from '@/components/MkRemoteEmojiEditDialog.vue';
import { emojiOperations } from '@/pages/admin/custom-emojis-manager.operations.js';
import { countSelected, selectedIdsOf, toggleId } from '@/pages/admin/custom-emojis-manager.selection.js';
import { emojiViewMode, setEmojiViewMode } from '@/pages/admin/custom-emojis-manager.view-state.js';
import { activeRemoteFilters, clearRemoteFilter, describeSortOrders } from '@/pages/admin/custom-emojis-manager.filters.js';
import type { ActiveEmojiFilterField } from '@/pages/admin/custom-emojis-manager.filters.js';
import type { EmojiCardItem } from '@/pages/admin/custom-emojis-manager.impl.js';
import EmojiCardView from './custom-emojis-manager.card-view.vue';
import EmojiFilterChips from './custom-emojis-manager.filter-chips.vue';
import { i18n } from '@/i18n.js';
import MkButton from '@/components/MkButton.vue';
import MkInput from '@/components/MkInput.vue';
import MkGrid from '@/components/grid/MkGrid.vue';
import {
	buildListSignature,
	cloneSortOrders,
	describeApiError,
	gridSortOrderKeys,
	MAX_SORT_KEYS,
	runWithConcurrency,
	sortOrdersToSortKeys,
} from '@/pages/admin/custom-emojis-manager.impl.js';
import type { ApiErrorView } from '@/pages/admin/custom-emojis-manager.impl.js';
import MkFolder from '@/components/MkFolder.vue';
import XRegisterLogs from '@/pages/admin/custom-emojis-manager.logs.vue';
import * as os from '@/os.js';
import MkPagingButtons from '@/components/MkPagingButtons.vue';
import MkSortOrderEditor from '@/components/MkSortOrderEditor.vue';
import MkLoading from '@/components/global/MkLoading.vue';

type GridItem = {
	checked: boolean;
	id: string;
	url: string;
	name: string;
	host: string;
	license: string;
	uri: string;
	publicUrl: string;
};

const IMPORT_CONCURRENCY = 4;

function setupGrid(): GridSetting {
	const $style = useCssModule();

	return {
		root: {
			noOverflowStyle: false,
			rounded: false,
			outerBorder: false,
		},
		row: {
			// グリッドの行数をあらかじめ100行確保する
			minimumDefinitionCount: 100,
			styleRules: [
				{
					// チェックされたら背景色を変える
					condition: ({ row }) => gridItems.value[row.index]?.checked ?? false,
					applyStyle: { className: $style.changedRow },
				},
			],
			contextMenuFactory: (row, context) => {
				return [
					{
						type: 'button',
						text: i18n.ts._customEmojisManager._remote.importSelectionRows,
						icon: 'ti ti-download',
						action: async () => {
							const targets = context.rangedRows.map(it => gridItems.value[it.index]);
							await importEmojis(targets);
						},
					},
				];
			},
		},
		cols: [
			{ bindTo: 'checked', icon: 'ti-download', type: 'boolean', editable: true, width: 34 },
			{ bindTo: 'url', icon: 'ti-icons', type: 'image', editable: false, width: 'auto' },
			{ bindTo: 'name', title: i18n.ts.name, type: 'text', editable: false, width: 'auto' },
			{ bindTo: 'host', title: i18n.ts.host, type: 'text', editable: false, width: 'auto' },
			{ bindTo: 'license', title: i18n.ts.license, type: 'text', editable: false, width: 200 },
			{ bindTo: 'uri', title: i18n.ts._customEmojisManager._filter.uri, type: 'text', editable: false, width: 'auto' },
			{ bindTo: 'publicUrl', title: i18n.ts._customEmojisManager._filter.publicUrl, type: 'text', editable: false, width: 'auto' },
		],
		cells: {
			contextMenuFactory: (col, row, value, context) => {
				return [
					{
						type: 'button',
						text: i18n.ts._customEmojisManager._remote.selectionRowDetail,
						icon: 'ti ti-info-circle',
						action: async () => {
							const item = gridItems.value[row.index];
							if (item != null) showDetail(item.id);
						},
					},
					{
						type: 'button',
						text: i18n.ts._customEmojisManager._remote.importSelectionRangesRows,
						icon: 'ti ti-download',
						action: async () => {
							const targets = context.rangedCells.map(it => gridItems.value[it.row.index]);
							await importEmojis(targets);
						},
					},
				];
			},
		},
	};
}

const serverEmojis = ref<Misskey.entities.EmojiDetailedAdmin[]>([]);
const serverById = new Map<string, Misskey.entities.EmojiDetailedAdmin>();
const allPages = ref<number>(0);
const currentPage = ref<number>(1);

const queryName = ref<string | null>(null);
const queryHost = ref<string | null>(null);
const queryLicense = ref<string | null>(null);
const queryUri = ref<string | null>(null);
const queryPublicUrl = ref<string | null>(null);
const queryLimit = ref<number | null>(100);
const appliedSignature = ref<string | undefined>(undefined);
const sortOrders = ref<SortOrder<GridSortOrderKey>[]>([]);
const requestLogs = ref<RequestLogItem[]>([]);

const gridItems = ref<GridItem[]>([]);

const importing = ref(false);
const initialLoading = ref(true);
const listError = ref<ApiErrorView | null>(null);

let listSequence = 0;
let listAbortController: AbortController | null = null;
let unmounted = false;

const checkedItemsCount = computed(() => countSelected(gridItems.value));

const selectMode = ref(false);
const emptyChangedIds = new Set<string>();

const cardItems = computed<EmojiCardItem[]>(() => gridItems.value.map(it => {
	const emoji = serverById.get(it.id);
	return {
		id: it.id,
		url: it.url,
		name: it.name,
		host: it.host,
		category: emoji?.category ?? '',
		isSensitive: emoji?.isSensitive ?? false,
		localOnly: emoji?.localOnly ?? false,
		checked: it.checked,
	};
}));

async function toggleCardSelection(id: string): Promise<void> {
	const selected = toggleId(new Set(selectedIdsOf(gridItems.value)), id);
	for (const row of gridItems.value) {
		row.checked = selected.has(row.id);
	}
}

function showDetail(id: string): void {
	const item = gridItems.value.find(it => it.id === id);
	if (item == null) return;
	const target = serverById.get(item.id);
	if (target == null) return;
	const { dispose } = os.popup(MkRemoteEmojiEditDialog, {
		emoji: {
			id: target.id,
			name: target.name,
			host: target.host ?? '',
			license: target.license ?? '',
			url: target.publicUrl ?? '',
		},
	}, {
		done: () => {
			dispose();
		},
		closed: () => {
			dispose();
		},
	});
}

function normalizedLimit(): number {
	const limit = Math.floor(Number(queryLimit.value));
	if (!Number.isFinite(limit) || limit < 1) return 100;
	return Math.min(100, limit);
}

function buildQuery(): Misskey.entities.V2AdminEmojiListRequest['query'] {
	return {
		name: emptyStrToUndefined(queryName.value),
		host: emptyStrToUndefined(queryHost.value),
		license: emptyStrToUndefined(queryLicense.value),
		uri: emptyStrToUndefined(queryUri.value),
		publicUrl: emptyStrToUndefined(queryPublicUrl.value),
		hostType: 'remote',
	};
}

function emptyStrToUndefined(value: string | null): string | undefined {
	return value ? value : undefined;
}

async function fetchPage(page: number, signal: AbortSignal) {
	return await emojiOperations.list({
		limit: normalizedLimit(),
		query: buildQuery(),
		page,
		sortKeys: sortOrdersToSortKeys(sortOrders.value) as string[],
	}, signal) as Misskey.entities.V2AdminEmojiListResponse;
}

/**
 * Loads the current page. Any change of filters, sort or limit invalidates the
 * offset and returns to page 1; only the newest request may update state.
 */
async function loadList(options: { resetPage?: boolean } = {}): Promise<boolean> {
	const signature = buildListSignature(buildQuery(), sortOrdersToSortKeys(sortOrders.value), normalizedLimit());
	let page = currentPage.value;
	if (options.resetPage || signature !== appliedSignature.value) page = 1;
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
			serverById.clear();
			for (const emoji of result.emojis) serverById.set(emoji.id, emoji);
			allPages.value = result.allPages;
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
	gridItems.value = emojis.map(it => ({
		checked: checkedBefore.has(it.id),
		id: it.id,
		url: it.publicUrl ?? '',
		name: it.name,
		host: it.host ?? '',
		license: it.license ?? '',
		uri: it.uri ?? '',
		publicUrl: it.publicUrl ?? '',
	}));
}

function onSortOrderUpdate(_sortOrders: SortOrder<GridSortOrderKey>[]) {
	sortOrders.value = cloneSortOrders(_sortOrders);
}

const remoteQuery = computed(() => ({
	name: queryName.value,
	host: queryHost.value,
	license: queryLicense.value,
	uri: queryUri.value,
	publicUrl: queryPublicUrl.value,
}));
const activeFilters = computed(() => activeRemoteFilters(remoteQuery.value));
const sortLabel = computed(() => (sortOrders.value.length > 0 ? describeSortOrders(sortOrders.value) : null));

async function onClearFilter(field: ActiveEmojiFilterField) {
	if (field === 'sort') {
		sortOrders.value = [];
	} else {
		const next = clearRemoteFilter(remoteQuery.value, field);
		queryName.value = next.name;
		queryHost.value = next.host;
		queryLicense.value = next.license;
		queryUri.value = next.uri;
		queryPublicUrl.value = next.publicUrl;
	}
	await loadList({ resetPage: true });
}

async function onSearchRequest() {
	await loadList({ resetPage: true });
}

async function onQueryResetButtonClicked() {
	queryName.value = null;
	queryHost.value = null;
	queryLicense.value = null;
	queryUri.value = null;
	queryPublicUrl.value = null;
	sortOrders.value = [];
	await loadList({ resetPage: true });
}

async function onPageChanged(pageNumber: number) {
	if (pageNumber === currentPage.value) return;
	currentPage.value = pageNumber;
	await loadList();
}

async function onImportClicked() {
	const selected = new Set(selectedIdsOf(gridItems.value));
	const targets = gridItems.value.filter(it => selected.has(it.id));
	await importEmojis(targets);
}

function onGridEvent(event: GridEvent) {
	switch (event.type) {
		case 'cell-value-change':
			onGridCellValueChange(event);
			break;
	}
}

function onGridCellValueChange(event: GridCellValueChangeEvent) {
	const { row, column, newValue } = event;
	if (gridItems.value.length > row.index && column.setting.bindTo in gridItems.value[row.index]) {
		(gridItems.value[row.index] as any)[column.setting.bindTo] = newValue;
	}
}

function formatError(error: unknown): string {
	const view = describeApiError(error);
	return view.code ? `${view.message} (${view.code})` : view.message;
}

async function importEmojis(targets: GridItem[]) {
	if (importing.value) return;
	if (targets.length === 0) return;

	const confirm = await os.confirm({
		type: 'info',
		title: i18n.ts._customEmojisManager._remote.confirmImportEmojisTitle,
		text: i18n.tsx._customEmojisManager._remote.confirmImportEmojisDescription({ count: targets.length }),
	});

	if (confirm.canceled) {
		return;
	}

	importing.value = true;
	try {
		type ImportTarget = GridItem;
		type ImportOutcome = { item: ImportTarget; success: boolean; error?: unknown };

		const outcomes = await runWithConcurrency<ImportTarget, ImportOutcome>(
			targets,
			IMPORT_CONCURRENCY,
			async (item) => {
				try {
					await emojiOperations.copy(item.id);
					return { item, success: true };
				} catch (error) {
					return { item, success: false, error };
				}
			},
			() => !unmounted,
		);

		const finished = outcomes.filter((it): it is ImportOutcome => it != null);
		const skipped = outcomes.length - finished.length;
		const failed = finished.filter(it => !it.success);

		requestLogs.value = [
			...finished.map(it => ({
				failed: !it.success,
				result: it.success ? 'success' as const : 'failed' as const,
				url: it.item.url,
				name: it.item.name,
				error: it.success ? undefined : formatError(it.error),
			})),
			...Array.from({ length: skipped }, () => ({
				failed: true,
				result: 'skipped' as const,
				url: '',
				name: '',
				error: i18n.ts._customEmojisManager._local._list.updateCanceled,
			})),
		];

		if (failed.length > 0 || skipped > 0) {
			await os.alert({
				type: 'error',
				title: i18n.ts.somethingHappened,
				text: `${i18n.tsx._customEmojisManager._remote.importResultSummary({
					success: finished.length - failed.length,
					failed: failed.length,
					skipped,
				})}\n${i18n.ts._customEmojisManager._gridCommon.alertEmojisRegisterFailedDescription}`,
			});
		} else {
			os.toast(i18n.tsx._customEmojisManager._remote.importSucceeded({ count: finished.length }));
		}

		// Importing does not change the remote list itself, but re-reading keeps
		// the rows consistent with the server after a partial failure.
		await loadList();
	} finally {
		importing.value = false;
	}
}

onMounted(async () => {
	await loadList();
});

onBeforeUnmount(() => {
	unmounted = true;
	listAbortController?.abort();
});
</script>

<style module lang="scss">
.root {
	padding: 16px;
	min-width: 0;
}

.changedRow {
	background-color: var(--MI_THEME-infoBg) !important;
}

.searchArea {
	display: grid;
	grid-template-columns: repeat(3, minmax(0, 1fr));
	gap: 16px;
}

.searchButtons {
	display: flex;
	justify-content: flex-end;
	align-items: flex-end;
	flex-wrap: wrap;
	gap: 8px;
}

.sortLimit {
	margin: 8px 0 0;
	font-size: 0.85em;
	opacity: 0.75;
}

.licenseNotice {
	display: flex;
	align-items: center;
	gap: 6px;
	margin: 8px 0;
	font-size: 0.9em;
	opacity: 0.8;
}

.gridArea {
	padding-top: 8px;
	padding-bottom: 8px;
	min-width: 0;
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

.toolbar {
	display: flex;
	align-items: center;
	gap: 8px;
	flex-wrap: wrap;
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

.footer {
	background-color: var(--MI_THEME-bg);

	position: sticky;
	left: 0;
	bottom: 0;
	z-index: 1;
	// stickyで追従させる都合上、フッター自身でpaddingを持つ必要があるため、親要素で画一的に指定している分をネガティブマージンで相殺している
	margin-top: calc(var(--MI-margin) * -1);
	margin-bottom: calc(var(--MI-margin) * -1);
	padding-top: var(--MI-margin);
	padding-bottom: max(var(--MI-margin), env(safe-area-inset-bottom));
	border-top: 1px solid var(--MI_THEME-divider);

	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 8px;

	& .left {
		flex: 1 1 auto;
	}

	& .center {
		display: flex;
		justify-content: center;
		align-items: center;
		flex: 1 1 auto;
	}

	& .right {
		display: flex;
		justify-content: flex-end;
		align-items: center;
		flex: 1 1 auto;
	}
}

@media (max-width: 600px) {
	.searchArea {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}

	.searchButtons {
		justify-content: center;
	}

	.root {
		padding: 8px;
	}

	.toolbar {
	display: flex;
	align-items: center;
	gap: 8px;
	flex-wrap: wrap;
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

.footer {
		gap: 6px;

		& .left {
			display: none;
		}

		& .center,
		& .right {
			flex: 1 1 100%;
			justify-content: center;
		}
	}
}
</style>
