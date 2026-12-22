/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { createStore } from '../store.js';
import { createId } from '../../utils/id.js';
import { ACCEPT, MAX_COUNT, MAX_SIZE_MB, getFileExt, resolveMimeType } from '../attachments.js';
import {
	describeOcrError,
	isRetryableOcrError,
	pagesToText,
	validateOcrFiles,
} from '../ocr.js';
import { getProvider } from '../providers/index.js';
import type { TranslationMessage } from '../../i18n/index.js';
import type { Credential } from '../credential.js';
import type { FileAttachment } from './types.js';

/** 本地文本读取或文档 OCR 的处理状态 */
export type OcrState = {
	status: 'processing' | 'done' | 'error'
	/** 识别出的全文，多页时带页码标记 */
	text?: string
	pages?: number
	/** 有页面输出达到上限，文本不完整 */
	truncated?: boolean
	error?: TranslationMessage
	retryable?: boolean
};

export type DraftAttachment = {
	/** 本地标识，也是 IndexedDB 原件与上传任务的 key */
	id: string
	file: File
	local: boolean
	ocr: OcrState
};

type Draft = { text: string; attachments: DraftAttachment[] };

export const EMPTY_DRAFT: Draft = { text: '', attachments: [] };

/** 草稿只保存在本次页面的内存中，独立于会话详情缓存；null 是新对话的草稿。 */
export const useDrafts = createStore<{ drafts: Map<string | null, Draft> }>(() => ({
	drafts: new Map(),
}));

export const getDraft = (sessionId: string | null): Draft =>
	useDrafts.getState().drafts.get(sessionId) ?? EMPTY_DRAFT;

const updateDraft = (sessionId: string | null, update: (draft: Draft) => Draft) =>
	useDrafts.setState((state) => {
		const draft = update(state.drafts.get(sessionId) ?? EMPTY_DRAFT);
		const drafts = new Map(state.drafts);
		if (draft.text || draft.attachments.length > 0) {
			drafts.set(sessionId, draft);
		} else {
			drafts.delete(sessionId);
		}
		return { drafts };
	});

export const setDraftText = (sessionId: string | null, text: string) =>
	updateDraft(sessionId, (draft) => ({ ...draft, text }));

const updateAttachment = (
	sessionId: string | null,
	attachmentId: string,
	update: (attachment: DraftAttachment) => DraftAttachment,
) =>
	updateDraft(sessionId, (draft) => ({
		...draft,
		attachments: draft.attachments.map((item) => (item.id === attachmentId ? update(item) : item)),
	}));

/** 识别任务的取消入口；删除附件或清空草稿时中止请求 */
const ocrControllers = new Map<string, AbortController>();

const cancelOcr = (id: string) => {
	ocrControllers.get(id)?.abort();
	ocrControllers.delete(id);
};

/** 开始（或重新开始）文档识别，结果写回草稿附件 */
const runOcr = (sessionId: string | null, attachment: DraftAttachment, credential: Credential) => {
	cancelOcr(attachment.id);
	const controller = new AbortController();
	ocrControllers.set(attachment.id, controller);
	const ocr = getProvider().ocr;
	const recognize = ocr?.recognizeDocument;
	if (!recognize) {
		ocrControllers.delete(attachment.id);
		updateAttachment(sessionId, attachment.id, (item) => ({
			...item,
			ocr: { status: 'error', error: { key: 'ocrFailed' }, retryable: false },
		}));
		return;
	}
	void recognize(credential, attachment.file, controller.signal)
		.then((document) => {
			if (controller.signal.aborted) {
				return;
			}
			const text = pagesToText(document.pages).trim();
			updateAttachment(sessionId, attachment.id, (item) => ({
				...item,
				ocr: text
					? {
						status: 'done',
						text,
						pages: document.pageCount,
						truncated: document.truncated,
					}
					: { status: 'error', error: { key: 'ocrNoText' }, retryable: false },
			}));
		})
		.catch((error: unknown) => {
			if (controller.signal.aborted) {
				return;
			}
			updateAttachment(sessionId, attachment.id, (item) => ({
				...item,
				ocr: {
					status: 'error',
					error: describeOcrError(error),
					retryable: isRetryableOcrError(error),
				},
			}));
		})
		.finally(() => {
			if (ocrControllers.get(attachment.id) === controller) {
				ocrControllers.delete(attachment.id);
			}
		});
};

// Only the explicit OCR action sends a file to DeepSeek.
export const addDraftFiles = (sessionId: string | null, files: File[]): TranslationMessage | null => {
	if (files.length + getDraft(sessionId).attachments.length > MAX_COUNT) {
		return { key: 'uploadMaxFiles', params: { count: MAX_COUNT } };
	}
	if (files.some(file => !ACCEPT.split(',').includes('.' + getFileExt(file.name)))) {
		return { key: 'uploadUnsupportedFormat' };
	}
	if (files.some(file => file.size > MAX_SIZE_MB * 1024 * 1024)) {
		return { key: 'uploadMaxMBSize', params: { size: MAX_SIZE_MB } };
	}
	const added = files.map((file): DraftAttachment => ({
		id: createId(), file, local: true, ocr: { status: 'processing' },
	}));
	updateDraft(sessionId, draft => ({ ...draft, attachments: [...draft.attachments, ...added] }));
	for (const { id, file } of added) {
		void file.text().then(text => {
			if (!text.trim() || text.includes('\0')) throw new Error('Invalid text');
			updateAttachment(sessionId, id, item => ({ ...item, ocr: { status: 'done', text } }));
		}).catch(() => updateAttachment(sessionId, id, item => ({
			...item, ocr: { status: 'error', error: { key: 'uploadUnsupportedFormat' } },
		})));
	}
	return null;
};

/** 文档识别：不走 Files API，直接把 OCR 文本随消息发送 */
export const addDraftDocuments = (
	sessionId: string | null,
	files: File[],
	credential: Credential,
): TranslationMessage | null => {
	if (files.length === 0) {
		return null;
	}
	const error = validateOcrFiles(files, getDraft(sessionId).attachments.length);
	if (error) {
		return error;
	}
	const added = files.map(
		(file): DraftAttachment => ({
			id: createId(),
			file,
			// 识别结果以文件卡片展示，不按图片处理，也不会作为图片进入请求
			local: false,
			ocr: { status: 'processing' },
		}),
	);
	updateDraft(sessionId, (draft) => ({ ...draft, attachments: [...draft.attachments, ...added] }));
	added.forEach((attachment) => runOcr(sessionId, attachment, credential));
	return null;
};

export const retryDraftAttachment = (
	sessionId: string | null,
	attachmentId: string,
	credential: Credential,
) => {
	const attachment = getDraft(sessionId).attachments.find((item) => item.id === attachmentId);
	if (!attachment) {
		return;
	}
	if (attachment.local) return;
	updateAttachment(sessionId, attachmentId, item => ({ ...item, ocr: { status: 'processing' } }));
	runOcr(sessionId, attachment, credential);
};

export const prepareDraftMessage = (draft: Draft) => {
	const text = draft.text.trim();
	if (!text && !draft.attachments.length) return null;
	const files: (FileAttachment & { blob?: Blob })[] = [];
	for (const { id, file, local, ocr } of draft.attachments) {
		if (ocr.status !== 'done' || !ocr.text) return null;
		files.push({
			id, name: file.name, size: file.size, isImage: false,
			mimeType: resolveMimeType(file), text: ocr.text, pages: ocr.pages,
			blob: local ? file : undefined,
		});
	}
	return { text, files };
};

export const removeDraftAttachment = (sessionId: string | null, attachmentId: string) => {
	cancelOcr(attachmentId);
	updateDraft(sessionId, (draft) => ({
		...draft,
		attachments: draft.attachments.filter((item) => item.id !== attachmentId),
	}));
};

export const clearSentDraft = (sessionId: string | null) => {
	updateDraft(sessionId, () => EMPTY_DRAFT);
};

export const clearDraft = (sessionId: string | null) => {
	getDraft(sessionId).attachments.forEach(item => cancelOcr(item.id));
	clearSentDraft(sessionId);
};

export const clearAllDrafts = () => {
	for (const id of ocrControllers.keys()) cancelOcr(id);
	useDrafts.setState({ drafts: new Map() });
};
