/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { ref } from 'vue';
import { useSettings } from '../../services/settings.js';
import { useApiKeyForm } from './useApiKeyForm.js';

export const useApiKeyEditor = () => {
	const apiKey = useSettings((state) => state.apiKey);
	const editing = ref(false);
	const form = useApiKeyForm(() => {
		editing.value = false;
	});
	return { apiKey, editing, form };
};

export type ApiKeyEditor = ReturnType<typeof useApiKeyEditor>;
