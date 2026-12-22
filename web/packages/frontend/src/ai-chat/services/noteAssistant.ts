/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { getLocale, translate } from '../i18n/index.js';
import { getProvider } from './providers/index.js';
import { classifyApiError } from './providers/errors.js';
import { getCredential } from './credential.js';
import { getActiveNoteAssistantModel, useSettings } from './settings.js';
import { setStorageUserId } from './storage.js';
import type { CreateMessageRequest } from './providers/types.js';
import { $i } from '@/i.js';

export type NoteAssistantErrorKind = 'noKey' | 'noModel' | 'refused' | 'empty';

export class NoteAssistantError extends Error {
	constructor(readonly kind: NoteAssistantErrorKind, message?: string) {
		super(message ?? kind);
		this.name = 'NoteAssistantError';
	}
}

const LANGUAGE_NAMES = {
	'zh-CN': '简体中文',
	'zh-TW': '繁體中文',
	'ja-JP': '日本語',
	'en-US': 'English',
} as const;

const explainPrompt = () => `你是 Miu，Miuno 内置的 AI 助手。请阅读用户给出的帖文，并用${LANGUAGE_NAMES[getLocale()]}写一段简短、通俗易懂的总结，帮助读者快速理解帖文内容。
要求：
- 先用 1 到 3 句话概括帖文重点，直接给出核心信息，不要添加标题、Markdown、表情或前后缀
- 如果帖文里有比较专业或生僻的术语，在概括之后另起一行，用“术语：大白话解释”的形式逐条补充说明；只解释真正影响理解的专业名词，最多 5 个
- 术语解释要用日常口语，避免再引入新的专业词，每条控制在 30 字以内
- 保留核心信息和语气，不要编造原文没有的内容
- 如果内容无法概括，简短说明原因`;

const translatePrompt = () => `你是 Miu，Miuno 内置的 AI 助手。请将用户给出的帖文翻译成${LANGUAGE_NAMES[getLocale()]}。
要求：
- 保留原意、语气、提及、话题标签、链接、表情代码和 MFM 语法
- 只输出翻译后的帖文正文，不要添加标题、说明、前后缀或代码围栏
- 如果原文已经是目标语言，也输出通顺自然的版本`;

const completeNote = async (system: string, text: string, signal?: AbortSignal): Promise<string> => {
	const credential = getCredential();
	if (!credential) {
		throw new NoteAssistantError('noKey');
	}
	const settings = useSettings.getState();
	const model = getActiveNoteAssistantModel(settings);
	if (!model) {
		throw new NoteAssistantError('noModel');
	}
	const body: CreateMessageRequest = {
		model,
		system,
		messages: [{ role: 'user', content: text }],
		thinking: { type: 'disabled' },
		output_config: { effort: 'none' },
		tools: [],
		safety_check: { level: settings.safetyCheck ? 'high' : 'low' },
		...(settings.aiProvider === 'openrouter' && settings.openrouterProvider
			? {
				provider: {
					only: [settings.openrouterProvider],
					allow_fallbacks: false,
				},
			}
			: {}),
	};
	let output = '';
	const requestSignal = signal ?? new AbortController().signal;
	for await (const event of getProvider().streamMessage(credential, body, requestSignal)) {
		if (event.type === 'content_block_start') {
			if (event.content_block.type === 'text') {
				output += event.content_block.text;
			}
		} else if (event.type === 'content_block_delta' && event.delta.type === 'text_delta') {
			output += event.delta.text;
		} else if (event.type === 'message_delta' && event.delta.stop_reason === 'refusal') {
			throw new NoteAssistantError('refused');
		} else if (event.type === 'message_stop') {
			break;
		}
	}
	const result = output.trim();
	if (!result) {
		throw new NoteAssistantError('empty');
	}
	return result;
};

/** 使用助手配置的 API Key 与模型为帖文生成简短解释。 */
export const explainNote = (text: string, signal?: AbortSignal): Promise<string> =>
	completeNote(explainPrompt(), text, signal);

/** 使用助手配置的 API Key 与模型翻译帖文。 */
export const translateNote = (text: string, signal?: AbortSignal): Promise<string> =>
	completeNote(translatePrompt(), text, signal);

export const describeNoteAssistantError = (error: unknown): string => {
	if (error instanceof NoteAssistantError) {
		if (error.kind === 'noKey') return translate('editorAiNoApiKey');
		if (error.kind === 'noModel') return translate('assistantNoModel');
		if (error.kind === 'refused') return translate('editorAiRefused');
		return translate('editorAiFailed');
	}
	switch (classifyApiError(error)) {
		case 'unauthorized':
			return translate('replyInvalidApiKey');
		case 'insufficientBalance':
			return translate('replyInsufficientBalance');
		case 'rateLimited':
			return translate('replyRateLimited');
		case 'serverBusy':
			return translate('completionServerBusyToast');
		case 'network':
			return translate('commonNetworkErrorToast');
		default:
			return translate('editorAiFailed');
	}
};

/** 在助手页开启新对话并预填帖文内容，交给用户继续提问。 */
export const openAssistantWithNote = async (text: string): Promise<void> => {
	const userId = $i?.id;
	if (!userId) return;
	setStorageUserId(userId);
	const [{ newChat }, { setDraftText }, { mainRouter }] = await Promise.all([
		import('./chat/store.js'),
		import('./chat/drafts.js'),
		import('@/router.js'),
	]);
	newChat();
	setDraftText(null, `关于这条帖文：\n\n${text}\n\n`);
	mainRouter.pushByPath('/ai-chat');
};
