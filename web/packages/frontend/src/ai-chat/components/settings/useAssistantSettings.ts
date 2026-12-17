/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { hasCredential } from '../../services/credential.js';
import { useRouter } from '@/router.js';

export function useAssistantSettings() {
	const router = useRouter();
	const openSettings = () => router.push('/settings/assistant');
	const ensureApiKey = () => {
		if (hasCredential()) return true;
		openSettings();
		return false;
	};
	return { openSettings, ensureApiKey };
}
