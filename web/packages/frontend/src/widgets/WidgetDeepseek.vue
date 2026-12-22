<!--
SPDX-FileCopyrightText: Miuno
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
<MkContainer :showHeader="widgetProps.showHeader" :naked="widgetProps.transparent" data-testid="mkw-deepseek" class="mkw-deepseek">
	<template #icon><i class="ti ti-wallet"></i></template>
	<template #header>{{ i18n.ts._widgets.deepseek }}</template>
	<template #func="{ buttonStyleClass }">
		<button
			class="_button"
			:class="buttonStyleClass"
			:disabled="!ready || refreshing || status === 'loading'"
			:aria-label="t('accountRefresh')"
			:title="t('accountRefresh')"
			@click="refresh"
		>
			<i class="ti ti-refresh"></i>
		</button>
	</template>

	<div :class="$style.root">
		<div :class="$style.balanceRow">
			<span :class="$style.label">{{ t('accountBalanceTitle') }}</span>
			<span :class="$style.value">{{ balanceText }}</span>
		</div>
		<div :class="$style.meta">{{ balanceMeta }}</div>
		<div v-if="provider === 'deepseek'" :class="$style.periodRow" :title="t('billingRule')">
			<span :class="$style.label">{{ t('billingPeriodLabel') }}</span>
			<span :class="[$style.badge, period === 'peak' ? $style.peak : $style.offpeak]">
				<i :class="period === 'peak' ? 'ti ti-sun' : 'ti ti-moon'"></i>
				{{ t(period === 'peak' ? 'billingPeakValue' : 'billingOffPeakValue') }}
			</span>
		</div>
	</div>
</MkContainer>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useWidgetPropsManager } from './widget.js';
import type { WidgetComponentEmits, WidgetComponentExpose, WidgetComponentProps } from './widget.js';
import type { FormWithDefault, GetFormResultType } from '@/utility/form.js';
import type { Balance } from '@/ai-chat/services/providers/types.js';
import { useBillingPeriod } from '@/ai-chat/services/providers/deepseek/pricing.js';
import { setStorageUserId } from '@/ai-chat/services/storage.js';
import { useTranslate } from '@/ai-chat/i18n/index.js';
import { $i } from '@/i.js';
import { i18n } from '@/i18n.js';
import MkContainer from '@/components/MkContainer.vue';

const name = 'deepseek';

const widgetPropsDef = {
	showHeader: {
		type: 'boolean',
		label: i18n.ts._widgetOptions.showHeader,
		default: true,
	},
	transparent: {
		type: 'boolean',
		label: i18n.ts._widgetOptions.transparent,
		default: false,
	},
} satisfies FormWithDefault;

type WidgetProps = GetFormResultType<typeof widgetPropsDef>;
type BalanceStatus = 'idle' | 'loading' | 'ready' | 'error';
type BalanceError = 'unauthorized' | 'network' | null;
type BalanceModule = typeof import('@/ai-chat/services/balance.js');

const props = defineProps<WidgetComponentProps<WidgetProps>>();
const emit = defineEmits<WidgetComponentEmits<WidgetProps>>();

const { widgetProps, configure } = useWidgetPropsManager(name,
	widgetPropsDef,
	props,
	emit,
);

const t = useTranslate();
const period = useBillingPeriod();
const provider = ref<'deepseek' | 'openrouter'>('deepseek');
const status = ref<BalanceStatus>('loading');
const balance = ref<Balance | null>(null);
const error = ref<BalanceError>(null);
const ready = ref(false);
const refreshing = ref(false);
const formatFns = ref<Pick<BalanceModule, 'formatBalance' | 'formatBalanceMeta'> | null>(null);

const balanceText = computed(() =>
	balance.value && formatFns.value ? formatFns.value.formatBalance(balance.value) : '--',
);

const balanceMeta = computed(() => {
	if (balance.value && formatFns.value) {
		return formatFns.value.formatBalanceMeta(balance.value);
	}
	if (status.value === 'error') {
		return t(error.value === 'unauthorized' ? 'balanceUnauthorized' : 'balanceError');
	}
	if (status.value === 'loading') {
		return t('balanceLoading');
	}
	return t('balanceEmpty');
});

let disposed = false;
let unsubscribe: (() => void) | null = null;
let unsubscribeSettings: (() => void) | null = null;
let refreshBalance: ((force?: boolean) => Promise<void>) | null = null;
let timer: number | undefined;

const REFRESH_INTERVAL = 60_000;

const applyState = (state: { status: BalanceStatus; balance: Balance | null; error: BalanceError }) => {
	status.value = state.status;
	balance.value = state.balance;
	error.value = state.error;
};

const applySettings = (settings: { aiProvider: 'deepseek' | 'openrouter' }) => {
	provider.value = settings.aiProvider;
};

const refresh = async () => {
	if (!refreshBalance || refreshing.value) return;
	refreshing.value = true;
	try {
		await refreshBalance(true);
	} finally {
		refreshing.value = false;
	}
};

const refreshIfIdle = () => {
	if (window.document.visibilityState === 'visible') {
		void refreshBalance?.();
	}
};

onMounted(() => {
	// 小工具可能出现在助手页之外，先按当前账号初始化存储命名空间再加载余额模块。
	const userId = $i?.id;
	if (!userId) {
		status.value = 'idle';
		return;
	}
	setStorageUserId(userId);
	void (async () => {
		try {
			const [module, settings] = await Promise.all([
				import('@/ai-chat/services/balance.js'),
				import('@/ai-chat/services/settings.js'),
			]);
			if (disposed) return;
			formatFns.value = {
				formatBalance: module.formatBalance,
				formatBalanceMeta: module.formatBalanceMeta,
			};
			refreshBalance = module.refreshBalance;
			const store = module.useBalance;
			applyState(store.getState());
			unsubscribe = store.subscribe((state) => applyState(state));
			applySettings(settings.useSettings.getState());
			unsubscribeSettings = settings.useSettings.subscribe((state) => {
				provider.value = state.aiProvider;
			});
			ready.value = true;
			void refreshBalance();
			timer = window.setInterval(refreshIfIdle, REFRESH_INTERVAL);
			window.addEventListener('focus', refreshIfIdle);
			window.document.addEventListener('visibilitychange', refreshIfIdle);
		} catch {
			if (disposed) return;
			status.value = 'error';
			error.value = 'network';
		}
	})();
});

onBeforeUnmount(() => {
	disposed = true;
	unsubscribe?.();
	unsubscribeSettings?.();
	window.clearInterval(timer);
	window.removeEventListener('focus', refreshIfIdle);
	window.document.removeEventListener('visibilitychange', refreshIfIdle);
});

defineExpose<WidgetComponentExpose>({
	name,
	configure,
	id: props.widget ? props.widget.id : null,
});
</script>

<style lang="scss" module>
.root {
	display: flex;
	flex-direction: column;
	gap: 8px;
	padding: 12px 16px 14px;
}

.balanceRow {
	display: flex;
	align-items: baseline;
	justify-content: space-between;
	gap: 8px;
}

.label {
	color: color-mix(in srgb, var(--MI_THEME-fg) 65%, transparent);
	font-size: 0.85em;
	min-width: 0;
}

.value {
	color: var(--MI_THEME-fg);
	font-size: 1.35em;
	font-weight: 700;
	font-variant-numeric: tabular-nums;
	white-space: nowrap;
}

.meta {
	color: color-mix(in srgb, var(--MI_THEME-fg) 55%, transparent);
	font-size: 0.78em;
	line-height: 1.4;
	overflow-wrap: anywhere;
}

.periodRow {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 8px;
	padding-top: 8px;
	border-top: solid 0.5px var(--MI_THEME-divider);
}

.badge {
	display: inline-flex;
	align-items: center;
	gap: 4px;
	flex-shrink: 0;
	padding: 2px 8px;
	border-radius: 999px;
	font-size: 0.8em;
	font-weight: 600;
	white-space: nowrap;
}

.peak {
	color: var(--MI_THEME-warn);
	background: color-mix(in srgb, var(--MI_THEME-warn) 14%, transparent);
}

.offpeak {
	color: var(--MI_THEME-success);
	background: color-mix(in srgb, var(--MI_THEME-success) 14%, transparent);
}
</style>
