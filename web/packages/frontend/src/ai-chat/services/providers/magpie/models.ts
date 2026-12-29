/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type { ModelsDevModel } from '../modelsDev.js';

export const DEFAULT_MAGPIE_BASE_URL = 'http://127.0.0.1:3425/v1';
const MAGPIE_CACHE_KEY_SEPARATOR = '\n';

export type MagpieModel = ModelsDevModel & {
	magpie?: {
		provider?: string
		providerLabel?: string
	};
};

export const normalizeMagpieBaseUrl = (value: string | null | undefined): string => {
	const trimmed = value?.trim() ?? '';
	if (!trimmed) {
		return DEFAULT_MAGPIE_BASE_URL;
	}
	try {
		const url = new URL(trimmed);
		if (url.pathname === '/' || url.pathname === '') {
			url.pathname = '/v1';
		}
		return url.toString().replace(/\/+$/, '');
	} catch {
		return trimmed.replace(/\/+$/, '');
	}
};

const LOCAL_MAGPIE_BASE_URLS = new Set([
	'http://127.0.0.1:3425/v1',
	'http://localhost:3425/v1',
	'http://[::1]:3425/v1',
]);

/**
 * 本地默认网关的浏览器直连会被 Magpie 的 CORS 策略拦截，
 * 此时改走 Miuno 服务端的同源代理。
 */
export const magpieProxyBaseUrl = (value: string | null | undefined): string | null => {
	const normalized = normalizeMagpieBaseUrl(value);
	return LOCAL_MAGPIE_BASE_URLS.has(normalized) ? '/ai-chat/magpie/v1' : null;
};

const isRecord = (value: unknown): value is Record<string, unknown> =>
	typeof value === 'object' && value !== null && !Array.isArray(value);

const parseModalities = (value: unknown): string[] => {
	if (!isRecord(value) || !Array.isArray(value.input)) {
		return [];
	}
	return value.input.filter((item): item is string => typeof item === 'string');
};

const parseModel = (raw: unknown): MagpieModel | null => {
	if (!isRecord(raw) || typeof raw.id !== 'string' || !raw.id.trim()) {
		return null;
	}
	const id = raw.id.trim();
	const context =
		typeof raw.context_length === 'number'
			? raw.context_length
			: typeof raw.context_window === 'number'
				? raw.context_window
				: typeof raw.max_input_tokens === 'number'
					? raw.max_input_tokens
					: undefined;
	const output =
		typeof raw.max_output_tokens === 'number' ? raw.max_output_tokens : undefined;
	const supportedParameters = Array.isArray(raw.supported_parameters)
		? raw.supported_parameters.filter((item): item is string => typeof item === 'string')
		: [];
	const name =
		typeof raw.name === 'string' && raw.name.trim()
			? raw.name.trim()
			: typeof raw.display_name === 'string' && raw.display_name.trim()
				? raw.display_name.trim()
				: id;
	const ownedBy = typeof raw.owned_by === 'string' ? raw.owned_by.trim() : '';
	const magpieLabel = typeof raw.magpie_label === 'string' ? raw.magpie_label.trim() : '';
	const providerLabel = magpieLabel.startsWith(`${name} · `)
		? magpieLabel.slice(name.length + 3).trim()
		: '';
	const magpie =
		ownedBy || providerLabel
			? {
				...(ownedBy ? { provider: ownedBy } : {}),
				...(providerLabel ? { providerLabel } : {}),
			}
			: undefined;
	return {
		id,
		name,
		description: typeof raw.description === 'string' ? raw.description : undefined,
		reasoning: raw.reasoning === true,
		tool_call:
			raw.tool_call === true || supportedParameters.includes('tools'),
		modalities: { input: parseModalities(raw.modalities), output: [] },
		limit: {
			...(context !== undefined ? { context } : {}),
			...(output !== undefined ? { output } : {}),
		},
		...(typeof raw.status === 'string' ? { status: raw.status } : {}),
		...(magpie ? { magpie } : {}),
	};
};

let cache: { key: string; models: MagpieModel[] } | null = null;

/** 读取 Magpie 网关的模型目录；默认缓存，传入 force 可强制刷新。 */
export const fetchMagpieModels = async (
	baseUrl: string | null | undefined,
	apiKey: string | null | undefined,
	force = false,
): Promise<MagpieModel[]> => {
	const normalizedBaseUrl = normalizeMagpieBaseUrl(baseUrl);
	const cacheKey = [normalizedBaseUrl, apiKey?.trim() ?? ''].join(MAGPIE_CACHE_KEY_SEPARATOR);
	if (!force && cache?.key === cacheKey) {
		return cache.models;
	}
	const headers: Record<string, string> = { Accept: 'application/json' };
	if (apiKey?.trim()) {
		headers.Authorization = `Bearer ${apiKey.trim()}`;
	}
	const fetchModels = (url: string) => window.fetch(url, { headers });
	let response: Response;
	try {
		response = await fetchModels(`${normalizedBaseUrl}/models`);
	} catch (error) {
		const proxyBaseUrl = magpieProxyBaseUrl(normalizedBaseUrl);
		if (!proxyBaseUrl) throw error;
		response = await fetchModels(`${proxyBaseUrl}/models`);
	}
	if (!response.ok) {
		throw new Error(`Magpie models request failed: ${response.status}`);
	}
	const data = (await response.json()) as unknown;
	if (!isRecord(data) || !Array.isArray(data.data)) {
		throw new Error('Magpie models response is invalid');
	}
	const models = data.data
		.map(parseModel)
		.filter((model): model is MagpieModel => model !== null);
	cache = { key: cacheKey, models };
	return models;
};
