/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { translate } from '../i18n/index.js';
import { createStore } from './store.js';
import { getProvider } from './providers/index.js';
import { ApiError } from './providers/errors.js';
import { getCredential } from './credential.js';
import type { Balance } from './providers/types.js';
import type { TranslationKey, TranslationParams } from '../i18n/index.js';

/** 自动刷新最短间隔；手动刷新不受限制。 */
const REFRESH_INTERVAL = 60_000;

type BalanceState = {
	status: 'idle' | 'loading' | 'ready' | 'error'
	balance: Balance | null
	fetchedAt: number
	error: 'unauthorized' | 'network' | null
};

export const useBalance = createStore<BalanceState>(() => ({
	status: 'idle',
	balance: null,
	fetchedAt: 0,
	error: null,
}));

let inflight: Promise<void> | null = null;
let requestSeq = 0;

/**
 * 拉取余额。没有凭据时回到 idle；默认 60 秒内复用上次结果，
 * 手动刷新和登录态变化可以传 force 跳过节流。
 */
export const refreshBalance = (force = false): Promise<void> => {
	if (inflight && !force) {
		return inflight;
	}
	const credential = getCredential();
	if (!credential) {
		requestSeq += 1;
		inflight = null;
		useBalance.setState({ status: 'idle', balance: null, fetchedAt: 0, error: null });
		return Promise.resolve();
	}
	const state = useBalance.getState();
	if (!force && state.balance && Date.now() - state.fetchedAt < REFRESH_INTERVAL) {
		return Promise.resolve();
	}
	const provider = getProvider();
	const fetchBalance = provider.fetchBalance;
	if (!fetchBalance) {
		requestSeq += 1;
		inflight = null;
		useBalance.setState({ status: 'idle', balance: null, fetchedAt: 0, error: null });
		return Promise.resolve();
	}
	const token = credential.token;
	const seq = ++requestSeq;
	useBalance.setState({ status: 'loading', error: null });
	const task = (async () => {
		try {
			const balance = await fetchBalance(token);
			// 请求期间切换了账号或 Key，丢弃旧结果
			if (seq !== requestSeq || getCredential()?.token !== token) {
				return;
			}
			useBalance.setState({ status: 'ready', balance, fetchedAt: Date.now(), error: null });
		} catch (error) {
			if (seq !== requestSeq || getCredential()?.token !== token) {
				return;
			}
			useBalance.setState({
				status: 'error',
				error: error instanceof ApiError && error.status === 401 ? 'unauthorized' : 'network',
			});
		} finally {
			if (seq === requestSeq) {
				inflight = null;
			}
		}
	})();
	inflight = task;
	return task;
};

export const formatMoney = (currency: Balance['currency'], value: number) =>
	`${currency === 'USD' ? '$' : '¥'}${value.toFixed(2)}`;

export const formatBalance = (balance: Balance) => formatMoney(balance.currency, balance.total);

/** 按提供商的余额结构生成明细文案：OpenRouter 显示额度与已用，其余显示充值余额与赠金。 */
export const formatBalanceMeta = (
	balance: Balance,
	t: (key: TranslationKey, params?: TranslationParams) => string = translate,
) =>
	balance.used !== undefined
		? t('balanceOpenRouterBreakdown', {
			toppedUp: formatMoney(balance.currency, balance.toppedUp),
			used: formatMoney(balance.currency, balance.used),
		})
		: t('balanceBreakdown', {
			toppedUp: formatMoney(balance.currency, balance.toppedUp),
			granted: formatMoney(balance.currency, balance.granted),
		});
