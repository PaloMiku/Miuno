/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { getProxiedImageUrl } from '@/utility/media-proxy.js';
import type { ImageMediaType } from '../api/types.js';

/** 单次工具结果最多附带的图片数量 */
const MAX_IMAGES = 4;
/** 模型图片块建议的最长边 */
const MAX_SIDE = 1568;
/** 直接使用原图时的体积上限 */
const MAX_EMBED_BYTES = 2 * 1024 * 1024;
/** 放弃读取的源文件体积上限 */
const MAX_SOURCE_BYTES = 20 * 1024 * 1024;
const FETCH_TIMEOUT_MS = 10_000;
const JPEG_QUALITY = 0.85;

const ALLOWED_MIME: ReadonlySet<string> = new Set<ImageMediaType>([
	'image/jpeg',
	'image/png',
	'image/gif',
	'image/webp',
]);

const normalizeMime = (value: string | null | undefined) =>
	(value ?? '').split(';')[0]?.trim().toLowerCase() ?? '';

export type ToolResultImage = {
	/** 展示给模型的说明文字，标明图片来源的帖文和文件名 */
	caption: string
	mediaType: ImageMediaType
	data: string
};

export type NoteImageCandidate = {
	noteId: string
	file: { name?: string | null; type?: string | null; url?: string | null }
};

const toBase64 = (blob: Blob) =>
	new Promise<string>((resolve, reject) => {
		const reader = new FileReader();
		reader.onload = () => {
			const result = String(reader.result);
			const comma = result.indexOf(',');
			resolve(comma >= 0 ? result.slice(comma + 1) : result);
		};
		reader.onerror = () => reject(reader.error ?? new Error('failed to read image'));
		reader.readAsDataURL(blob);
	});

const encodeCanvas = (canvas: HTMLCanvasElement) =>
	new Promise<Blob>((resolve, reject) => {
		canvas.toBlob(
			(blob) => (blob ? resolve(blob) : reject(new Error('failed to encode image'))),
			'image/jpeg',
			JPEG_QUALITY,
		);
	});

const prepareImage = async (
	blob: Blob,
	fallbackType: string,
	signal: AbortSignal,
): Promise<{ mediaType: ImageMediaType; data: string } | null> => {
	const mime = normalizeMime(blob.type) || fallbackType;
	if (!ALLOWED_MIME.has(mime) || blob.size > MAX_SOURCE_BYTES) {
		return null;
	}
	let bitmap: ImageBitmap;
	try {
		bitmap = await createImageBitmap(blob, { imageOrientation: 'from-image' });
	} catch {
		return null;
	}
	try {
		signal.throwIfAborted();
		const longest = Math.max(bitmap.width, bitmap.height);
		if (longest <= MAX_SIDE && blob.size <= MAX_EMBED_BYTES) {
			return { mediaType: mime as ImageMediaType, data: await toBase64(blob) };
		}
		const scale = Math.min(1, MAX_SIDE / longest);
		const width = Math.max(1, Math.round(bitmap.width * scale));
		const height = Math.max(1, Math.round(bitmap.height * scale));
		const canvas = window.document.createElement('canvas');
		canvas.width = width;
		canvas.height = height;
		const context = canvas.getContext('2d');
		if (!context) {
			return null;
		}
		// 透明图片转 JPEG 时用白底，避免透明区域变黑。
		context.fillStyle = '#fff';
		context.fillRect(0, 0, width, height);
		context.drawImage(bitmap, 0, 0, width, height);
		const encoded = await encodeCanvas(canvas);
		signal.throwIfAborted();
		return { mediaType: 'image/jpeg', data: await toBase64(encoded) };
	} finally {
		bitmap.close();
	}
};

const fetchImage = async (rawUrl: string, fallbackType: string, signal: AbortSignal) => {
	let absolute: string;
	try {
		absolute = new URL(rawUrl, window.location.origin).href;
	} catch {
		return null;
	}
	// 走本站代理读取，既能读取远端图片，也避免跨站图片缺少 CORS 头。
	const url = getProxiedImageUrl(absolute, undefined, true, true);
	const controller = new AbortController();
	const onAbort = () => controller.abort();
	signal.addEventListener('abort', onAbort, { once: true });
	const timer = window.setTimeout(() => controller.abort(), FETCH_TIMEOUT_MS);
	try {
		const response = await window.fetch(url, {
			credentials: 'omit',
			signal: controller.signal,
		});
		if (!response.ok) {
			return null;
		}
		const blob = await response.blob();
		signal.throwIfAborted();
		return await prepareImage(blob, normalizeMime(blob.type) || fallbackType, signal);
	} finally {
		signal.removeEventListener('abort', onAbort);
		window.clearTimeout(timer);
	}
};

/** 顺序读取附带的图片；单张失败直接跳过，不影响其余文本结果。 */
export const loadNoteImages = async (
	candidates: NoteImageCandidate[],
	signal: AbortSignal,
): Promise<ToolResultImage[]> => {
	const images: ToolResultImage[] = [];
	const seen = new Set<string>();
	for (const candidate of candidates) {
		signal.throwIfAborted();
		if (images.length >= MAX_IMAGES) {
			break;
		}
		const rawUrl = candidate.file.url?.trim();
		const type = normalizeMime(candidate.file.type);
		if (!rawUrl || !type.startsWith('image/') || seen.has(rawUrl)) {
			continue;
		}
		seen.add(rawUrl);
		try {
			const prepared = await fetchImage(rawUrl, type, signal);
			if (!prepared) {
				continue;
			}
			const name = candidate.file.name?.trim();
			images.push({
				caption: `帖文 ${candidate.noteId} 的附图${name ? `：${name}` : ''}`,
				...prepared,
			});
		} catch {
			signal.throwIfAborted();
			// 网络超时或解码失败时忽略该图片。
		}
	}
	return images;
};
