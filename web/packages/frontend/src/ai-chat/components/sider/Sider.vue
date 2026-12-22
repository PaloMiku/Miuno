<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="[styles.sider, mobile && styles.mobile]">
	<button type="button" :class="[styles.navItem, activeId === null && styles.active]" @click="onNewChat">
		<i class="ti ti-pencil ti-fw" aria-hidden="true"></i>
		{{ t('newChat') }}
	</button>
	<div :class="styles.listWrap">
		<div :class="styles.list">
			<div v-for="group in groups" :key="group.key" :class="styles.section">
				<div :class="styles.sectionHeader">{{ group.label }}</div>
				<SessionItem
					v-for="session in group.sessions"
					:key="session.id"
					:session="session"
					:active="session.id === activeId"
					:onDelete="() => (deleting = session)"
				/>
			</div>
		</div>
	</div>
	<div :class="styles.footer">
		<div :class="styles.footerBrand">
			<DeepSeekIcon v-if="provider === 'deepseek'" :class="styles.footerIcon"/>
		</div>
		<button
			type="button"
			:class="styles.footerButton"
			:aria-label="t('settings')"
			:title="t('settings')"
			@click="onOpenSettings"
		>
			<i class="ti ti-settings" aria-hidden="true"></i>
		</button>
	</div>
	<Modal
		v-if="deleting"
		:title="t('deleteSessionModalContentTitle')"
		@close="onDeleteModalClose"
	>
		<template #footer>
			<Button variant="outlined" :disabled="deletePending" @click="deleting = null">
				{{ t('cancel') }}
			</Button>
			<Button variant="danger" :disabled="deletePending" @click="confirmDelete">
				{{ t('delete') }}
			</Button>
		</template>
		{{ t('deleteSessionWithFilesDescription') }}
	</Modal>
</div>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useTranslate } from '../../i18n/index.js';
import { groupSessions } from '../../services/chat/sessionGroups.js';
import { newChat, removeSession, useChatStore } from '../../services/chat/store.js';
import { useSettings } from '../../services/settings.js';
import Button from '../base/Button.vue';
import DeepSeekIcon from '../base/icons/DeepSeekIcon.vue';
import Modal from '../base/Modal.vue';
import { showToast } from '../base/toastState.js';
import { useAssistantSettings } from '../settings/useAssistantSettings.js';
import { closeMobileSider } from './mobileSiderState.js';
import SessionItem from './SessionItem.vue';
import styles from './Sider.module.css';
import type { SessionSummary } from '../../services/chat/types.js';

const props = withDefaults(defineProps<{ mobile?: boolean }>(), { mobile: false });

const t = useTranslate();
const provider = useSettings((state) => state.aiProvider);
const { openSettings } = useAssistantSettings();
const sessions = useChatStore((state) => state.sessions);
const activeId = useChatStore((state) => state.activeId);
const now = ref(Date.now());
const groups = computed(() => groupSessions(sessions.value, now.value, t));
const deleting = ref<SessionSummary | null>(null);
const deletePending = ref(false);

let timer: number | undefined;
const refresh = () => {
	window.clearTimeout(timer);
	const time = Date.now();
	now.value = time;
	const midnight = new Date(time).setHours(24, 0, 0, 0);
	timer = window.setTimeout(refresh, midnight - time);
};
const onVisibilityChange = () => {
	if (window.document.visibilityState === 'visible') {
		refresh();
	}
};
onMounted(() => {
	refresh();
	window.document.addEventListener('visibilitychange', onVisibilityChange);
	window.addEventListener('focus', refresh);
});
onBeforeUnmount(() => {
	window.clearTimeout(timer);
	window.document.removeEventListener('visibilitychange', onVisibilityChange);
	window.removeEventListener('focus', refresh);
});

const onNewChat = () => {
	newChat();
	closeMobileSider();
};
const onOpenSettings = () => {
	closeMobileSider();
	openSettings();
};
const onDeleteModalClose = () => {
	if (!deletePending.value) {
		deleting.value = null;
	}
};
const confirmDelete = async () => {
	if (!deleting.value) return;
	deletePending.value = true;
	try {
		if (await removeSession(deleting.value.id)) {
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
