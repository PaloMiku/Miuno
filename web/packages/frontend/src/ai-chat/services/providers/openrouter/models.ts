/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type { ChatModel } from '../types.js';

// OpenRouter 的模型 ID 为 provider/model 格式，用户也可在设置中填写自定义模型 ID。
export const MODELS = [
	{ value: 'openai/gpt-4o-mini', short: '4o mini', name: 'GPT-4o mini', version: 'OpenAI' },
	{ value: 'openai/gpt-4o', short: '4o', name: 'GPT-4o', version: 'OpenAI' },
	{ value: 'anthropic/claude-3.5-sonnet', short: 'Sonnet', name: 'Claude 3.5 Sonnet', version: 'Anthropic' },
	{ value: 'google/gemini-2.0-flash-001', short: 'Gemini', name: 'Gemini 2.0 Flash', version: 'Google' },
	{ value: 'deepseek/deepseek-chat', short: 'DeepSeek', name: 'DeepSeek Chat', version: 'DeepSeek' },
	{ value: 'meta-llama/llama-3.3-70b-instruct', short: 'Llama', name: 'Llama 3.3 70B', version: 'Meta' },
] as const satisfies readonly { value: ChatModel; short: string; name: string; version: string }[];

const CHINA_BILLING_RESTRICTED_PROVIDERS = new Set(['openai', 'anthropic', 'google']);

/** OpenRouter 对中国账单地区限制 OpenAI、Anthropic、Google 的模型（含 ~ 最新别名）。 */
export const isOpenRouterChinaBillingRestrictedModel = (model: ChatModel): boolean => {
	const provider = model.trim().replace(/^~/, '').split('/')[0]?.toLowerCase();
	return provider !== undefined && CHINA_BILLING_RESTRICTED_PROVIDERS.has(provider);
};
