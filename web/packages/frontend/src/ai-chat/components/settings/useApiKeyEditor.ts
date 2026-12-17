/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { computed, ref } from 'vue';
import { useSettings } from '../../services/settings.js';
import { useApiKeyForm } from './useApiKeyForm.js';

/** API Key 的编辑状态：输入框与移动端底部的「确定」按钮共用 */
export const useApiKeyEditor = () => {
	const apiKey = useSettings((state) => state.apiKey);
	const editing = ref(false);
	const form = useApiKeyForm(() => {
		editing.value = false;
	});
	const showInput = computed(() => !apiKey.value || editing.value);
	return { apiKey, editing, setEditing: (value: boolean) => (editing.value = value), form, showInput };
};

export type ApiKeyEditor = ReturnType<typeof useApiKeyEditor>;
