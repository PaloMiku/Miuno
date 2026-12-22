/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { getProvider } from './providers/index.js';
import { getCredential } from './credential.js';
import { getActiveEditorAiModel, useSettings } from './settings.js';
import type { CreateMessageRequest } from './providers/types.js';

export type EditorAiAction = 'mfm' | 'shorten' | 'expand';

export type EditorAiErrorKind = 'noKey' | 'noModel' | 'refused' | 'empty';

export class EditorAiError extends Error {
	constructor(readonly kind: EditorAiErrorKind, message?: string) {
		super(message ?? kind);
		this.name = 'EditorAiError';
	}
}

const SYSTEM_PROMPTS: Record<EditorAiAction, string> = {
	mfm: `你是 Miuno（Misskey）帖文编辑器的 MFM 排版助手。
在不改变原意、事实、语气、提及、话题标签、链接、表情代码和已有 MFM 语义的前提下，优化帖文排版，并适度使用 Miuno 支持的 MFM 语法，例如 **粗体**、<i>斜体</i>、~~删除线~~、\`行内代码\`、引用和列表。
只输出排版后的帖文正文，不要添加解释、前后缀或代码围栏。`,
	shorten: `你是 Miuno 帖文编辑器的精简助手。
在不丢失关键信息和原意、保持原有语气以及提及、话题标签、链接、表情代码和 MFM 语法的前提下，压缩冗余表达，让内容更简洁清楚。
只输出精简后的帖文正文，不要添加解释、前后缀或代码围栏。`,
	expand: `你是 Miuno 帖文编辑器的扩写助手。
在不改变核心意思和原有人设语气、保留提及、话题标签、链接、表情代码和 MFM 语法的前提下，补充自然的细节和表达，使内容更完整流畅；不要编造事实或新增未经确认的信息。
只输出扩写后的帖文正文，不要添加解释、前后缀或代码围栏。`,
};

/** 使用助手配置的 API Key 与编辑器 AI 模型处理一段帖文文本。 */
export const runEditorAi = async (
	action: EditorAiAction,
	text: string,
	signal: AbortSignal,
): Promise<string> => {
	const credential = getCredential();
	if (!credential) {
		throw new EditorAiError('noKey');
	}
	const settings = useSettings.getState();
	const model = getActiveEditorAiModel(settings);
	if (!model) {
		throw new EditorAiError('noModel');
	}
	const body: CreateMessageRequest = {
		model,
		system: SYSTEM_PROMPTS[action],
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
	for await (const event of getProvider().streamMessage(credential, body, signal)) {
		if (event.type === 'content_block_start') {
			if (event.content_block.type === 'text') {
				output += event.content_block.text;
			}
		} else if (event.type === 'content_block_delta' && event.delta.type === 'text_delta') {
			output += event.delta.text;
		} else if (event.type === 'message_delta' && event.delta.stop_reason === 'refusal') {
			throw new EditorAiError('refused');
		} else if (event.type === 'message_stop') {
			break;
		}
	}
	const result = output.trim();
	if (!result) {
		throw new EditorAiError('empty');
	}
	return result;
};
