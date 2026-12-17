<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader v-model:tab="tab" :actions="headerActions" :tabs="headerTabs" :swipable="true">
	<div v-if="tab === 'notes'" class="_spacer" style="--MI_SPACER-w: 800px;">
		<MkPagination :paginator="paginator">
			<template #empty><MkResult type="empty" :text="i18n.ts.noNotes"/></template>

			<template #default="{ items }">
				<MkNote v-for="item in items" :key="item.id" :note="item.note" favorited :class="$style.note"/>
			</template>
		</MkPagination>
	</div>
	<MkClipsList v-else/>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, markRaw, ref } from 'vue';
import MkPagination from '@/components/MkPagination.vue';
import MkNote from '@/components/MkNote.vue';
import MkClipsList from '@/components/MkClipsList.vue';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { useGlobalEvent } from '@/events.js';
import { Paginator } from '@/utility/paginator.js';

const tab = ref('notes');

const paginator = markRaw(new Paginator('i/favorites', {
	limit: 10,
}));

useGlobalEvent('favoriteChanged', (noteId, favorited) => {
	if (favorited) return;
	const item = paginator.items.value.find(entry => entry.note.id === noteId);
	if (item) paginator.removeItem(item.id);
});

const headerActions = computed(() => []);

const headerTabs = computed(() => [{
	key: 'notes',
	title: i18n.ts.notes,
	icon: 'ti ti-star',
}, {
	key: 'clips',
	title: i18n.ts.clips,
	icon: 'ti ti-folder',
}]);

definePage(() => ({
	title: i18n.ts.favorites,
	icon: 'ti ti-star',
}));
</script>

<style lang="scss" module>
.note {
	background: var(--MI_THEME-panel);
	border-radius: var(--MI-radius);
}
</style>
