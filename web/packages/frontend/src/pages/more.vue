<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<PageWithHeader :actions="actions" :displayMyAvatar="true">
	<div class="_spacer" style="--MI_SPACER-w: 600px; --MI_SPACER-min: 20px; --MI_SPACER-max: 32px;">
		<MkSuperMenu :def="groups" grid large/>
	</div>
</PageWithHeader>
</template>

<script lang="ts" setup>
import { computed, inject, unref } from 'vue';
import type { SuperMenuDef } from '@/components/MkSuperMenu.vue';
import MkSuperMenu from '@/components/MkSuperMenu.vue';
import { getAccountMenu } from '@/accounts.js';
import * as os from '@/os.js';
import { globalEvents } from '@/events.js';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import { isMoreMenuItem, isNavbarItemVisible, navbarItemDef } from '@/navbar.js';
import { definePage } from '@/page.js';
import { prefer } from '@/preferences.js';
import { store } from '@/store.js';
import { toggleRealtimeMode } from '@/ui/_common_/common.js';

const thinHeader = inject('shouldHeaderThin', false);
const actions = computed(() => [{
	text: i18n.ts.realtimeMode,
	icon: store.r.realtimeMode.value ? 'ti ti-bolt' : 'ti ti-bolt-off',
	highlighted: store.r.realtimeMode.value,
	handler: toggleRealtimeMode,
}]);

function menuItems(keys: string[]): SuperMenuDef['items'] {
	const items: SuperMenuDef['items'] = [];
	for (const key of keys) {
		if (key === 'notifications' || key === 'aiChat' || !isNavbarItemVisible(key)) continue;
		const { title, icon, indicated: indicator, to, action } = navbarItemDef[key];
		const indicated = unref(indicator);
		if (to) items.push({ text: title, icon, indicated, to });
		else if (action) items.push({ type: 'button', text: title, icon, indicated, action });
	}
	return items;
}

const groups = computed(() => {
	const pinned = new Set(prefer.r.menu.value);
	const shortcuts = menuItems([...pinned]);
	const other = menuItems(Object.keys(navbarItemDef).filter(key => !pinned.has(key) && isMoreMenuItem(key)));
	const tools: SuperMenuDef['items'] = [{
		type: 'button',
		icon: 'ti ti-apps',
		text: i18n.ts.widgets,
		action: () => { globalEvents.emit('openWidgets'); },
	}, {
		icon: 'ti ti-settings',
		text: i18n.ts.settings,
		to: '/settings',
	}];
	if (thinHeader) {
		tools.unshift({
			type: 'button',
			icon: 'ti ti-user',
			text: i18n.ts.account,
			action: async ev => {
				const anchor = ev.currentTarget ?? ev.target;
				os.popupMenu(await getAccountMenu({ withExtraOperation: true }), anchor);
			},
		});
	}
	if (prefer.r.showNavbarSubButtons.value) {
		tools.push({ icon: 'ti ti-settings-2', text: i18n.ts.navbar, to: '/settings/navbar' });
	}
	if ($i?.isAdmin || $i?.isModerator) {
		tools.push({ icon: 'ti ti-dashboard', text: i18n.ts.controlPanel, to: '/admin' });
	}
	return [
		{ title: i18n.ts.quickAction, items: shortcuts },
		{ title: i18n.ts.other, items: other },
		{ title: i18n.ts.tools, items: tools },
	].filter(group => group.items.length > 0);
});

definePage(() => ({
	title: i18n.ts.more,
	icon: 'ti ti-layout-grid',
}));
</script>
