<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="_gaps_m">
	<MkSuperMenu :def="menuDef"/>

	<MkPreferenceContainer k="devMode">
		<MkSwitch v-model="devMode">
			<template #label>{{ i18n.ts.devMode }}</template>
		</MkSwitch>
	</MkPreferenceContainer>
</div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import type { SuperMenuDef } from '@/components/MkSuperMenu.vue';
import MkSuperMenu from '@/components/MkSuperMenu.vue';
import MkSwitch from '@/components/MkSwitch.vue';
import MkPreferenceContainer from '@/components/MkPreferenceContainer.vue';
import { clearCache } from '@/utility/clear-cache.js';
import { i18n } from '@/i18n.js';
import { definePage } from '@/page.js';
import { prefer } from '@/preferences.js';

const devMode = prefer.model('devMode');

const menuDef = computed<SuperMenuDef[]>(() => [{
	items: [{
		type: 'button',
		icon: 'ti ti-refresh',
		text: i18n.ts.reload,
		action: () => {
			window.location.reload();
		},
	}, {
		type: 'button',
		icon: 'ti ti-trash',
		text: i18n.ts.clearCache,
		action: () => {
			clearCache();
		},
	}],
}, {
	title: i18n.ts.developerTools,
	items: [{
		icon: 'ti ti-bug',
		text: i18n.ts.debug,
		to: '/debug',
	}, {
		icon: 'ti ti-terminal-2',
		text: 'API Console',
		to: '/api-console',
	}, {
		icon: 'ti ti-terminal-2',
		text: i18n.ts.scratchpad,
		to: '/scratchpad',
	}, {
		icon: 'ti ti-adjustments',
		text: i18n.ts.registry,
		to: '/registry',
	}],
}]);

definePage(() => ({
	title: i18n.ts.advancedSettings,
	icon: 'ti ti-adjustments',
}));
</script>
