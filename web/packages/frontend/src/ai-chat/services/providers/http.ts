/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { ApiError } from './errors.js';
import type { ApiErrorBody } from './types.js';

const isErrorBody = (value: unknown): value is ApiErrorBody =>
	typeof value === 'object' &&
  value !== null &&
  'error' in value &&
  typeof (value as ApiErrorBody).error?.message === 'string';

export const readErrorResponse = async (
	response: Response,
	kind: 'http' | 'protocol' = 'http',
	fallback = response.statusText,
): Promise<ApiError> => {
	const text = await response.text().catch(() => '');
	let message = text || fallback;
	try {
		const body: unknown = JSON.parse(text);
		if (isErrorBody(body)) {
			message = body.error.message;
		}
	} catch {
		// 非 JSON 响应体直接展示原文
	}
	return new ApiError(kind, message, response.status);
};

export const request = async (url: string, init: RequestInit): Promise<Response> => {
	let response: Response;
	try {
		response = await window.fetch(url, { ...init, credentials: 'omit', redirect: 'error' });
	} catch (error) {
		if (init.signal?.aborted) {
			throw error;
		}
		throw new ApiError('network', error instanceof Error ? error.message : String(error));
	}
	if (!response.ok) {
		throw await readErrorResponse(response);
	}
	return response;
};

export const isApiErrorBody = isErrorBody;
