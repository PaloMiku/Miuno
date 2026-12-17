<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="styles.panel">
	<div :class="styles.row">
		<div :class="styles.text">
			<div :class="styles.label">{{ t('sessionStorageTitle') }}</div>
			<div :class="styles.description">{{ t('sessionStorageDescription') }}</div>
		</div>
		<button
			type="button"
			:class="styles.toggle"
			:aria-expanded="expanded"
			:aria-controls="listId"
			:aria-label="t(expanded ? 'sessionStorageCollapse' : 'sessionStorageExpand')"
			@click="toggle"
		>
			<IconChevronDownOutline14 v-if="expanded"/>
			<IconChevronRightOutline14 v-else/>
		</button>
	</div>
	<div v-if="expanded" :id="listId" :class="styles.listPanel">
		<div v-if="loading" :class="styles.notice">{{ t('sessionStorageLoading') }}</div>
		<div v-else-if="loadError" :class="[styles.notice, styles.error]">
			{{ t('sessionStorageLoadFailed') }}
		</div>
		<div v-else-if="items.length === 0" :class="styles.notice">
			{{ t('sessionStorageEmpty') }}
		</div>
		<template v-else>
			<div :class="styles.total">
				{{ t('sessionStorageTotal', { count: items.length, size: formatSize(totalBytes) }) }}
			</div>
			<ul :class="styles.list">
				<li v-for="item in items" :key="item.id" :class="styles.item">
					<div :class="styles.itemText">
						<div :class="styles.itemTitle">{{ titleOf(item) }}</div>
						<div :class="styles.itemMeta">
							{{ t('sessionStorageItemMeta', { date: dateOf(item.updatedAt), size: formatSize(item.bytes) }) }}
						</div>
						<div v-if="item.attachmentCount > 0" :class="styles.itemMeta">
							{{
								t('sessionStorageAttachments', {
									count: item.attachmentCount,
									size: formatSize(item.attachmentBytes),
								})
							}}
						</div>
					</div>
					<button
						type="button"
						:class="styles.deleteButton"
						:aria-label="t('sessionStorageDeleteLabel', { title: titleOf(item) })"
						:disabled="disabled || item.deleting"
						@click="deleting = item"
					>
						<IconTrashOutline16/>
					</button>
				</li>
			</ul>
		</template>
	</div>
	<Modal
		v-if="deleting"
		:title="t('deleteSessionModalContentTitle')"
		@close="onDeleteClose"
	>
		<template #footer>
			<div :class="styles.deleteActions" :aria-busy="deletePending">
				<Button variant="outlined" autofocus :disabled="deletePending" @click="onDeleteClose">
					{{ t('cancel') }}
				</Button>
				<Button variant="danger" :disabled="deletePending" @click="confirmDelete">
					{{ t('delete') }}
				</Button>
			</div>
		</template>
		{{ t('deleteSessionWithFilesDescription') }}
	</Modal>
</div>
</template>

<script lang="ts" setup>
import { computed, ref, useId, watch } from 'vue';
import { formatSize } from '../../services/attachments.js';
import * as db from '../../services/chat/db.js';
import { removeSession, useChatStore } from '../../services/chat/store.js';
import { formatDate } from '../../utils/format.js';
import { useTranslate } from '../../i18n/index.js';
import Button from '../base/Button.vue';
import Modal from '../base/Modal.vue';
import {
	IconChevronDownOutline14,
	IconChevronRightOutline14,
	IconTrashOutline16,
} from '../base/icons.js';
import { showToast } from '../base/toastState.js';
import styles from './SessionStoragePanel.module.css';
import type { SessionStorageUsage } from '../../services/chat/db.js';
import type { SessionSummary } from '../../services/chat/types.js';

const props = withDefaults(defineProps<{ disabled?: boolean }>(), { disabled: false });

const t = useTranslate();
const listId = useId();
const sessions = useChatStore((state) => state.sessions);
const expanded = ref(false);
const loading = ref(false);
const loadError = ref(false);
const usages = ref<Record<string, SessionStorageUsage>>({});
const deleting = ref<SessionSummary | null>(null);
const deletePending = ref(false);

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
			deleting: deletePending.value && deleting.value?.id === session.id,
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

const toggle = () => {
	expanded.value = !expanded.value;
	if (expanded.value) {
		void loadUsage();
	}
};

watch(
	() => sessions.value.map((session) => `${session.id}:${session.updatedAt}`).join('\n'),
	() => {
		if (expanded.value) {
			void loadUsage();
		}
	},
);

const onDeleteClose = () => {
	if (!deletePending.value) {
		deleting.value = null;
	}
};

const confirmDelete = async () => {
	if (!deleting.value || deletePending.value) {
		return;
	}
	const target = deleting.value;
	deletePending.value = true;
	try {
		if (await removeSession(target.id)) {
			deleting.value = null;
		} else {
			showToast({ key: 'sessionDeleteFailed', type: 'error' });
		}
	} finally {
		deletePending.value = false;
	}
};
void props;
</script>
