/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { createStore } from './store.js';
import { apiOrigin } from './api/client.js';
import { getCredential } from './credential.js';

/** 自动刷新最短间隔；手动刷新不受限制。 */
const REFRESH_INTERVAL = 60_000;

export type Balance = {
	currency: 'CNY' | 'USD'
	/** 总余额 = 充值余额 + 赠金 */
	total: number
	/** 充值余额 */
	toppedUp: number
	/** 未过期赠金 */
	granted: number
	/** 服务端是否允许继续调用（余额不足时为 false） */
	available: boolean

};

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

const number = (value: unknown) => {
	const parsed = typeof value === 'number' ? value : Number(value);
	return Number.isFinite(parsed) ? parsed : 0;
};

const pickWallet = <T extends { currency?: string }>(wallets: T[]): T | undefined =>
	wallets.find((wallet) => wallet.currency === 'CNY') ??
  wallets.find((wallet) => wallet.currency === 'USD') ??
  wallets[0];

const fromApiKey = async (token: string): Promise<Balance> => {
	const response = await window.fetch(`${apiOrigin()}/user/balance`, {
		credentials: 'omit',
		redirect: 'error',
		headers: { Authorization: `Bearer ${token}` },
		signal: AbortSignal.timeout(10_000),
	});
	if (response.status === 401) {
		throw Object.assign(new Error('unauthorized'), { kind: 'unauthorized' as const });
	}
	if (!response.ok) {
		throw new Error(`balance request failed (${response.status})`);
	}
	const payload = (await response.json()) as {
		is_available?: boolean
		balance_infos?: {
			currency?: string
			total_balance?: string
			granted_balance?: string
			topped_up_balance?: string
		}[]
	};
	const wallet = pickWallet(payload.balance_infos ?? []);
	return {
		currency: wallet?.currency === 'USD' ? 'USD' : 'CNY',
		total: number(wallet?.total_balance),
		toppedUp: number(wallet?.topped_up_balance),
		granted: number(wallet?.granted_balance),
		available: payload.is_available !== false,
	};
};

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
	const token = credential.token;
	const seq = ++requestSeq;
	useBalance.setState({ status: 'loading', error: null });
	const task = (async () => {
		try {
			const balance = await fromApiKey(token);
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
				error: (error as { kind?: string }).kind === 'unauthorized' ? 'unauthorized' : 'network',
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
