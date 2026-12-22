/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { ApiError } from '../errors.js';
import { apiOrigin } from './client.js';
import type { Balance } from '../types.js';

const number = (value: unknown) => {
	const parsed = typeof value === 'number' ? value : Number(value);
	return Number.isFinite(parsed) ? parsed : 0;
};

const pickWallet = <T extends { currency?: string }>(wallets: T[]): T | undefined =>
	wallets.find((wallet) => wallet.currency === 'CNY') ??
  wallets.find((wallet) => wallet.currency === 'USD') ??
  wallets[0];

/** 读取 DeepSeek 账户余额；API Key 无效时抛出 401 ApiError。 */
export const fetchBalance = async (token: string): Promise<Balance> => {
	let response: Response;
	try {
		response = await window.fetch(`${apiOrigin()}/user/balance`, {
			credentials: 'omit',
			redirect: 'error',
			headers: { Authorization: `Bearer ${token}` },
			signal: AbortSignal.timeout(10_000),
		});
	} catch (error) {
		throw new ApiError('network', error instanceof Error ? error.message : String(error));
	}
	if (response.status === 401) {
		throw new ApiError('http', 'unauthorized', 401);
	}
	if (!response.ok) {
		throw new ApiError('http', `balance request failed (${response.status})`, response.status);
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
