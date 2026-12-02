<!--
SPDX-FileCopyrightText: misskey-go contributors
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div v-if="filters.length > 0 || sortLabel != null" :class="$style.root">
	<button
		v-for="filter in filters"
		:key="filter.field"
		class="_button"
		:class="$style.chip"
		:title="i18n.ts._customEmojisManager._filter.clearCondition"
		:data-filter-field="filter.field"
		@click="emit('clear', filter.field)"
	>
		<span :class="$style.chipLabel">{{ labelOf(filter.field) }}</span>
		<span :class="$style.chipValue">{{ filter.value }}</span>
		<i class="ti ti-x" :class="$style.chipClose"></i>
	</button>
	<button
		v-if="sortLabel != null"
		class="_button"
		:class="[$style.chip, $style.sortChip]"
		:title="i18n.ts._customEmojisManager._filter.clearCondition"
		data-filter-field="sort"
		@click="emit('clear', 'sort')"
	>
		<span :class="$style.chipLabel">{{ i18n.ts._customEmojisManager._gridCommon.sortOrder }}</span>
		<span :class="$style.chipValue">{{ sortLabel }}</span>
		<i class="ti ti-x" :class="$style.chipClose"></i>
	</button>
	<button v-if="showClearAll" class="_button" :class="$style.clearAll" data-filter-clear-all @click="emit('clearAll')">
		{{ i18n.ts._customEmojisManager._filter.clearAll }}
	</button>
</div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import { i18n } from '@/i18n.js';
import type { ActiveEmojiFilter, ActiveEmojiFilterField } from '@/pages/admin/custom-emojis-manager.filters.js';

const props = defineProps<{
	filters: ActiveEmojiFilter[];
	sortLabel: string | null;
	showClearAll?: boolean;
}>();

const emit = defineEmits<{
	(ev: 'clear', field: ActiveEmojiFilterField): void;
	(ev: 'clearAll'): void;
}>();

const fieldLabels = computed<Record<ActiveEmojiFilterField, string>>(() => ({
	name: i18n.ts.name,
	category: i18n.ts.category,
	aliases: i18n.ts._customEmojisManager._filter.aliases,
	type: i18n.ts._customEmojisManager._filter.type,
	license: i18n.ts.license,
	host: i18n.ts._customEmojisManager._filter.host,
	uri: i18n.ts._customEmojisManager._filter.uri,
	publicUrl: i18n.ts._customEmojisManager._filter.publicUrl,
	sensitive: i18n.ts.sensitive,
	localOnly: i18n.ts.localOnly,
	roles: i18n.ts.rolesThatCanBeUsedThisEmojiAsReaction,
	updatedAtFrom: i18n.ts._customEmojisManager._filter.updatedAtFrom,
	updatedAtTo: i18n.ts._customEmojisManager._filter.updatedAtTo,
	sort: i18n.ts._customEmojisManager._gridCommon.sortOrder,
}));

function labelOf(field: ActiveEmojiFilterField): string {
	return fieldLabels.value[field];
}
</script>

<style lang="scss" module>
.root {
	display: flex;
	flex-wrap: wrap;
	gap: 6px;
	align-items: center;
}

.chip {
	display: inline-flex;
	align-items: center;
	gap: 4px;
	max-width: 100%;
	padding: 3px 8px;
	border-radius: 999px;
	background: var(--MI_THEME-buttonBg);
	font-size: 0.85em;
	line-height: 1.5;
	color: var(--MI_THEME-fg);
	overflow: hidden;

	&:hover {
		background: var(--MI_THEME-buttonHoverBg);
	}
}

.sortChip {
	background: var(--MI_THEME-accentedBg);
}

.chipLabel {
	flex-shrink: 0;
	opacity: 0.7;
}

.chipValue {
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
	font-weight: 600;
}

.chipClose {
	flex-shrink: 0;
	font-size: 0.9em;
	opacity: 0.7;

	.chip:hover & {
		opacity: 1;
	}
}

.clearAll {
	flex-shrink: 0;
	padding: 3px 8px;
	border-radius: 999px;
	font-size: 0.85em;
	color: var(--MI_THEME-accent);
	background: transparent;

	&:hover {
		background: var(--MI_THEME-buttonHoverBg);
	}
}
</style>
