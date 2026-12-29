<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<div :class="$style.root">
	<section :class="$style.balanceCard">
		<div :class="$style.balanceHead">
			<span :class="$style.balanceTitle"><i class="ti ti-wallet"></i>{{ t('deepseekQuota') }}</span>
			<button
				type="button"
				:class="$style.iconButton"
				:disabled="!balanceReady || refreshing || balanceStatus === 'loading'"
				:aria-label="t('accountRefresh')"
				:title="t('accountRefresh')"
				@click="refresh"
			>
				<i class="ti ti-refresh"></i>
			</button>
		</div>
		<div :class="$style.balanceValue">{{ balanceText }}</div>
		<div :class="$style.balanceMeta">{{ balanceMeta }}</div>
	</section>

	<button type="button" :class="$style.newChat" :disabled="!chatReady" @click="onNewChat">
		<i class="ti ti-pencil"></i>
		<span>{{ t('newChat') }}</span>
	</button>

	<div :class="$style.listWrap">
		<div :class="$style.list">
			<div v-if="loadFailed || chatError" :class="$style.message">
				<span>{{ t('sessionListLoadFailed') }}</span>
				<button type="button" :class="$style.retry" @click="retryChat">{{ t('retry') }}</button>
			</div>
			<div v-else-if="!chatReady" :class="$style.message">{{ t('sessionLoading') }}</div>
			<div v-else-if="sessions.length === 0" :class="$style.message">{{ t('noChats') }}</div>
			<template v-else>
				<div v-for="group in groups" :key="group.key" :class="$style.group">
					<div :class="$style.groupHeader">{{ group.label }}</div>
					<SessionItem
						v-for="session in group.sessions"
						:key="session.id"
						:session="session"
						:active="session.id === activeId"
						:running="runningIds.includes(session.id)"
						:date="formatDateFn ? (formatDateFn(session.updatedAt) ?? undefined) : undefined"
						@select="onSelectSession(session)"
						@rename="onRenameSession(session, $event)"
						@togglePin="onTogglePin(session)"
						@delete="onDeleteSession(session)"
					/>
				</div>
			</template>
		</div>
	</div>

	<div :class="$style.footer">
		<div :class="$style.footerBrand">
			<DeepSeekIcon v-if="provider === 'deepseek'" :class="$style.footerIcon"/>
		</div>
		<button
			type="button"
			:class="$style.footerButton"
			:aria-label="t('settings')"
			:title="t('settings')"
			@click="onOpenSettings"
		>
			<i class="ti ti-settings" aria-hidden="true"></i>
		</button>
	</div>
</div>
</template>

<script lang="ts" setup>
import { computed, inject, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue';
import type { Balance } from '@/ai-chat/services/providers/types.js';
import type { SessionSummary } from '@/ai-chat/services/chat/types.js';
import { useTranslate } from '@/ai-chat/i18n/index.js';
import { setStorageUserId } from '@/ai-chat/services/storage.js';
import { useIsMobile } from '@/ai-chat/app/viewport.js';
import DeepSeekIcon from '@/ai-chat/components/base/icons/DeepSeekIcon.vue';
import SessionItem from '@/ai-chat/components/session/SessionItem.vue';
import { DI } from '@/di.js';
import { useRouter } from '@/router.js';
import { $i } from '@/i.js';
import * as os from '@/os.js';

type BalanceModule = typeof import('@/ai-chat/services/balance.js');
type ChatModule = typeof import('@/ai-chat/services/chat/store.js');
type FormatModule = typeof import('@/ai-chat/utils/format.js');
type SessionGroupsModule = typeof import('@/ai-chat/services/chat/sessionGroups.js');
type BalanceStatus = 'idle' | 'loading' | 'ready' | 'error';

const t = useTranslate();
const router = useRouter();
const isMobile = useIsMobile();
const shellPanel = inject(DI.shellPanel, null);

const balanceReady = ref(false);
const balanceStatus = ref<BalanceStatus>('loading');
const balance = ref<Balance | null>(null);
const balanceError = ref<'unauthorized' | 'network' | null>(null);
const refreshing = ref(false);
const formatFns = shallowRef<Pick<BalanceModule, 'formatBalance' | 'formatBalanceMeta'> | null>(null);

const chatReady = ref(false);
const chatError = ref(false);
const loadFailed = ref(false);
const sessions = ref<SessionSummary[]>([]);
const activeId = ref<string | null>(null);
const runningIds = ref<string[]>([]);
const formatDateFn = shallowRef<FormatModule['formatDate'] | null>(null);
const groupSessionsFn = shallowRef<SessionGroupsModule['groupSessions'] | null>(null);
const now = ref(Date.now());
const provider = ref<string | null>(null);

const groups = computed(() =>
	groupSessionsFn.value ? groupSessionsFn.value(sessions.value, now.value, t) : [],
);

const balanceText = computed(() =>
	balance.value && formatFns.value ? formatFns.value.formatBalance(balance.value) : '--',
);

const balanceMeta = computed(() => {
	if (balance.value && formatFns.value) {
		return formatFns.value.formatBalanceMeta(balance.value);
	}
	if (balanceStatus.value === 'error') {
		return t(balanceError.value === 'unauthorized' ? 'balanceUnauthorized' : 'balanceError');
	}
	if (balanceStatus.value === 'loading') return t('balanceLoading');
	return t('balanceEmpty');
});

let disposed = false;
let balanceModule: BalanceModule | null = null;
let chatModule: ChatModule | null = null;
let unsubscribeBalance: (() => void) | null = null;
let unsubscribeChat: (() => void) | null = null;
let unsubscribeSettings: (() => void) | null = null;
let timer: number | undefined;
let dayTimer: number | undefined;

const REFRESH_INTERVAL = 60_000;

const applyBalance = (state: { status: BalanceStatus; balance: Balance | null; error: 'unauthorized' | 'network' | null }) => {
	balanceStatus.value = state.status;
	balance.value = state.balance;
	balanceError.value = state.error;
};

const applyChat = (state: { sessions: SessionSummary[]; ready: boolean; initError: boolean; activeId: string | null; streaming: Record<string, AbortController> }) => {
	chatReady.value = state.ready;
	chatError.value = state.initError;
	sessions.value = state.sessions;
	activeId.value = state.activeId;
	runningIds.value = Object.keys(state.streaming);
};

const applySettings = (state: { aiProvider: string }) => {
	provider.value = state.aiProvider;
};

const refreshDay = () => {
	window.clearTimeout(dayTimer);
	const time = Date.now();
	now.value = time;
	const midnight = new Date(time).setHours(24, 0, 0, 0);
	dayTimer = window.setTimeout(refreshDay, midnight - time);
};

const refresh = async () => {
	if (!balanceModule || refreshing.value) return;
	refreshing.value = true;
	try {
		await balanceModule.refreshBalance(true);
	} finally {
		refreshing.value = false;
	}
};

const refreshIfVisible = () => {
	if (window.document.visibilityState === 'visible') {
		refreshDay();
		void balanceModule?.refreshBalance();
	}
};

const retryChat = () => {
	if (loadFailed.value) {
		void init();
	} else {
		void chatModule?.initChat();
	}
};

const navigateToAssistant = () => {
	if (!router.getCurrentFullPath().startsWith('/ai-chat')) {
		router.pushByPath('/ai-chat');
	}
};

const closeMobilePanel = () => {
	if (!isMobile.value || !shellPanel?.expanded.value) return;
	shellPanel?.toggle();
};

const onNewChat = () => {
	if (!chatModule) return;
	chatModule.newChat();
	navigateToAssistant();
	closeMobilePanel();
};

const onSelectSession = (session: SessionSummary) => {
	if (!chatModule) return;
	chatModule.selectSession(session.id);
	navigateToAssistant();
	closeMobilePanel();
};

const onRenameSession = (session: SessionSummary, title: string) => {
	chatModule?.renameSession(session.id, title);
};

const onTogglePin = (session: SessionSummary) => {
	chatModule?.setSessionPinned(session.id, session.pinned !== true);
};

const onOpenSettings = () => {
	closeMobilePanel();
	router.push('/settings/assistant');
};

const onDeleteSession = async (session: SessionSummary) => {
	if (!chatModule) return;
	const { canceled } = await os.confirm({
		type: 'warning',
		title: t('deleteSessionModalContentTitle'),
		text: t('deleteSessionWithFilesDescription'),
		okText: t('delete'),
		cancelText: t('cancel'),
	});
	if (canceled) return;
	const removed = await chatModule.removeSession(session.id);
	if (removed === false) {
		await os.alert({ type: 'error', text: t('sessionDeleteFailed') });
	}
};

async function init() {
	const userId = $i?.id;
	if (!userId || disposed) return;
	loadFailed.value = false;
	try {
		setStorageUserId(userId);
		const [b, c, f, s, g] = await Promise.all([
			import('@/ai-chat/services/balance.js'),
			import('@/ai-chat/services/chat/store.js'),
			import('@/ai-chat/utils/format.js'),
			import('@/ai-chat/services/settings.js'),
			import('@/ai-chat/services/chat/sessionGroups.js'),
		]);
		if (disposed) return;
		balanceModule = b;
		chatModule = c;
		formatFns.value = {
			formatBalance: b.formatBalance,
			formatBalanceMeta: b.formatBalanceMeta,
		};
		formatDateFn.value = f.formatDate;
		groupSessionsFn.value = g.groupSessions;
		applyBalance(b.useBalance.getState());
		applyChat(c.useChatStore.getState());
		applySettings(s.useSettings.getState());
		unsubscribeBalance = b.useBalance.subscribe(applyBalance);
		unsubscribeChat = c.useChatStore.subscribe(applyChat);
		unsubscribeSettings = s.useSettings.subscribe(applySettings);
		balanceReady.value = true;
		void b.refreshBalance();
		void c.initChat();
		refreshDay();
		timer = window.setInterval(refreshIfVisible, REFRESH_INTERVAL);
		window.addEventListener('focus', refreshIfVisible);
		window.document.addEventListener('visibilitychange', refreshIfVisible);
	} catch {
		if (!disposed) loadFailed.value = true;
	}
}

onMounted(() => {
	void init();
});

onBeforeUnmount(() => {
	disposed = true;
	unsubscribeBalance?.();
	unsubscribeChat?.();
	unsubscribeSettings?.();
	window.clearInterval(timer);
	window.clearTimeout(dayTimer);
	window.removeEventListener('focus', refreshIfVisible);
	window.document.removeEventListener('visibilitychange', refreshIfVisible);
});
</script>

<style lang="scss" module>
.root {
	display: flex;
	flex: 1;
	flex-direction: column;
	gap: 12px;
	min-height: 0;
}

.balanceCard {
	display: flex;
	flex-direction: column;
	gap: 4px;
	padding: 14px 16px;
	border-radius: var(--MI-radius);
	background: var(--MI_THEME-panel);
	box-shadow: 0 0 0 0.5px var(--MI_THEME-divider);
}

.balanceHead {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 8px;
}

.balanceTitle {
	display: inline-flex;
	align-items: center;
	gap: 6px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 68%, transparent);
	font-size: 0.85em;
}

.balanceValue {
	color: var(--MI_THEME-fg);
	font-size: 1.5em;
	font-weight: 700;
	font-variant-numeric: tabular-nums;
	line-height: 1.3;
}

.balanceMeta {
	color: color-mix(in srgb, var(--MI_THEME-fg) 55%, transparent);
	font-size: 0.78em;
	line-height: 1.4;
	overflow-wrap: anywhere;
}

.iconButton {
	display: flex;
	align-items: center;
	justify-content: center;
	width: 28px;
	height: 28px;
	padding: 0;
	border: none;
	border-radius: 8px;
	background: transparent;
	color: color-mix(in srgb, var(--MI_THEME-fg) 60%, transparent);
	font: inherit;
	cursor: pointer;

	&:hover:not(:disabled) {
		background: var(--MI_THEME-panelHighlight);
		color: var(--MI_THEME-fg);
	}

	&:disabled {
		opacity: 0.4;
		cursor: default;
	}
}

.newChat {
	display: flex;
	align-items: center;
	justify-content: center;
	gap: 6px;
	width: 100%;
	box-sizing: border-box;
	padding: 8px;
	border: none;
	border-radius: var(--MI-radiusControl);
	background: transparent;
	box-shadow: 0 0 0 0.5px var(--MI_THEME-divider);
	color: color-mix(in srgb, var(--MI_THEME-fg) 70%, transparent);
	font: inherit;
	font-size: 0.9em;
	cursor: pointer;
	transition: background 0.15s ease, color 0.15s ease;

	&:hover:not(:disabled) {
		background: var(--MI_THEME-panelHighlight);
		color: var(--MI_THEME-fg);
	}

	&:disabled {
		opacity: 0.4;
		cursor: default;
	}
}

.listWrap {
	display: flex;
	flex: 1;
	flex-direction: column;
	min-height: 0;
}

.list {
	display: flex;
	flex: 1;
	flex-direction: column;
	gap: 2px;
	min-height: 0;
	overflow-y: auto;
	overscroll-behavior: contain;
	scrollbar-width: thin;
	scrollbar-color: var(--MI_THEME-scrollbarHandle) transparent;
}

.group {
	& + & {
		margin-top: 10px;
	}
}

.groupHeader {
	padding: 2px 6px 4px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 55%, transparent);
	font-size: 0.8em;
	line-height: 18px;
	font-weight: 500;
	user-select: none;
}

.message {
	display: flex;
	flex-direction: column;
	align-items: center;
	gap: 8px;
	padding: 18px 12px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 55%, transparent);
	font-size: 0.85em;
	text-align: center;
}

.retry {
	padding: 4px 12px;
	border: none;
	border-radius: 8px;
	background: var(--MI_THEME-buttonBg);
	color: var(--MI_THEME-fg);
	font: inherit;
	cursor: pointer;

	&:hover {
		background: var(--MI_THEME-buttonHoverBg);
	}
}

.footer {
	display: flex;
	flex-shrink: 0;
	align-items: center;
	justify-content: space-between;
	gap: 8px;
	padding: 2px 2px 0 6px;
	color: var(--MI_THEME-navFg);
	font-size: 12px;
	line-height: 18px;
	user-select: none;
}

.footerBrand {
	display: flex;
	align-items: center;
	gap: 6px;
	min-width: 0;
	opacity: 0.72;
}

.footerIcon {
	flex-shrink: 0;
	width: 14px;
	height: 14px;
}

.footerButton {
	display: inline-flex;
	flex-shrink: 0;
	align-items: center;
	justify-content: center;
	width: 28px;
	height: 28px;
	padding: 0;
	border: none;
	border-radius: 8px;
	background: transparent;
	color: inherit;
	cursor: pointer;
	opacity: 0.72;

	i {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		width: 16px;
		height: 16px;
		font-size: 16px;
		line-height: 1;

		&::before {
			font-size: 16px;
		}
	}

	&:hover {
		background: color-mix(in srgb, var(--MI_THEME-fg) 5%, transparent);
		opacity: 1;
	}

	&:focus-visible {
		outline: 2px solid var(--MI_THEME-focus);
		outline-offset: -2px;
	}
}
</style>
