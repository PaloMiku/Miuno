/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { MODELS as DEEPSEEK_MODELS } from './deepseek/models.js';
import { MODELS as OPENROUTER_MODELS } from './openrouter/models.js';
import type { ChatModel, ProviderId } from './types.js';

export type ProviderModel = {
	value: ChatModel
	short: string
	name: string
	version: string
};

export const PROVIDER_IDS = ['deepseek', 'openrouter'] as const satisfies readonly ProviderId[];

export const MODELS_BY_PROVIDER: Record<ProviderId, readonly ProviderModel[]> = {
	deepseek: DEEPSEEK_MODELS,
	openrouter: OPENROUTER_MODELS,
};

export const DEFAULT_MODELS: Record<ProviderId, ChatModel> = {
	deepseek: 'deepseek-flash',
	openrouter: 'openai/gpt-4o-mini',
};

export const isProviderId = (value: unknown): value is ProviderId =>
	typeof value === 'string' && (PROVIDER_IDS as readonly string[]).includes(value);

export const getModelsForProvider = (provider: ProviderId): readonly ProviderModel[] =>
	MODELS_BY_PROVIDER[provider];

export const getDefaultModel = (provider: ProviderId): ChatModel => DEFAULT_MODELS[provider];

export const isModelForProvider = (provider: ProviderId, model: ChatModel): boolean =>
	MODELS_BY_PROVIDER[provider].some((item) => item.value === model);

export const getProviderModel = (provider: ProviderId, model: ChatModel): ProviderModel =>
	MODELS_BY_PROVIDER[provider].find((item) => item.value === model) ?? {
		value: model,
		short: model.split('/').at(-1) || model,
		name: model,
		version: '',
	};
