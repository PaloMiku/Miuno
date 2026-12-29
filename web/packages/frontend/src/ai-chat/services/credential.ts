/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { getActiveApiKey, useSettings } from './settings.js';

export type Credential = { token: string };

export const getCredential = (): Credential | null => {
	const token = getActiveApiKey();
	if (useSettings.getState().aiProvider === 'magpie') {
		return { token: token ?? '' };
	}
	return token ? { token } : null;
};

export const hasCredential = () => getCredential() !== null;
