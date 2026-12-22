/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { ApiError } from '../errors.js';
import { request } from '../http.js';
import { OPENROUTER_API_ORIGIN } from './balance.js';

export type OpenRouterEndpoint = {
	tag: string;
	name: string;
	pricing: { input: number; output: number } | null;
};

const cache = new Map<string, Promise<OpenRouterEndpoint[]>>();

const parsePerMillion = (value: unknown): number | null => {
	if (typeof value !== 'string' && typeof value !== 'number') {
		return null;
	}
	const parsed = typeof value === 'number' ? value : Number(value);
	if (!Number.isFinite(parsed) || parsed < 0) {
		return null;
	}
	return parsed * 1_000_000;
};

const parseEndpoints = (payload: unknown): OpenRouterEndpoint[] => {
	if (typeof payload !== 'object' || payload === null) {
		throw new ApiError('protocol', 'OpenRouter endpoints response is malformed');
	}
	const data = (payload as { data?: unknown }).data;
	if (typeof data !== 'object' || data === null) {
		throw new ApiError('protocol', 'OpenRouter endpoints response is missing data');
	}
	const raw = (data as { endpoints?: unknown }).endpoints;
	if (!Array.isArray(raw)) {
		throw new ApiError('protocol', 'OpenRouter endpoints response is missing endpoints');
	}

	// 同一 tag 可能对应多个量化/服务等级，按价格保留最便宜的一条。
	const chosen = new Map<string, { endpoint: OpenRouterEndpoint; rank: number }>();
	for (const item of raw) {
		if (typeof item !== 'object' || item === null) {
			continue;
		}
		const entry = item as {
			tag?: unknown;
			provider_name?: unknown;
			pricing?: { prompt?: unknown; completion?: unknown } | null;
		};
		if (typeof entry.tag !== 'string' || !entry.tag.trim()) {
			continue;
		}
		const tag = entry.tag.trim();
		const input = parsePerMillion(entry.pricing?.prompt);
		const output = parsePerMillion(entry.pricing?.completion);
		const pricing = input !== null && output !== null ? { input, output } : null;
		const rank = pricing ? pricing.input + pricing.output : Number.POSITIVE_INFINITY;
		const previous = chosen.get(tag);
		if (previous && previous.rank <= rank) {
			continue;
		}
		const name =
			typeof entry.provider_name === 'string' && entry.provider_name.trim()
				? entry.provider_name.trim()
				: tag;
		chosen.set(tag, { endpoint: { tag, name, pricing }, rank });
	}
	return [...chosen.values()].map((item) => item.endpoint);
};

const fetchEndpoints = async (model: string, signal?: AbortSignal): Promise<OpenRouterEndpoint[]> => {
	const path = model.split('/').map(encodeURIComponent).join('/');
	const response = await request(`${OPENROUTER_API_ORIGIN}/models/${path}/endpoints`, {
		method: 'GET',
		headers: { Accept: 'application/json' },
		signal,
	});
	return parseEndpoints(await response.json());
};

export const loadOpenRouterEndpoints = (
	model: string,
	signal?: AbortSignal,
): Promise<OpenRouterEndpoint[]> => {
	const key = model.trim();
	if (!key) {
		return Promise.resolve([]);
	}
	let task = cache.get(key);
	if (!task) {
		task = fetchEndpoints(key, signal);
		cache.set(key, task);
		void task.catch(() => {
			if (cache.get(key) === task) {
				cache.delete(key);
			}
		});
	}
	return task;
};
