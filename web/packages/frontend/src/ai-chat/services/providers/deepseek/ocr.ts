/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { ApiError } from '../errors.js';
import { request } from '../http.js';
import { apiOrigin } from './client.js';
import type { Credential } from '../../credential.js';
import type { OcrDocument, OcrPage, OcrPurpose } from '../types.js';

/**
 * 文档识别：POST /v1/tools/ocr，multipart 上传一个文件，按页返回纯文本。
 * 文件不会存入 Files API，也不需要 file_id；识别结果作为文本随消息发送。
 */

const ocrHeaders = (credential: Credential): Record<string, string> =>
	({ Authorization: `Bearer ${credential.token}` });

const readPages = (value: unknown): OcrPage[] => {
	if (!Array.isArray(value)) {
		throw new ApiError('protocol', 'invalid OCR response');
	}
	return value.map((item) => {
		const page = item as { index?: unknown; text?: unknown; finish_reason?: unknown };
		if (typeof page?.text !== 'string' || typeof page.index !== 'number') {
			throw new ApiError('protocol', 'invalid OCR response');
		}
		return {
			index: page.index,
			text: page.text,
			complete: page.finish_reason !== 'length',
		};
	});
};

/** 识别一个文档；signal 中止时请求一并取消 */
export const recognizeDocument = async (
	credential: Credential,
	file: File,
	signal: AbortSignal,
	purpose: OcrPurpose = 'text_recognition',
): Promise<OcrDocument> => {
	const form = new FormData();
	// purpose 必须排在 file 之前
	form.append('purpose', purpose);
	form.append('file', file, file.name);
	const response = await request(`${apiOrigin()}/v1/tools/ocr`, {
		method: 'POST',
		headers: ocrHeaders(credential),
		body: form,
		signal,
	});
	let body: unknown;
	try {
		body = await response.json();
	} catch {
		throw new ApiError('protocol', 'invalid OCR response');
	}
	const payload = body as { id?: unknown; pages?: unknown; page_count?: unknown };
	const pages = readPages(payload?.pages);
	return {
		id: typeof payload.id === 'string' ? payload.id : '',
		pages,
		pageCount: typeof payload.page_count === 'number' ? payload.page_count : pages.length,
		truncated: pages.some((page) => !page.complete),
	};
};
