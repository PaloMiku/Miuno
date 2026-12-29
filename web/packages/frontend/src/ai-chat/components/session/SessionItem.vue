<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<input
	v-if="editing"
	:class="styles.renameInput"
	:value="displayTitle"
	autofocus
	@focus="(event) => (event.target as HTMLInputElement).select()"
	@blur="(event) => finish((event.target as HTMLInputElement).value)"
	@keydown="onKeyDown"
/>
<div
	v-else
	:class="[styles.item, active && styles.active]"
	@click="onSelect"
>
	<div :class="styles.itemMain">
		<i v-if="session.pinned" class="ti ti-pin" :class="styles.pinIcon" aria-hidden="true"></i>
		<div :class="styles.title">{{ displayTitle }}</div>
		<div :class="styles.action" @click.stop>
			<Menu :options="menuOptions">
				<template #default="{ toggle }">
					<IconButton :icon="IconEllipsisOutline16" :aria-label="t('more')" @click="toggle"/>
				</template>
			</Menu>
		</div>
	</div>
	<div v-if="running || date" :class="styles.meta">
		<span v-if="running" :class="styles.running" aria-hidden="true">
			<i></i><i></i><i></i>
		</span>
		<span v-if="date" :class="styles.date">{{ date }}</span>
	</div>
</div>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { IconEditOutline16, IconEllipsisOutline16, IconPinOutline16, IconTrashOutline16 } from '../base/icons.js';
import IconButton from '../base/IconButton.vue';
import Menu from '../base/Menu.vue';
import styles from './SessionItem.module.css';
import type { SessionSummary } from '../../services/chat/types.js';

const props = defineProps<{
	session: SessionSummary
	active: boolean
	running?: boolean
	date?: string
}>();

const emit = defineEmits<{
	select: []
	delete: []
	rename: [title: string]
	togglePin: []
}>();

const t = useTranslate();
const editing = ref(false);
const displayTitle = computed(() => props.session.title || t('untitledChat'));

const finish = (title: string) => {
	if (!editing.value) return;
	editing.value = false;
	const trimmed = title.trim();
	if (trimmed && trimmed !== displayTitle.value) {
		emit('rename', trimmed);
	}
};
const onSelect = () => {
	emit('select');
};
const onKeyDown = (event: KeyboardEvent) => {
	if (event.key === 'Enter' && !event.isComposing) {
		finish((event.currentTarget as HTMLInputElement).value);
	} else if (event.key === 'Escape') {
		editing.value = false;
	}
};
const menuOptions = computed(() => [
	{
		key: 'rename',
		label: t('sessionItemMenuRenameOption'),
		icon: IconEditOutline16,
		onSelect: () => {
			editing.value = true;
		},
	},
	{
		key: 'pin',
		label: t(props.session.pinned ? 'unpin' : 'pin'),
		icon: IconPinOutline16,
		onSelect: () => {
			emit('togglePin');
		},
	},
	{
		key: 'delete',
		label: t('delete'),
		icon: IconTrashOutline16,
		danger: true,
		onSelect: () => {
			emit('delete');
		},
	},
]);
</script>
