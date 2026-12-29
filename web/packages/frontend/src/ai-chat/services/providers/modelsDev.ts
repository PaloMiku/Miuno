/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { PROVIDER_IDS } from './catalog.js';
import type { ProviderId } from './types.js';

const MODELS_DEV_API = 'https://models.dev/api.json';

const PROVIDER_KEYS: Partial<Record<ProviderId, string>> = {
	deepseek: 'deepseek',
	openrouter: 'openrouter',
};

export type ModelsDevModel = {
	id: string
	name?: string
	description?: string
	family?: string
	attachment?: boolean
	reasoning?: boolean
	reasoning_options?: { type?: string; values?: string[] }[]
	tool_call?: boolean
	structured_output?: boolean
	modalities?: { input?: string[]; output?: string[] }
	open_weights?: boolean
	limit?: { context?: number; output?: number }
	cost?: { input?: number; output?: number; reasoning?: number; cache_read?: number; cache_write?: number }
	release_date?: string
	last_updated?: string
	knowledge?: string
	status?: string
};

export type ModelsDevCatalog = Partial<Record<ProviderId, Record<string, ModelsDevModel>>>;

const isRecord = (value: unknown): value is Record<string, unknown> =>
	typeof value === 'object' && value !== null && !Array.isArray(value);

const parseCatalog = (data: unknown): ModelsDevCatalog => {
	if (!isRecord(data)) {
		return {};
	}
	const catalog: ModelsDevCatalog = {};
	for (const provider of PROVIDER_IDS) {
		const providerKey = PROVIDER_KEYS[provider];
		if (!providerKey) {
			continue;
		}
		const providerData = data[providerKey];
		if (!isRecord(providerData) || !isRecord(providerData.models)) {
			continue;
		}
		const models: Record<string, ModelsDevModel> = {};
		for (const [fallbackId, raw] of Object.entries(providerData.models)) {
			if (!isRecord(raw)) {
				continue;
			}
			const id = typeof raw.id === 'string' ? raw.id : fallbackId;
			models[id] = { ...(raw as unknown as ModelsDevModel), id };
		}
		catalog[provider] = models;
	}
	return catalog;
};

let catalogPromise: Promise<ModelsDevCatalog> | null = null;

/** 拉取 models.dev 模型目录；同一会话内共享一次请求，失败后允许重试。 */
export const loadModelsDevCatalog = (): Promise<ModelsDevCatalog> => {
	if (!catalogPromise) {
		catalogPromise = window.fetch(MODELS_DEV_API)
			.then((response) => {
				if (!response.ok) {
					throw new Error(`models.dev request failed: ${response.status}`);
				}
				return response.json() as Promise<unknown>;
			})
			.then(parseCatalog)
			.catch((error: unknown) => {
				catalogPromise = null;
				throw error;
			});
	}
	return catalogPromise;
};
