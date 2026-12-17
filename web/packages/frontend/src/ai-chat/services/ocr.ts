/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { ApiError, API_ORIGIN, request } from './api/client.js';
import { classifyApiError, isRetryableApiError } from './api/errors.js';
import { getFileExt, MAX_COUNT } from './attachments.js';
import type { TranslationMessage } from '../i18n/index.js';
import type { Credential } from './credential.js';

/**
 * 文档识别：POST /v1/tools/ocr，multipart 上传一个文件，按页返回纯文本。
 * 文件不会存入 Files API，也不需要 file_id；识别结果作为文本随消息发送。
 */
const OCR_URL = `${API_ORIGIN}/v1/tools/ocr`;

/** OCR 支持的格式（官方文档：PDF、Word、PowerPoint 与常见位图） */
const OCR_EXTS = new Set([
	'pdf',
	'doc',
	'docx',
	'ppt',
	'pptx',
	'png',
	'jpg',
	'jpeg',
	'webp',
	'gif',
	'bmp',
	'tif',
	'tiff',
]);

/** 选择文件对话框的过滤条件 */
export const OCR_ACCEPT = [...OCR_EXTS].map((ext) => `.${ext}`).join(',');

/** OCR 单文件上限 */
export const OCR_MAX_SIZE_MB = 100;

export const isOcrSupported = (name: string) => OCR_EXTS.has(getFileExt(name));

/**
 * text_recognition：不含图片的 Word / PowerPoint 直接提取文字，其余逐页识别；
 * rich_layout_recognition 会把每页当图识别，只为拿到文字时没必要。
 */
export type OcrPurpose = 'text_recognition' | 'rich_layout_recognition';

export type OcrPage = {
	/** 页码，从 0 开始 */
	index: number
	text: string
	/** false 表示该页输出达到上限，文本不完整 */
	complete: boolean
};

export type OcrDocument = {
	id: string
	pages: OcrPage[]
	pageCount: number
	/** 有任意一页没有完整识别 */
	truncated: boolean
};

/** 识别结果拼成一段文本；多页时插入页码标记，便于核对 */
export const pagesToText = (pages: OcrPage[]): string =>
	pages
		.map((page, index) =>
			pages.length > 1 ? `--- page ${index + 1} ---\n${page.text}` : page.text,
		)
		.join('\n\n');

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
	const response = await request(OCR_URL, {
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

/** 添加前校验：格式 → 大小 → 数量，与附件上传分开，OCR 单文件上限更高 */
export const validateOcrFiles = (
	files: File[],
	currentCount: number,
): TranslationMessage | null => {
	if (files.some((file) => !isOcrSupported(file.name))) {
		return { key: 'ocrUnsupportedFormat' };
	}
	const oversized = files.find((file) => file.size > OCR_MAX_SIZE_MB * 1024 * 1024);
	if (oversized) {
		return { key: 'uploadMaxMBSize', params: { size: OCR_MAX_SIZE_MB } };
	}
	if (currentCount + files.length > MAX_COUNT) {
		return { key: 'uploadMaxFiles', params: { count: MAX_COUNT } };
	}
	return null;
};

/** 识别失败的文案：太大、超时、鉴权单独说明，其余统一「识别失败」 */
export const describeOcrError = (error: unknown): TranslationMessage => {
	const condition = classifyApiError(error);
	if (condition === 'tooLarge') {
		return { key: 'ocrTooLarge' };
	}
	if (error instanceof ApiError && error.status === 408) {
		return { key: 'ocrTimeout' };
	}
	if (condition === 'unauthorized') {
		return { key: 'ocrUnauthorized' };
	}
	if (condition === 'serverBusy') {
		return { key: 'uploadServerBusy' };
	}
	return { key: 'ocrFailed' };
};

export const isRetryableOcrError = (error: unknown) => isRetryableApiError(error);
