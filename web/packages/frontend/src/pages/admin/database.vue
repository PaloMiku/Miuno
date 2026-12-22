<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :actions="headerActions" :tabs="headerTabs">
	<div class="_spacer" style="--MI_SPACER-w: 900px; --MI_SPACER-min: 16px; --MI_SPACER-max: 32px;">
		<SearchMarker path="/admin/database" :label="i18n.ts.database" :keywords="['database', 'table', 'storage']" icon="ti ti-database">
			<div class="_gaps_m">
				<MkLoading v-if="loading && tables == null"/>

				<MkInfo v-else-if="error != null" warn>
					<div :class="$style.errorBody">
						<span>{{ i18n.ts._adminPanel._database.loadFailed }}</span>
						<MkButton small @click="load"><i class="ti ti-refresh"></i> {{ i18n.ts.retry }}</MkButton>
					</div>
				</MkInfo>

				<template v-else-if="tables != null">
					<div :class="$style.summary">
						<div :class="[$style.summaryItem, '_panel']">
							<div :class="$style.summaryIcon"><i class="ti ti-table"></i></div>
							<div>
								<div :class="$style.summaryValue">{{ number(tables.length) }}</div>
								<div :class="$style.summaryLabel">{{ i18n.ts._adminPanel._database.tables }}</div>
							</div>
						</div>
						<div :class="[$style.summaryItem, '_panel']">
							<div :class="$style.summaryIcon"><i class="ti ti-list-numbers"></i></div>
							<div>
								<div :class="$style.summaryValue">{{ number(totalRecords) }}</div>
								<div :class="$style.summaryLabel">{{ i18n.ts._adminPanel._database.totalRecords }}</div>
							</div>
						</div>
						<div :class="[$style.summaryItem, '_panel']">
							<div :class="$style.summaryIcon"><i class="ti ti-database"></i></div>
							<div>
								<div :class="$style.summaryValue">{{ bytes(totalSize, 1) }}</div>
								<div :class="$style.summaryLabel">{{ i18n.ts._adminPanel._database.totalSize }}</div>
							</div>
						</div>
					</div>

					<MkInput v-model="query" type="search">
						<template #prefix><i class="ti ti-search"></i></template>
						<template #label>{{ i18n.ts.search }}</template>
						<template #caption>{{ i18n.ts._adminPanel._database.searchPlaceholder }}</template>
					</MkInput>

					<div v-if="filteredTables.length > 0" :class="[$style.table, '_panel']">
						<div :class="[$style.row, $style.headRow]">
							<button type="button" class="_button" :class="$style.sortButton" @click="setSort('name')">
								{{ i18n.ts.name }}
								<i v-if="sortKey === 'name'" :class="sortOrder === 'asc' ? 'ti ti-arrow-up' : 'ti ti-arrow-down'"></i>
							</button>
							<button type="button" class="_button" :class="[$style.sortButton, $style.numCell]" @click="setSort('count')">
								{{ i18n.ts._adminPanel._database.records }}
								<i v-if="sortKey === 'count'" :class="sortOrder === 'asc' ? 'ti ti-arrow-up' : 'ti ti-arrow-down'"></i>
							</button>
							<button type="button" class="_button" :class="[$style.sortButton, $style.numCell]" @click="setSort('size')">
								{{ i18n.ts.size }}
								<i v-if="sortKey === 'size'" :class="sortOrder === 'asc' ? 'ti ti-arrow-up' : 'ti ti-arrow-down'"></i>
							</button>
							<div :class="[$style.numCell, $style.shareCell]">{{ i18n.ts._adminPanel._database.share }}</div>
						</div>

						<div v-for="table in filteredTables" :key="table.name" :class="$style.row">
							<div :class="$style.nameCell">
								<div :class="$style.tableName">{{ table.name }}</div>
								<div :class="$style.barTrack">
									<div :class="$style.barFill" :style="{ width: barWidth(table.size) }"></div>
								</div>
							</div>
							<div :class="[$style.numCell, '_selectable']">{{ number(table.count) }}</div>
							<div :class="[$style.numCell, '_selectable']">{{ bytes(table.size, 1) }}</div>
							<div :class="[$style.numCell, $style.shareCell, '_selectable']">{{ shareText(table.size) }}</div>
						</div>
					</div>

					<MkInfo v-else>{{ i18n.ts._adminPanel._database.noMatch }}</MkInfo>
				</template>
			</div>
		</SearchMarker>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';
import MkButton from '@/components/MkButton.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkInput from '@/components/MkInput.vue';
import MkLoading from '@/components/global/MkLoading.vue';
import { misskeyApi } from '@/utility/misskey-api.js';
import bytes from '@/filters/bytes.js';
import number from '@/filters/number.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';

type TableStat = {
	name: string;
	count: number;
	size: number;
};

type SortKey = 'name' | 'count' | 'size';

const tables = ref<TableStat[] | null>(null);
const loading = ref(true);
const error = ref<unknown>(null);
const query = ref('');
const sortKey = ref<SortKey>('size');
const sortOrder = ref<'asc' | 'desc'>('desc');

async function load() {
	loading.value = true;
	error.value = null;
	try {
		const stats = await misskeyApi('admin/get-table-stats');
		tables.value = Object.entries(stats).map(([name, stat]) => ({
			name,
			count: stat.count,
			size: stat.size,
		}));
	} catch (err) {
		error.value = err;
	} finally {
		loading.value = false;
	}
}

const totalRecords = computed(() => (tables.value ?? []).reduce((sum, table) => sum + table.count, 0));
const totalSize = computed(() => (tables.value ?? []).reduce((sum, table) => sum + table.size, 0));
const maxSize = computed(() => Math.max(1, ...(tables.value ?? []).map(table => table.size)));

const filteredTables = computed(() => {
	const keyword = query.value.trim().toLowerCase();
	const list = (tables.value ?? []).filter(table => keyword === '' || table.name.toLowerCase().includes(keyword));
	const direction = sortOrder.value === 'asc' ? 1 : -1;
	return list.sort((a, b) => {
		if (sortKey.value === 'name') return a.name.localeCompare(b.name) * direction;
		return (a[sortKey.value] - b[sortKey.value]) * direction || a.name.localeCompare(b.name);
	});
});

function setSort(key: SortKey) {
	if (sortKey.value === key) {
		sortOrder.value = sortOrder.value === 'asc' ? 'desc' : 'asc';
	} else {
		sortKey.value = key;
		sortOrder.value = key === 'name' ? 'asc' : 'desc';
	}
}

function barWidth(size: number): string {
	return `${Math.max(size / maxSize.value * 100, size > 0 ? 0.5 : 0)}%`;
}

function shareText(size: number): string {
	if (totalSize.value <= 0) return '0%';
	const share = size / totalSize.value * 100;
	return share < 0.1 ? '<0.1%' : `${share.toFixed(1)}%`;
}

const headerActions = computed(() => [{
	text: i18n.ts.reload,
	icon: 'ti ti-refresh',
	handler: load,
}]);

const headerTabs = computed(() => []);

onMounted(load);

definePage(() => ({
	title: i18n.ts.database,
	icon: 'ti ti-database',
}));
</script>

<style lang="scss" module>
.summary {
	display: grid;
	grid-template-columns: repeat(auto-fit, minmax(min(100%, 180px), 1fr));
	gap: 12px;
}

.summaryItem {
	display: flex;
	align-items: center;
	gap: 12px;
	padding: 12px;
}

.summaryIcon {
	display: grid;
	place-items: center;
	width: 38px;
	height: 38px;
	flex-shrink: 0;
	border-radius: 10px;
	background: var(--MI_THEME-accentedBg);
	color: var(--MI_THEME-accent);
}

.summaryValue {
	font-size: 1.2em;
	font-weight: bold;
}

.summaryLabel {
	font-size: 0.8em;
	opacity: 0.6;
}

.errorBody {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
	flex-wrap: wrap;
}

.table {
	overflow: hidden;
}

.row {
	display: grid;
	grid-template-columns: minmax(0, 1fr) 110px 110px 72px;
	align-items: center;
	gap: 12px;
	padding: 10px 14px;

	&:not(.headRow) {
		border-top: solid 0.5px var(--MI_THEME-divider);
	}
}

.headRow {
	font-size: 0.85em;
	opacity: 0.7;
}

.sortButton {
	display: flex;
	align-items: center;
	gap: 4px;
	padding: 0;
	color: inherit;
	font: inherit;
	text-align: left;
	cursor: pointer;
}

.numCell {
	justify-content: flex-end;
	text-align: right;
	white-space: nowrap;
	font-variant-numeric: tabular-nums;
}

.nameCell {
	min-width: 0;
}

.tableName {
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
	font-family: monospace;
}

.barTrack {
	height: 4px;
	margin-top: 6px;
	border-radius: 2px;
	background: var(--MI_THEME-divider);
	overflow: hidden;
}

.barFill {
	height: 100%;
	border-radius: 2px;
	background: var(--MI_THEME-accent);
}

@media (max-width: 560px) {
	.row {
		grid-template-columns: minmax(0, 1fr) auto auto;
	}

	.shareCell {
		display: none;
	}
}
</style>
