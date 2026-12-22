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
		<div :class="$style.sectionTitle">{{ t('recentChats') }}</div>
		<div :class="$style.list">
			<div v-if="loadFailed || chatError" :class="$style.message">
				<span>{{ t('sessionListLoadFailed') }}</span>
				<button type="button" :class="$style.retry" @click="retryChat">{{ t('retry') }}</button>
			</div>
			<div v-else-if="!chatReady" :class="$style.message">{{ t('sessionLoading') }}</div>
			<div v-else-if="sessions.length === 0" :class="$style.message">{{ t('noChats') }}</div>
			<template v-else>
				<div
					v-for="session in sessions"
					:key="session.id"
					:class="[$style.item, session.id === activeId && $style.itemActive]"
					@click="onSelectSession(session.id)"
				>
					<div :class="$style.itemMain">
						<input
							v-if="editingId === session.id"
							:class="$style.renameInput"
							:value="session.title || t('untitledChat')"
							autofocus
							@click.stop
							@focus="onRenameFocus"
							@blur="finishRename(session.id, ($event.target as HTMLInputElement).value)"
							@keydown="onRenameKeydown(session.id, $event)"
						>
						<span v-else :class="$style.itemTitle">
							<i v-if="session.pinned" class="ti ti-pin" :class="$style.pinIcon"></i>
							{{ session.title || t('untitledChat') }}
						</span>
						<button
							type="button"
							:class="$style.moreButton"
							:aria-label="t('more')"
							:title="t('more')"
							@click.stop="openMenu(session, $event)"
						>
							<i class="ti ti-dots"></i>
						</button>
					</div>
					<div :class="$style.itemMeta">
						<span v-if="runningIds.includes(session.id)" :class="$style.running" aria-hidden="true">
							<i></i><i></i><i></i>
						</span>
						<span v-if="formatDateFn" :class="$style.itemDate">{{ formatDateFn(session.updatedAt) }}</span>
					</div>
				</div>
			</template>
		</div>
	</div>
</div>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue';
import type { Balance } from '@/ai-chat/services/providers/types.js';
import type { SessionSummary } from '@/ai-chat/services/chat/types.js';
import { useTranslate } from '@/ai-chat/i18n/index.js';
import { setStorageUserId } from '@/ai-chat/services/storage.js';
import { useRouter } from '@/router.js';
import { $i } from '@/i.js';
import * as os from '@/os.js';

type BalanceModule = typeof import('@/ai-chat/services/balance.js');
type ChatModule = typeof import('@/ai-chat/services/chat/store.js');
type FormatModule = typeof import('@/ai-chat/utils/format.js');
type BalanceStatus = 'idle' | 'loading' | 'ready' | 'error';

const t = useTranslate();
const router = useRouter();

const balanceReady = ref(false);
const balanceStatus = ref<BalanceStatus>('loading');
const balance = ref<Balance | null>(null);
const balanceError = ref<'unauthorized' | 'network' | null>(null);
const refreshing = ref(false);
const formatFns = shallowRef<Pick<BalanceModule, 'formatBalance' | 'formatMoney'> | null>(null);

const chatReady = ref(false);
const chatError = ref(false);
const loadFailed = ref(false);
const sessions = ref<SessionSummary[]>([]);
const activeId = ref<string | null>(null);
const runningIds = ref<string[]>([]);
const editingId = ref<string | null>(null);
const formatDateFn = shallowRef<FormatModule['formatDate'] | null>(null);

const balanceText = computed(() =>
	balance.value && formatFns.value ? formatFns.value.formatBalance(balance.value) : '--',
);

const balanceMeta = computed(() => {
	if (balance.value && formatFns.value) {
		return t('balanceBreakdown', {
			toppedUp: formatFns.value.formatMoney(balance.value.currency, balance.value.toppedUp),
			granted: formatFns.value.formatMoney(balance.value.currency, balance.value.granted),
		});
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
let timer: number | undefined;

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

const onNewChat = () => {
	if (!chatModule) return;
	chatModule.newChat();
	navigateToAssistant();
};

const onSelectSession = (id: string) => {
	if (!chatModule || editingId.value === id) return;
	chatModule.selectSession(id);
	navigateToAssistant();
};

const onRenameFocus = (event: FocusEvent) => {
	(event.currentTarget as HTMLInputElement).select();
};

const finishRename = (id: string, value: string) => {
	if (editingId.value !== id) return;
	editingId.value = null;
	const title = value.trim();
	const session = sessions.value.find((item) => item.id === id);
	if (!chatModule || !title || title === (session?.title || t('untitledChat'))) return;
	chatModule.renameSession(id, title);
};

const onRenameKeydown = (id: string, event: KeyboardEvent) => {
	if (event.key === 'Enter' && !event.isComposing) {
		finishRename(id, (event.currentTarget as HTMLInputElement).value);
	} else if (event.key === 'Escape') {
		editingId.value = null;
	}
};

const deleteSession = async (session: SessionSummary) => {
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

const openMenu = (session: SessionSummary, event: MouseEvent) => {
	const anchor = event.currentTarget;
	if (!(anchor instanceof HTMLElement)) return;
	os.popupMenu([{
		text: t('sessionItemMenuRenameOption'),
		icon: 'ti ti-pencil',
		action: () => {
			editingId.value = session.id;
		},
	}, {
		text: t(session.pinned ? 'unpin' : 'pin'),
		icon: session.pinned ? 'ti ti-pinned-off' : 'ti ti-pin',
		action: () => {
			chatModule?.setSessionPinned(session.id, session.pinned !== true);
		},
	}, {
		type: 'divider',
	}, {
		text: t('delete'),
		icon: 'ti ti-trash',
		danger: true,
		action: () => {
			void deleteSession(session);
		},
	}], anchor);
};

async function init() {
	const userId = $i?.id;
	if (!userId || disposed) return;
	loadFailed.value = false;
	try {
		setStorageUserId(userId);
		const [b, c, f] = await Promise.all([
			import('@/ai-chat/services/balance.js'),
			import('@/ai-chat/services/chat/store.js'),
			import('@/ai-chat/utils/format.js'),
		]);
		if (disposed) return;
		balanceModule = b;
		chatModule = c;
		formatFns.value = {
			formatBalance: b.formatBalance,
			formatMoney: b.formatMoney,
		};
		formatDateFn.value = f.formatDate;
		applyBalance(b.useBalance.getState());
		applyChat(c.useChatStore.getState());
		unsubscribeBalance = b.useBalance.subscribe(applyBalance);
		unsubscribeChat = c.useChatStore.subscribe(applyChat);
		balanceReady.value = true;
		void b.refreshBalance();
		void c.initChat();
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
	window.clearInterval(timer);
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
	gap: 6px;
	min-height: 0;
}

.sectionTitle {
	padding: 0 4px;
	color: color-mix(in srgb, var(--MI_THEME-fg) 55%, transparent);
	font-size: 0.8em;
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

.item {
	display: flex;
	flex-direction: column;
	gap: 2px;
	width: 100%;
	box-sizing: border-box;
	padding: 8px 10px;
	border-radius: 8px;
	color: var(--MI_THEME-fg);
	cursor: pointer;

	&:hover {
		background: color-mix(in srgb, var(--MI_THEME-fg) 5%, transparent);
	}

	&:hover .moreButton,
	&.itemActive .moreButton {
		opacity: 1;
	}
}

.itemActive {
	background: var(--MI_THEME-panel);
	box-shadow: inset 0 0 0 0.5px var(--MI_THEME-divider), 0 1px 3px var(--MI_THEME-shadow);
}

.itemMain {
	display: flex;
	align-items: center;
	gap: 4px;
	min-width: 0;
}

.itemTitle {
	display: flex;
	align-items: center;
	gap: 4px;
	flex: 1;
	min-width: 0;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
	font-size: 0.92em;
	line-height: 1.4;
}

.pinIcon {
	flex-shrink: 0;
	font-size: 0.85em;
	opacity: 0.6;
}

.moreButton {
	display: flex;
	align-items: center;
	justify-content: center;
	flex-shrink: 0;
	width: 24px;
	height: 24px;
	padding: 0;
	border: none;
	border-radius: 6px;
	background: transparent;
	color: color-mix(in srgb, var(--MI_THEME-fg) 60%, transparent);
	font: inherit;
	cursor: pointer;
	opacity: 0;
	transition: opacity 0.15s ease, background 0.15s ease;

	&:hover {
		background: var(--MI_THEME-panelHighlight);
		color: var(--MI_THEME-fg);
	}
}

.renameInput {
	display: block;
	flex: 1;
	min-width: 0;
	height: 24px;
	padding: 0 6px;
	border: solid 0.5px var(--MI_THEME-accent);
	border-radius: 6px;
	background: var(--MI_THEME-panel);
	color: var(--MI_THEME-fg);
	font: inherit;
	font-size: 0.92em;
	outline: none;
}

.itemMeta {
	display: flex;
	align-items: center;
	gap: 6px;
	min-height: 12px;
}

.itemDate {
	color: color-mix(in srgb, var(--MI_THEME-fg) 45%, transparent);
	font-size: 0.75em;
	font-variant-numeric: tabular-nums;
}

.running {
	display: inline-flex;
	align-items: flex-end;
	gap: 2px;
	height: 10px;

	i {
		width: 2px;
		height: 4px;
		border-radius: 1px;
		background: var(--MI_THEME-accent);
		animation: runningBar 0.9s ease-in-out infinite;

		&:nth-child(2) {
			animation-delay: 0.15s;
		}

		&:nth-child(3) {
			animation-delay: 0.3s;
		}
	}
}

@keyframes runningBar {
	0%, 100% {
		height: 4px;
		opacity: 0.45;
	}

	50% {
		height: 10px;
		opacity: 1;
	}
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
</style>
