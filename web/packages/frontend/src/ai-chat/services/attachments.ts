/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

export const MAX_COUNT = 50;
export const MAX_SIZE_MB = 1;
export const ACCEPT = '.txt,.md,.csv,.tsv,.json,.log,.xml,.html,.css,.js,.ts,.py,.go,.rs,.sql,.yaml,.yml';
export const getFileExt = (name: string) => name.split('.').at(-1)?.toLowerCase() ?? '';

/** 各扩展名对应的 MIME：部分系统（如 Windows）给不出 file.type，按扩展名补齐 */
const MIME_BY_EXT: Record<string, string> = {
	png: 'image/png',
	jpg: 'image/jpeg',
	jpeg: 'image/jpeg',
	gif: 'image/gif',
	webp: 'image/webp',
};

const VIEW_MIME_BY_EXT: Record<string, string> = {
	...MIME_BY_EXT,
	apng: 'image/png',
	jpe: 'image/jpeg',
	jfif: 'image/jpeg',
	pjp: 'image/jpeg',
	pjpeg: 'image/jpeg',
	bmp: 'image/bmp',
	dib: 'image/bmp',
	ico: 'image/x-icon',
	cur: 'image/x-icon',
	avif: 'image/avif',
	avifs: 'image/avif',
	tif: 'image/tiff',
	tiff: 'image/tiff',
	heic: 'image/heic',
	heif: 'image/heif',
	svg: 'image/svg+xml',
	pdf: 'application/pdf',
};

/** 展示附件时只按后缀确定类型。 */
export const getFileViewType = (name: string) => {
	const ext = getFileExt(name);
	return Object.hasOwn(VIEW_MIME_BY_EXT, ext) ? VIEW_MIME_BY_EXT[ext] : '';
};

/** 取文件的 MIME：优先用浏览器给出的类型，缺失时按扩展名推断 */
export const resolveMimeType = (file: File) => file.type || MIME_BY_EXT[getFileExt(file.name)] || '';

export const isImage = (mimeType: string) => mimeType.startsWith('image/');

/** 文件扩展名（大写），用于卡片元信息 */
export const getExtension = (name: string) => {
	const dot = name.lastIndexOf('.');
	return dot > 0 ? name.slice(dot + 1).toUpperCase() : '';
};

export const formatSize = (bytes: number) => {
	if (bytes < 1024) {
		return `${bytes} B`;
	}
	const units = ['KB', 'MB', 'GB'];
	let value = bytes / 1024;
	let unit = 0;
	while (value >= 1024 && unit < units.length - 1) {
		value /= 1024;
		unit++;
	}
	return `${value < 10 ? value.toFixed(1) : Math.round(value)} ${units[unit]}`;
};
