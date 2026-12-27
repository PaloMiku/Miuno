/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type { AIProvider } from './index.js';
import type { Credential } from '../credential.js';
import type { CreateMessageRequest } from './types.js';

export type TextCompletion = {
	text: string
	refused: boolean
};

/** 收集一次纯文本回复；放弃思考与工具，仅保留正文和拒绝状态。 */
export const completeText = async (
	provider: AIProvider,
	credential: Credential,
	body: CreateMessageRequest,
	signal: AbortSignal,
): Promise<TextCompletion> => {
	let output = '';
	for await (const event of provider.streamMessage(credential, body, signal)) {
		if (event.type === 'content_block_start') {
			if (event.content_block.type === 'text') {
				output += event.content_block.text;
			}
		} else if (event.type === 'content_block_delta' && event.delta.type === 'text_delta') {
			output += event.delta.text;
		} else if (event.type === 'message_delta' && event.delta.stop_reason === 'refusal') {
			return { text: output.trim(), refused: true };
		} else if (event.type === 'message_stop') {
			break;
		}
	}
	return { text: output.trim(), refused: false };
};
