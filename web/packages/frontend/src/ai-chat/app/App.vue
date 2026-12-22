<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div ref="rootRef" class="miuno-ai-chat miuno-ai-chat-app">
	<div :ref="setFrame" :class="styles.frame">
		<TopBar :title="sessionTitle" :siderCollapsed="siderCollapsed"/>
		<div :class="styles.workspace">
			<MobileSider v-if="isMobile"/>
			<Sider v-else-if="!siderCollapsed"/>
			<main :class="styles.main">
				<div v-if="saveError" :class="styles.saveError" role="alert">
					<span>{{ t('sessionSaveFailed') }}</span>
					<Button variant="outlined" size="s" :disabled="importingHistory" @click="retrySaveSessions">
						{{ t('retry') }}
					</Button>
				</div>
				<div :class="styles.content">
					<div v-if="!ready || (activeId !== null && !session)" :class="styles.loadingView">
						<div :class="styles.loadingState" role="status" aria-live="polite">
							<span>
								{{
									t(
										(!ready ? initError : sessionLoadError)
											? !ready
												? 'sessionListLoadFailed'
												: 'sessionLoadFailed'
											: 'sessionLoading'
									)
								}}
							</span>
							<Button
								v-if="!ready ? initError : sessionLoadError"
								variant="outlined"
								size="m"
								@click="retryLoading"
							>
								{{ t('retry') }}
							</Button>
						</div>
					</div>
					<SessionView
						v-else-if="session"
						:session="session"
						:streaming="streaming"
					/>
					<Welcome v-else/>
				</div>
			</main>
			<SearchPanel/>
		</div>
	</div>
	<OcrPreviewDialog/>
	<Toast/>
	<div ref="portalTarget"></div>
</div>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import './global.css';
import './theme.css';
import { useTranslate } from '../i18n/index.js';
import { useSettings } from '../services/settings.js';
import {
	bindChatPersistence,
	initChat,
	retrySaveSessions,
	selectSession,
	useChatStore,
} from '../services/chat/store.js';
import SearchPanel from '../components/search/SearchPanel.vue';
import { closeSearchPanel } from '../components/search/searchPanelState.js';
import SessionView from '../components/session/SessionView.vue';
import Welcome from '../components/session/Welcome.vue';
import Toast from '../components/base/Toast.vue';
import Button from '../components/base/Button.vue';
import { stopReadAloud } from '../services/speech/readAloud.js';
import { closeMobileSider } from '../components/sider/mobileSiderState.js';
import MobileSider from '../components/sider/MobileSider.vue';
import Sider from '../components/sider/Sider.vue';
import TopBar from '../components/topbar/TopBar.vue';
import OcrPreviewDialog from '../components/files/OcrPreviewDialog.vue';
import { refreshBalance } from '../services/balance.js';
import { providePortalTarget } from '../components/base/portal.js';
import { useIsMobile, useMobileViewport, usePreventPageScroll } from './viewport.js';
import { setupTheme } from './theme.js';
import styles from './App.module.css';
import type { ComponentPublicInstance } from 'vue';

const t = useTranslate();
const isMobile = useIsMobile();
// 移动端侧边栏以独立抽屉管理开合状态
const siderCollapsedSetting = useSettings((state) => state.siderCollapsed);
const siderCollapsed = computed(() => siderCollapsedSetting.value && !isMobile.value);
const ready = useChatStore((state) => state.ready);
const initError = useChatStore((state) => state.initError);
const saveError = useChatStore((state) =>
	Object.values(state.sessionSaveErrors).some(Boolean),
);
const importingHistory = useChatStore((state) => state.importingHistory);
const session = useChatStore((state) =>
	state.activeId !== null && Object.hasOwn(state.sessionCache, state.activeId)
		? state.sessionCache[state.activeId]
		: undefined,
);
const sessionTitle = computed(() => {
	if (!session.value) return undefined;
	return session.value.temporary
		? t('temporaryChat')
		: session.value.title || t('untitledChat');
});
const sessionLoadError = useChatStore((state) =>
	state.activeId === null ? false : state.sessionLoadErrors[state.activeId] === true,
);
const frameRef = useMobileViewport(isMobile);
const streaming = useChatStore((state) =>
	state.activeId === null ? false : Object.hasOwn(state.streaming, state.activeId),
);
const activeId = useChatStore((state) => state.activeId);
const provider = useSettings((state) => state.aiProvider);
const apiKey = useSettings((state) =>
	state.aiProvider === 'openrouter' ? state.openrouterApiKey : state.apiKey,
);
const rootRef = ref<HTMLElement | null>(null);
const setFrame = (el: Element | ComponentPublicInstance | null) => {
	frameRef.value = el as HTMLDivElement | null;
};
const portalTarget = ref<HTMLElement | null>(null);

providePortalTarget(portalTarget);

usePreventPageScroll(isMobile);

watch(
	[apiKey, provider],
	() => {
		void refreshBalance(true);
	},
	{ immediate: true },
);

const onVisibilityRefresh = () => {
	if (window.document.visibilityState === 'visible') {
		void refreshBalance();
	}
};
const onWindowFocus = () => {
	void refreshBalance();
};
onMounted(() => {
	window.addEventListener('focus', onWindowFocus);
	window.document.addEventListener('visibilitychange', onVisibilityRefresh);
});

let cleanupTheme: (() => void) | undefined;
let unbindPersistence: (() => void) | undefined;
onMounted(() => {
	cleanupTheme = setupTheme(rootRef);
	unbindPersistence = bindChatPersistence();
});

watch(activeId, () => {
	// 搜索结果面板只属于当前会话
	closeSearchPanel();
	// 切换会话时停止朗读
	stopReadAloud();
	// 移动端选中会话后收起抽屉
	closeMobileSider();
});
watch(isMobile, () => {
	closeMobileSider();
});

onMounted(() => {
	void initChat();
});

onBeforeUnmount(() => {
	window.removeEventListener('focus', onWindowFocus);
	window.document.removeEventListener('visibilitychange', onVisibilityRefresh);
	cleanupTheme?.();
	unbindPersistence?.();
});

const retryLoading = () => {
	if (!ready.value) {
		void initChat();
	} else if (activeId.value !== null) {
		selectSession(activeId.value);
	}
};
</script>

<style scoped>
.miuno-ai-chat {
  position: absolute;
  inset: 0;
  overflow: hidden;
  transform: translateZ(0);
}
</style>
