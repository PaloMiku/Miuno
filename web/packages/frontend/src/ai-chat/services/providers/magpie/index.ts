/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { streamMessage as streamMagpieMessage } from './client.js';
import { DEFAULT_MAGPIE_BASE_URL, fetchMagpieModels } from './models.js';
import { useSettings } from '../../settings.js';
import type { AIProvider } from '../index.js';

export const magpieProvider: AIProvider = {
	id: 'magpie',
	verifyApiKey: async (apiKey: string) => {
		await fetchMagpieModels(DEFAULT_MAGPIE_BASE_URL, apiKey, true);
	},
	streamMessage: (credential, body, signal) =>
		streamMagpieMessage(useSettings.getState().magpieBaseUrl, credential, body, signal),
	buildServerTools: () => [],
};
