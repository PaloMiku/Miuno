/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { getProvider } from '../providers/index.js';
import type { CreateMessageRequest } from '../providers/types.js';
import type { Credential } from '../credential.js';

const BASE_SYSTEM_PROMPT = `你负责压缩对话上下文。把用户提供的较早对话整理成一份紧凑、准确的摘要，供后续对话继续使用。
使用对话的主要语言。保留用户的目标与偏好、已确认的事实与结论、重要名称与链接、未完成的任务以及需要继续遵守的约定；省略寒暄、重复内容和推理过程。
直接输出摘要正文，不要添加解释或 Markdown 代码围栏。`;

export const compressSystemPrompt = (previousSummary?: string): string =>
	previousSummary
		? `${BASE_SYSTEM_PROMPT}\n\n此前已有摘要，请把它与新对话合并更新：\n${previousSummary}`
		: BASE_SYSTEM_PROMPT;

export const compressQuestion =
	'请将以上对话压缩为一份上下文摘要，供后续对话继续使用。';

export const summarizeConversation = async (
	credential: Credential,
	body: CreateMessageRequest,
	signal: AbortSignal,
): Promise<string> => {
	let text = '';
	for await (const event of getProvider().streamMessage(credential, body, signal)) {
		if (event.type === 'content_block_start') {
			if (event.content_block.type === 'text') {
				text += event.content_block.text;
			}
		} else if (event.type === 'content_block_delta' && event.delta.type === 'text_delta') {
			text += event.delta.text;
		} else if (event.type === 'message_delta' && event.delta.stop_reason === 'refusal') {
			throw new Error('context summary refused');
		} else if (event.type === 'message_stop') {
			break;
		}
	}
	const summary = text.trim();
	if (!summary) {
		throw new Error('empty context summary');
	}
	return summary;
};
