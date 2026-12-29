/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { streamOpenAIChat, toOpenAIMessages, toOpenAITools } from '../openaiChat.js';
import type { CreateMessageRequest, MessageStreamEvent } from '../types.js';
import { magpieProxyBaseUrl, normalizeMagpieBaseUrl } from './models.js';

export type MagpieCredential = { token: string };

export async function* streamMessage(
	baseUrl: string | null | undefined,
	credential: MagpieCredential,
	body: CreateMessageRequest,
	signal: AbortSignal,
): AsyncGenerator<MessageStreamEvent> {
	const tools = toOpenAITools(body.tools);
	const payload: Record<string, unknown> = {
		model: body.model,
		messages: toOpenAIMessages(body),
		stream: true,
		stream_options: { include_usage: true },
	};
	if (body.thinking.type === 'disabled' || body.output_config.effort === 'none') {
		payload.reasoning = { enabled: false };
	} else {
		payload.reasoning_effort = body.output_config.effort;
	}
	if (tools.length > 0) {
		payload.tools = tools;
		payload.tool_choice = 'auto';
	}
	const headers: Record<string, string> = {
		'Content-Type': 'application/json',
		Accept: 'text/event-stream',
	};
	if (credential.token) {
		headers.Authorization = `Bearer ${credential.token}`;
	}
	const normalizedBaseUrl = normalizeMagpieBaseUrl(baseUrl);
	const proxyBaseUrl = magpieProxyBaseUrl(normalizedBaseUrl);
	yield* streamOpenAIChat({
		url: `${normalizedBaseUrl}/chat/completions`,
		...(proxyBaseUrl ? { fallbackUrl: `${proxyBaseUrl}/chat/completions` } : {}),
		headers,
		payload,
	}, body, signal);
}
