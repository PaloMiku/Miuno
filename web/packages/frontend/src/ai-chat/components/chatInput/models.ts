/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type { ChatModel } from '../../services/api/types.js';

// 版本对应 https://api-docs.deepseek.com/zh-cn/quick_start/pricing/，请求仍使用 API 别名。
export const MODELS = [
	{ value: 'deepseek-flash', short: 'Flash', name: 'DeepSeek V4.1 Flash', version: '1214' },
	{ value: 'deepseek-v4-pro', short: 'Pro', name: 'DeepSeek V4 Pro', version: '0813' },
] as const satisfies readonly { value: ChatModel; short: string; name: string; version: string }[];
