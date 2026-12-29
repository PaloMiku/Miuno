/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { request } from '../http.js';
import { streamOpenAIChat, toOpenAIMessages, toOpenAITools } from '../openaiChat.js';
import type { CreateMessageRequest, MessageStreamEvent } from '../types.js';
import { OPENROUTER_API_ORIGIN } from './balance.js';

type OpenRouterCredential = { token: string };

const reasoningConfig = (body: CreateMessageRequest) => {
	if (body.thinking.type === 'disabled' || body.output_config.effort === 'none') {
		return { enabled: false };
	}
	return {
		effort: body.output_config.effort === 'low' ? 'low' : 'high',
		exclude: false,
	};
};

export const verifyApiKey = async (apiKey: string, signal?: AbortSignal): Promise<void> => {
	await request(`${OPENROUTER_API_ORIGIN}/key`, {
		method: 'GET',
		headers: { Authorization: `Bearer ${apiKey}` },
		signal,
	});
};

export async function* streamMessage(
	credential: OpenRouterCredential,
	body: CreateMessageRequest,
	signal: AbortSignal,
): AsyncGenerator<MessageStreamEvent> {
	const tools = toOpenAITools(body.tools);
	const payload: Record<string, unknown> = {
		model: body.model,
		messages: toOpenAIMessages(body),
		stream: true,
		stream_options: { include_usage: true },
		reasoning: reasoningConfig(body),
	};
	if (body.provider?.only?.length) {
		payload.provider = {
			only: body.provider.only,
			allow_fallbacks: body.provider.allow_fallbacks ?? false,
		};
	}
	if (body.web_search) {
		payload.plugins = [{ id: 'web', max_results: 5 }];
	}
	if (tools.length > 0) {
		payload.tools = tools;
		payload.tool_choice = 'auto';
	}
	const headers: Record<string, string> = {
		Authorization: `Bearer ${credential.token}`,
		'Content-Type': 'application/json',
		Accept: 'text/event-stream',
		'X-Title': 'Miuno AI',
	};
	if (typeof window !== 'undefined' && window.location.origin) {
		headers['HTTP-Referer'] = window.location.origin;
	}
	yield* streamOpenAIChat({
		url: `${OPENROUTER_API_ORIGIN}/chat/completions`,
		headers,
		payload,
	}, body, signal);
}
