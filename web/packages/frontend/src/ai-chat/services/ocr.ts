/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { classifyApiError, isRetryableApiError, ApiError } from './providers/errors.js';
import { getFileExt, MAX_COUNT } from './attachments.js';
import type { TranslationMessage } from '../i18n/index.js';
import type { OcrPage } from './providers/types.js';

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

/** 识别结果拼成一段文本；多页时插入页码标记，便于核对 */
export const pagesToText = (pages: OcrPage[]): string =>
	pages
		.map((page, index) =>
			pages.length > 1 ? `--- page ${index + 1} ---\n${page.text}` : page.text,
		)
		.join('\n\n');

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
