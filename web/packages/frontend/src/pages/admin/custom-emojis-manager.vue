<!--
SPDX-FileCopyrightText: syuilo and other misskey contributors
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader v-model:tab="headerTab" :tabs="headerTabs" :actions="headerActions">
	<XGridLocalComponent v-if="headerTab === 'local'" ref="localList" :class="$style.local"/>
	<XGridRemoteComponent v-else-if="headerTab === 'remote'"/>
	<XRegisterComponent v-else-if="headerTab === 'register'"/>
</PageWithHeader>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef } from 'vue';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import XGridLocalComponent from '@/pages/admin/custom-emojis-manager.local.list.vue';
import XGridRemoteComponent from '@/pages/admin/custom-emojis-manager.remote.vue';
import XRegisterComponent from '@/pages/admin/custom-emojis-manager.register.vue';
import { hasUnsavedDrafts } from '@/pages/admin/custom-emojis-manager.guard.js';

type PageMode = 'local' | 'remote' | 'register';

const headerTab = ref<PageMode>('local');
const localList = useTemplateRef<InstanceType<typeof XGridLocalComponent>>('localList');

const headerActions = computed(() => headerTab.value === 'local' ? localList.value?.headerActions ?? null : null);

const headerTabs = computed(() => [{
	key: 'local',
	title: i18n.ts.local,
}, {
	key: 'remote',
	title: i18n.ts.remote,
}, {
	key: 'register',
	title: i18n.ts._customEmojisManager._local.tabTitleRegister,
}]);

// Drafts live in a module-level store, so switching tabs or navigating inside
// the app and coming back restores them. Only a full document unload would
// destroy that memory, which is what this guard asks about.
function onBeforeUnload(event: BeforeUnloadEvent) {
	if (!hasUnsavedDrafts()) return;
	event.preventDefault();
	event.returnValue = '';
}

onMounted(() => {
	window.addEventListener('beforeunload', onBeforeUnload);
});

onBeforeUnmount(() => {
	window.removeEventListener('beforeunload', onBeforeUnload);
});

definePage(computed(() => ({
	title: i18n.ts.customEmojis,
	icon: 'ti ti-icons',
	needWideArea: true,
})));
</script>

<style lang="css" module>
.local {
	height: calc(100dvh - var(--MI-stickyTop) - var(--MI-stickyBottom));
	overflow: clip;
}
</style>
