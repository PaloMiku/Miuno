/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { streamMessage, verifyApiKey } from './client.js';
import { fetchBalance } from './balance.js';
import type { AIProvider } from '../index.js';

export const openrouterProvider: AIProvider = {
	id: 'openrouter',
	verifyApiKey,
	streamMessage,
	fetchBalance,
	buildServerTools: () => [],
};
