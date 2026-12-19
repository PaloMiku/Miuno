/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { computed, ref } from 'vue';
import { ApiError, verifyApiKey } from '../../services/api/client.js';
import { classifyApiError } from '../../services/api/errors.js';
import { setApiKey } from '../../services/settings.js';
import { useTranslate } from '../../i18n/index.js';

/** 输入 API Key 后先用 GET /models 校验，通过才保存 */
export const useApiKeyForm = (onSaved?: () => void) => {
	const t = useTranslate();
	const value = ref('');
	const verifying = ref(false);
	const failure = ref<{ cause: unknown } | null>(null);
	const error = computed(() => {
		if (failure.value === null) {
			return null;
		}
		const cause = failure.value.cause;
		return classifyApiError(cause) === 'unauthorized'
			? t('apiKeyInvalid')
			: classifyApiError(cause) === 'network'
				? t('commonNetworkErrorToast')
				: t('apiKeyVerificationFailed', {
					message:
              cause instanceof ApiError && cause.localMessage
              	? t(cause.localMessage.key, cause.localMessage.params)
              	: cause instanceof Error
              		? cause.message
              		: String(cause),
				});
	});

	const submit = async () => {
		const apiKey = value.value.trim();
		if (!apiKey || verifying.value) {
			return;
		}
		verifying.value = true;
		failure.value = null;
		try {
			await verifyApiKey(apiKey);
			setApiKey(apiKey);
			value.value = '';
			onSaved?.();
		} catch (e) {
			failure.value = { cause: e };
		} finally {
			verifying.value = false;
		}
	};

	const reset = () => {
		value.value = '';
		failure.value = null;
	};

	return { value, verifying, error, submit, reset };
};
