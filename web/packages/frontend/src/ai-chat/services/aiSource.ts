/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type { ChatModel } from './api/types.js';

/** DeepSeek 服务地区：国内版按人民币计价，国际版按美元计价 */
export type AISource = 'cn' | 'intl';

export type SourceConfig = {
	apiOrigin: string
	platformOrigin: string
	currency: 'CNY' | 'USD'
	/** 高峰价（元或美元 / 百万 tokens），谷时按 OFF_PEAK_MULTIPLIER 折算 */
	prices: Record<ChatModel, { input: number; output: number }>
};

/**
 * DeepSeek 国内版与国际版共用同一个 API 域名，
 * 区别在于开放平台计价币种与官方价目。
 */
export const AI_SOURCES: Record<AISource, SourceConfig> = {
	cn: {
		apiOrigin: 'https://api.deepseek.com',
		platformOrigin: 'https://platform.deepseek.com',
		currency: 'CNY',
		prices: {
			'deepseek-flash': { input: 2, output: 8 },
			'deepseek-v4-pro': { input: 9, output: 27 },
		},
	},
	intl: {
		apiOrigin: 'https://api.deepseek.com',
		platformOrigin: 'https://platform.deepseek.com',
		currency: 'USD',
		prices: {
			'deepseek-flash': { input: 0.3, output: 1.2 },
			'deepseek-v4-pro': { input: 1.32, output: 3.96 },
		},
	},
};

export const getSourceConfig = (source: AISource): SourceConfig => AI_SOURCES[source];
