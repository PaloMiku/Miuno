/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { ApiError } from '../errors.js';
import { request } from '../http.js';
import type { Balance } from '../types.js';

export const OPENROUTER_API_ORIGIN = 'https://openrouter.ai/api/v1';

type CreditsData = {
	total_credits?: unknown
	total_usage?: unknown
};

const isRecord = (value: unknown): value is Record<string, unknown> =>
	typeof value === 'object' && value !== null;

const finiteNumber = (value: unknown): number | null =>
	typeof value === 'number' && Number.isFinite(value) ? value : null;

export const fetchBalance = async (token: string): Promise<Balance> => {
	const response = await request(`${OPENROUTER_API_ORIGIN}/credits`, {
		method: 'GET',
		headers: { Authorization: `Bearer ${token}` },
	});
	const payload: unknown = await response.json();
	const data: CreditsData | null =
		isRecord(payload) && isRecord(payload.data) ? (payload.data as CreditsData) : null;
	const totalCredits = finiteNumber(data?.total_credits);
	const totalUsage = finiteNumber(data?.total_usage);
	if (totalCredits === null || totalUsage === null) {
		throw new ApiError('protocol', 'Unexpected OpenRouter credits response');
	}
	const total = totalCredits - totalUsage;
	return {
		currency: 'USD',
		total,
		toppedUp: totalCredits,
		granted: 0,
		available: total > 0,
		used: totalUsage,
	};
};
