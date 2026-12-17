/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { useSettings } from './settings.js';

export type Credential = { token: string };

export const getCredential = (): Credential | null => {
	const token = useSettings.getState().apiKey;
	return token ? { token } : null;
};

export const hasCredential = () => getCredential() !== null;
