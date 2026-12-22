/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { getSourceConfig } from './source.js';
import { useSettings } from '../../settings.js';
import { ApiError } from '../errors.js';
import { request, isApiErrorBody as isErrorBody, readErrorResponse } from '../http.js';
import { readMessageEvent } from './parseEvent.js';
import { readServerSentEvents } from '../sse.js';
import type { Credential } from '../../credential.js';
import type { CreateMessageRequest, MessageStreamEvent } from '../types.js';

export const apiOrigin = () =>
	getSourceConfig(useSettings.getState().aiSource).apiOrigin;

/** 用 GET /models 校验 API Key（不产生费用） */
export const verifyApiKey = async (apiKey: string, signal?: AbortSignal): Promise<void> => {
	await request(`${apiOrigin()}/models`, {
		method: 'GET',
		headers: { Authorization: `Bearer ${apiKey}` },
		signal,
	});
};

/**
 * POST /anthropic/v1/messages（stream: true），逐个产出流式事件，收到 message_stop 时结束。
 * ping、保活注释与无法解析的内容不产出；中止请求时抛出 signal 的 AbortError。
 */
export async function* streamMessage(
	credential: Credential,
	body: CreateMessageRequest,
	signal: AbortSignal,
): AsyncGenerator<MessageStreamEvent> {
	const response = await request(`${apiOrigin()}/anthropic/v1/messages`, {
		method: 'POST',
		headers: {
			'x-api-key': credential.token,
			'Content-Type': 'application/json',
			Accept: 'text/event-stream',
		},
		body: JSON.stringify({ ...body, stream: true }),
		signal,
	});
	const contentType = response.headers.get('Content-Type') ?? '';
	if (!response.body || !contentType.includes('text/event-stream')) {
		throw await readErrorResponse(response, 'protocol', '');
	}
	for await (const { event: eventName, data } of readServerSentEvents(response.body, signal)) {
		let payload: unknown;
		try {
			payload = JSON.parse(data);
		} catch {
			if (eventName !== 'error') {
				continue;
			}
		}
		if (isErrorBody(payload)) {
			throw new ApiError('stream', payload.error.message);
		}
		if (eventName === 'error') {
			throw new ApiError('stream', data);
		}
		const event = readMessageEvent(payload);
		if (!event) {
			continue;
		}
		yield event;
		if (event.type === 'message_stop') {
			return;
		}
	}
	// 服务端没有提供错误内容时保持为空，不推测断流原因。
	throw new ApiError('interrupted', '');
}
