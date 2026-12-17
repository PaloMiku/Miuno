/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { translate } from '../../i18n/index.js';
import { getSourceConfig } from '../aiSource.js';
import { useSettings } from '../settings.js';
import { readMessageEvent } from './parseEvent.js';
import { readServerSentEvents } from './sse.js';
import type { TranslationMessage } from '../../i18n/index.js';
import type { Credential } from '../credential.js';
import type {
	ApiErrorBody,
	CreateMessageRequest,
	MessageStreamEvent,
} from './types.js';

export const apiOrigin = () =>
	getSourceConfig(useSettings.getState().aiSource).apiOrigin;

export type ApiErrorKind =
  /** 非 2xx 响应 */
  | 'http'
  /** 流中返回的错误帧（如等待生成超时），随后连接关闭 */
  | 'stream'
  /** 请求没有到达服务端（断网、跨域被拦截等） */
  | 'network'
  /** 流在 message_stop 之前结束 */
  | 'interrupted'
  /** 响应不符合协议（如非 SSE 响应） */
  | 'protocol';

export class ApiError extends Error {
	readonly localMessage?: TranslationMessage;

	constructor(
		readonly kind: ApiErrorKind,
		message: string | TranslationMessage,
		readonly status?: number,
	) {
		super(typeof message === 'string' ? message : translate(message.key, message.params));
		this.name = 'ApiError';
		this.localMessage = typeof message === 'string' ? undefined : message;
	}
}

const isErrorBody = (value: unknown): value is ApiErrorBody =>
	typeof value === 'object' &&
  value !== null &&
  'error' in value &&
  typeof (value as ApiErrorBody).error?.message === 'string';

const readErrorResponse = async (
	response: Response,
	kind: 'http' | 'protocol' = 'http',
	fallback = response.statusText,
): Promise<ApiError> => {
	const text = await response.text().catch(() => '');
	let message = text || fallback;
	try {
		const body: unknown = JSON.parse(text);
		if (isErrorBody(body)) {
			message = body.error.message;
		}
	} catch {
		// 非 JSON 响应体直接展示原文
	}
	return new ApiError(kind, message, response.status);
};

export const request = async (url: string, init: RequestInit): Promise<Response> => {
	let response: Response;
	try {
		response = await window.fetch(url, { ...init, credentials: 'omit', redirect: 'error' });
	} catch (error) {
		if (init.signal?.aborted) {
			throw error;
		}
		throw new ApiError('network', error instanceof Error ? error.message : String(error));
	}
	if (!response.ok) {
		throw await readErrorResponse(response);
	}
	return response;
};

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
