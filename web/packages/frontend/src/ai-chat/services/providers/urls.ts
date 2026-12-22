/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import {
	topUpUrl as deepseekTopUpUrl,
	usageUrl as deepseekUsageUrl,
} from './deepseek/urls.js';
import { topUpUrl as openrouterTopUpUrl, usageUrl as openrouterUsageUrl } from './openrouter/urls.js';
import type { AISource } from './deepseek/source.js';
import type { ProviderId } from './types.js';

export const getTopUpUrl = (provider: ProviderId, source: AISource): string =>
	provider === 'openrouter' ? openrouterTopUpUrl() : deepseekTopUpUrl(source);

export const getUsageUrl = (provider: ProviderId, source: AISource): string =>
	provider === 'openrouter' ? openrouterUsageUrl() : deepseekUsageUrl(source);
