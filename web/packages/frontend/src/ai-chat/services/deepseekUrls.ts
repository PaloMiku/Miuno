/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { getSourceConfig } from './aiSource.js';
import { useSettings } from './settings.js';
import type { AISource } from './aiSource.js';

const platformOrigin = (source: AISource) =>
	getSourceConfig(source).platformOrigin;

/** DeepSeek 开放平台的常用页面；充值页与错误提示里的链接保持一致。 */
export const topUpUrl = (source: AISource = useSettings.getState().aiSource) =>
	`${platformOrigin(source)}/top_up`;
export const usageUrl = (source: AISource = useSettings.getState().aiSource) =>
	`${platformOrigin(source)}/usage`;
export const apiKeysUrl = (source: AISource = useSettings.getState().aiSource) =>
	`${platformOrigin(source)}/api_keys`;
