<!--
SPDX-FileCopyrightText: syuilo and misskey-project
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div class="_gaps">
	<MkButton v-if="$i && ($i.isModerator || $i.policies.canManageCustomEmojis)" primary type="routerLink" to="/custom-emojis-manager">{{ i18n.ts.manageCustomEmojis }}</MkButton>

	<div class="query">
		<MkInput v-model="q" class="" :placeholder="i18n.ts.search" autocapitalize="off">
			<template #prefix><i class="ti ti-search"></i></template>
		</MkInput>
	</div>

	<MkFoldableSection v-if="searchEmojis">
		<template #header>{{ i18n.ts.searchResult }}</template>
		<div :class="$style.emojis">
			<XEmoji v-for="emoji in searchEmojis" :key="emoji.name" :emoji="emoji"/>
		</div>
	</MkFoldableSection>

	<MkFoldableSection v-for="category in customEmojiCategories" :key="category ?? '___root___'" :expanded="false">
		<template #header>{{ category || i18n.ts.other }}</template>
		<div :class="$style.emojis">
			<XEmoji v-for="emoji in emojisInCategory(category)" :key="emoji.name" :emoji="emoji"/>
		</div>
	</MkFoldableSection>
</div>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import * as Misskey from 'misskey-js';
import XEmoji from './emojis.emoji.vue';
import MkButton from '@/components/MkButton.vue';
import MkInput from '@/components/MkInput.vue';
import MkFoldableSection from '@/components/MkFoldableSection.vue';
import { customEmojiCategories, customEmojis, customEmojisByCategory } from '@/custom-emojis.js';
import { normalizeEmojiCase, normalizeEmojiCategory } from '@@/js/emoji-name.js';
import { i18n } from '@/i18n.js';
import { $i } from '@/i.js';

const q = ref('');

function emojisInCategory(category: string | null): Misskey.entities.EmojiSimple[] {
	return customEmojisByCategory.value.get(normalizeEmojiCategory(category)) ?? [];
}

const searchEmojis = computed<Misskey.entities.EmojiSimple[] | null>(() => {
	if (q.value === '' || q.value == null) return null;

	const queryarry = q.value.match(/:([^:\s]+):/gu);
	if (queryarry) {
		const names = new Set(queryarry.map(x => normalizeEmojiCase(x.slice(1, -1))));
		return customEmojis.value.filter(emoji => names.has(normalizeEmojiCase(emoji.name)));
	}
	const query = normalizeEmojiCase(q.value);
	return customEmojis.value.filter(emoji =>
		normalizeEmojiCase(emoji.name).includes(query) ||
		emoji.aliases.some(alias => normalizeEmojiCase(alias).includes(query)),
	);
});
</script>

<style lang="scss" module>
.emojis {
	display: grid;
	grid-template-columns: repeat(auto-fill, minmax(190px, 1fr));
	grid-gap: 12px;
}
</style>
