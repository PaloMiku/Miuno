<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkFolder @opened="loadUsage">
	<template #icon><i class="ti ti-database"></i></template>
	<template #label>{{ t('sessionStorageTitle') }}</template>
	<template #caption>{{ t('sessionStorageDescription') }}</template>

	<div class="_gaps_s">
		<div v-if="loading" class="_caption">{{ t('sessionStorageLoading') }}</div>
		<div v-else-if="loadError" class="_caption" :class="styles.error">
			{{ t('sessionStorageLoadFailed') }}
		</div>
		<div v-else-if="items.length === 0" class="_caption">
			{{ t('sessionStorageEmpty') }}
		</div>
		<template v-else>
			<div class="_caption">
				{{ t('sessionStorageTotal', { count: items.length, size: formatSize(totalBytes) }) }}
			</div>
			<div v-for="item in items" :key="item.id" :class="styles.item">
				<div :class="styles.itemText">
					<div :class="styles.itemTitle">{{ titleOf(item) }}</div>
					<div class="_caption">
						{{ t('sessionStorageItemMeta', { date: dateOf(item.updatedAt), size: formatSize(item.bytes) }) }}
					</div>
					<div v-if="item.attachmentCount > 0" class="_caption">
						{{
							t('sessionStorageAttachments', {
								count: item.attachmentCount,
								size: formatSize(item.attachmentBytes),
							})
						}}
					</div>
				</div>
				<MkButton
					small
					iconOnly
					:disabled="disabled || item.deleting"
					:aria-label="t('sessionStorageDeleteLabel', { title: titleOf(item) })"
					@click="confirmDelete(item)"
				>
					<i class="ti ti-trash"></i>
				</MkButton>
			</div>
		</template>
	</div>
</MkFolder>
</template>

<script lang="ts" setup>
import { computed, ref, watch } from 'vue';
import * as os from '@/os.js';
import MkButton from '@/components/MkButton.vue';
import MkFolder from '@/components/MkFolder.vue';
import { formatSize } from '../../services/attachments.js';
import * as db from '../../services/chat/db.js';
import { removeSession, useChatStore } from '../../services/chat/store.js';
import { formatDate } from '../../utils/format.js';
import { useTranslate } from '../../i18n/index.js';
import styles from './SessionStoragePanel.module.css';
import type { SessionStorageUsage } from '../../services/chat/db.js';
import type { SessionSummary } from '../../services/chat/types.js';

const props = withDefaults(defineProps<{ disabled?: boolean }>(), { disabled: false });

const t = useTranslate();
const sessions = useChatStore((state) => state.sessions);
const loading = ref(false);
const loadError = ref(false);
const usages = ref<Record<string, SessionStorageUsage>>({});
const deletingId = ref<string | null>(null);

type StorageItem = SessionSummary & {
	bytes: number
	attachmentBytes: number
	attachmentCount: number
	deleting?: boolean
};

const items = computed<StorageItem[]>(() =>
	sessions.value.map((session) => {
		const usage = usages.value[session.id];
		return {
			...session,
			bytes: usage?.bytes ?? 0,
			attachmentBytes: usage?.attachmentBytes ?? 0,
			attachmentCount: usage?.attachmentCount ?? 0,
			deleting: deletingId.value === session.id,
		};
	}),
);
const totalBytes = computed(() => items.value.reduce((sum, item) => sum + item.bytes, 0));

const titleOf = (session: SessionSummary) => session.title || t('untitledChat');
const dateOf = (timestamp: number) => formatDate(timestamp) ?? '';

let loadSeq = 0;
const loadUsage = async () => {
	const seq = ++loadSeq;
	loading.value = true;
	loadError.value = false;
	try {
		const list = await db.loadSessionStorage();
		if (seq !== loadSeq) {
			return;
		}
		usages.value = Object.fromEntries(list.map((usage) => [usage.id, usage]));
	} catch {
		if (seq === loadSeq) {
			loadError.value = true;
		}
	} finally {
		if (seq === loadSeq) {
			loading.value = false;
		}
	}
};

watch(
	() => sessions.value.map((session) => `${session.id}:${session.updatedAt}`).join('\n'),
	() => {
		void loadUsage();
	},
);

const confirmDelete = async (item: StorageItem) => {
	const { canceled } = await os.confirm({
		type: 'warning',
		title: t('deleteSessionModalContentTitle'),
		text: t('deleteSessionWithFilesDescription'),
		okText: t('delete'),
		cancelText: t('cancel'),
	});
	if (canceled || props.disabled) return;
	deletingId.value = item.id;
	try {
		if (!(await removeSession(item.id))) {
			os.toast(t('sessionDeleteFailed'));
		}
	} finally {
		deletingId.value = null;
	}
};
</script>
