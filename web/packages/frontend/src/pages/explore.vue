<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader v-model:tab="tab" :tabs="headerTabs">
	<form class="_spacer" :class="$style.search" role="search" @submit.prevent="submit">
		<MkInput v-model="draft" type="search" large :placeholder="i18n.ts.search" :autofocus="initialTab === 'search'" @keydown.esc="clear">
			<template #prefix><i class="ti ti-search"></i></template>
		</MkInput>
		<MkButton type="submit" primary :disabled="!draft.trim()">{{ i18n.ts.search }}</MkButton>
		<MkButton v-if="submitted" transparent @click="clear">{{ i18n.ts.cancel }}</MkButton>
	</form>
	<div v-if="submitted" class="_spacer" style="--MI_SPACER-w: 800px;">
		<template v-if="tab === 'note'">
			<XNote v-if="notesSearchAvailable" :key="submitted" :query="submitted" embedded/>
			<MkInfo v-else warn>{{ i18n.ts.notesSearchNotAvailable }}</MkInfo>
		</template>
		<XUser v-else-if="usersSearchAvailable" :key="submitted" :query="submitted" embedded/>
		<MkInfo v-else warn>{{ i18n.ts.usersSearchNotAvailable }}</MkInfo>
	</div>
	<XFeatured v-else-if="tab === 'featured'"/>
	<XUsers v-else-if="tab === 'users'"/>
	<XRoles v-else-if="tab === 'roles'"/>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, ref, watch } from 'vue';
import XFeatured from './explore.featured.vue';
import XUsers from './explore.users.vue';
import XRoles from './explore.roles.vue';
import XNote from './search.note.vue';
import XUser from './search.user.vue';
import { notesSearchAvailable, usersSearchAvailable } from '@/utility/check-permissions.js';
import MkInput from '@/components/MkInput.vue';
import MkInfo from '@/components/MkInfo.vue';
import MkButton from '@/components/MkButton.vue';
import { definePage } from '@/page.js';
import { i18n } from '@/i18n.js';

const props = withDefaults(defineProps<{
	initialTab?: string;
	query?: string;
}>(), {
	initialTab: undefined,
	query: '',
});

const draft = ref('');
const submitted = ref('');
const browseTab = ref('featured');
const tab = ref('featured');

watch([() => props.query, () => props.initialTab], ([query, initialTab]) => {
	tab.value = initialTab === 'users' || initialTab === 'roles' ? initialTab : 'featured';
	submitted.value = '';
	draft.value = query;
	submit();
}, { immediate: true });

watch(draft, value => {
	if (!value.trim() && submitted.value) clear();
});

function submit() {
	const query = draft.value.trim();
	if (!query) return;
	if (!submitted.value) {
		browseTab.value = tab.value;
		tab.value = usersSearchAvailable && (tab.value === 'users' || !notesSearchAvailable) ? 'user' : 'note';
	}
	submitted.value = query;
}

function clear() {
	draft.value = '';
	if (submitted.value) tab.value = browseTab.value;
	submitted.value = '';
}

const headerTabs = computed(() => submitted.value ? [{
	key: 'note',
	title: i18n.ts.notes,
	icon: 'ti ti-pencil',
}, {
	key: 'user',
	title: i18n.ts.users,
	icon: 'ti ti-users',
}] : [{
	key: 'featured',
	icon: 'ti ti-bolt',
	title: i18n.ts.featured,
}, {
	key: 'users',
	icon: 'ti ti-users',
	title: i18n.ts.users,
}, {
	key: 'roles',
	icon: 'ti ti-badges',
	title: i18n.ts.roles,
}]);

definePage(() => ({
	title: i18n.ts.explore,
	icon: 'ti ti-compass',
}));
</script>

<style lang="scss" module>
.search {
	--MI_SPACER-w: 800px;
	display: flex;
	align-items: center;
	gap: 8px;
	padding-bottom: 0;

	> :first-child {
		flex: 1;
		min-width: 0;
	}
}
</style>
