/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { ApiError } from '../errors.js';
import { request, isApiErrorBody as isErrorBody, readErrorResponse } from '../http.js';
import { readServerSentEvents } from '../sse.js';
import type {
	ClientToolDefinition,
	CreateMessageRequest,
	MessageStreamEvent,
	MessageUsage,
	TextBlockParam,
	ToolResultContentParam,
} from '../types.js';
import { OPENROUTER_API_ORIGIN } from './balance.js';

type OpenRouterCredential = { token: string };

type OpenAIMessage =
  | { role: 'system'; content: string }
  | { role: 'user'; content: string }
  | {
  	role: 'assistant'
  	content: string | null
  	tool_calls?: OpenAIToolCall[]
  }
  | { role: 'tool'; tool_call_id: string; content: string };

type OpenAIToolCall = {
	id: string
	type: 'function'
	function: { name: string; arguments: string }
};

const toolResultText = (content: ToolResultContentParam): string => {
	if (typeof content === 'string') {
		return content;
	}
	return content
		.map((part) =>
			part.type === 'text' ? part.text : `[image: ${part.source.media_type}]`,
		)
		.join('\n');
};

const toOpenAIMessages = (body: CreateMessageRequest): OpenAIMessage[] => {
	const messages: OpenAIMessage[] = [];
	if (body.system.trim()) {
		messages.push({ role: 'system', content: body.system });
	}
	for (const message of body.messages) {
		if (message.role === 'latest_reminder') {
			messages.push({ role: 'system', content: message.content });
			continue;
		}
		if (message.role === 'user') {
			if (typeof message.content === 'string') {
				messages.push({ role: 'user', content: message.content });
				continue;
			}
			const blocks = message.content;
			for (const block of blocks) {
				if (block.type === 'tool_result') {
					messages.push({
						role: 'tool',
						tool_call_id: block.tool_use_id,
						content: toolResultText(block.content),
					});
				}
			}
			const parts = blocks.filter(
				(block): block is TextBlockParam => block.type === 'text',
			);
			if (parts.length > 0) {
				messages.push({
					role: 'user',
					content: parts.map((part) => part.text).join('\n'),
				});
			}
			continue;
		}
		let text = '';
		const toolCalls: OpenAIToolCall[] = [];
		for (const block of message.content) {
			if (block.type === 'text') {
				text += block.text;
			} else if (block.type === 'tool_use') {
				toolCalls.push({
					id: block.id,
					type: 'function',
					function: {
						name: block.name,
						arguments: JSON.stringify(block.input ?? {}),
					},
				});
			}
		}
		if (text || toolCalls.length > 0) {
			messages.push({
				role: 'assistant',
				content: text || null,
				...(toolCalls.length > 0 ? { tool_calls: toolCalls } : {}),
			});
		}
	}
	return messages;
};

const isClientTool = (
	tool: CreateMessageRequest['tools'][number],
): tool is ClientToolDefinition => 'input_schema' in tool;

const toOpenAITools = (tools: CreateMessageRequest['tools']) =>
	tools.filter(isClientTool).map((tool) => ({
		type: 'function' as const,
		function: {
			name: tool.name,
			description: tool.description,
			parameters: tool.input_schema,
		},
	}));

const reasoningConfig = (body: CreateMessageRequest) => {
	if (body.thinking.type === 'disabled' || body.output_config.effort === 'none') {
		return { enabled: false };
	}
	return {
		effort: body.output_config.effort === 'low' ? 'low' : 'high',
		exclude: false,
	};
};

const deriveTitle = (body: CreateMessageRequest): string | undefined => {
	if (!body.title?.enabled) {
		return undefined;
	}
	for (let i = body.messages.length - 1; i >= 0; i--) {
		const message = body.messages[i];
		if (message.role !== 'user') {
			continue;
		}
		let text = '';
		if (typeof message.content === 'string') {
			text = message.content;
		} else {
			for (let j = message.content.length - 1; j >= 0; j--) {
				const block = message.content[j];
				if (block.type === 'text') {
					text = block.text;
					break;
				}
			}
		}
		const cleaned = text.replace(/\s+/g, ' ').trim();
		if (cleaned) {
			const chars = Array.from(cleaned);
			return chars.length > 32 ? `${chars.slice(0, 32).join('')}…` : cleaned;
		}
	}
	return undefined;
};

const mapFinishReason = (reason: unknown, hasToolCalls: boolean) => {
	if (hasToolCalls || reason === 'tool_calls' || reason === 'function_call') {
		return 'tool_use' as const;
	}
	if (reason === 'length') {
		return 'max_tokens' as const;
	}
	if (reason === 'content_filter') {
		return 'refusal' as const;
	}
	return 'end_turn' as const;
};

const buildUsage = (usage: unknown): MessageUsage | undefined => {
	if (typeof usage !== 'object' || usage === null) {
		return undefined;
	}
	const data = usage as Record<string, unknown>;
	const promptTokens = typeof data.prompt_tokens === 'number' ? data.prompt_tokens : 0;
	const completionTokens =
		typeof data.completion_tokens === 'number' ? data.completion_tokens : 0;
	const details =
		typeof data.prompt_tokens_details === 'object' && data.prompt_tokens_details !== null
			? (data.prompt_tokens_details as Record<string, unknown>)
			: null;
	const cachedTokens =
		typeof details?.cached_tokens === 'number' ? details.cached_tokens : 0;
	const usageResult: MessageUsage = {
		input_tokens: Math.max(0, promptTokens - cachedTokens),
		cache_creation_input_tokens: 0,
		cache_read_input_tokens: cachedTokens,
		output_tokens: completionTokens,
	};
	return usageResult;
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
	const response = await request(`${OPENROUTER_API_ORIGIN}/chat/completions`, {
		method: 'POST',
		headers,
		body: JSON.stringify(payload),
		signal,
	});
	const contentType = response.headers.get('Content-Type') ?? '';
	if (!response.body || !contentType.includes('text/event-stream')) {
		throw await readErrorResponse(response, 'protocol', '');
	}

	const messageId =
		typeof crypto !== 'undefined' && 'randomUUID' in crypto
			? crypto.randomUUID()
			: `${Date.now()}`;
	yield {
		type: 'message_start',
		message: {
			id: messageId,
			model: body.model,
			usage: {
				input_tokens: 0,
				cache_creation_input_tokens: 0,
				cache_read_input_tokens: 0,
				output_tokens: 0,
			},
		},
	};

	let nextBlockIndex = 0;
	let currentIndex: number | null = null;
	let currentType: 'text' | 'thinking' | null = null;
	let currentText = '';
	const citationUrls = new Set<string>();
	const closeCurrent = (): MessageStreamEvent | null => {
		if (currentIndex === null) {
			return null;
		}
		const event: MessageStreamEvent = {
			type: 'content_block_stop',
			index: currentIndex,
		};
		currentIndex = null;
		currentType = null;
		return event;
	};
	const toolCalls = new Map<number, { id: string; name: string; arguments: string }>();
	let finishReason: unknown;
	let usage: MessageUsage | undefined;

	for await (const { data } of readServerSentEvents(response.body, signal)) {
		if (data === '[DONE]') {
			break;
		}
		let parsed: unknown;
		try {
			parsed = JSON.parse(data);
		} catch {
			continue;
		}
		if (isErrorBody(parsed)) {
			throw new ApiError('stream', parsed.error.message);
		}
		if (typeof parsed !== 'object' || parsed === null) {
			continue;
		}
		const chunk = parsed as {
			usage?: unknown
			choices?: {
				delta?: {
					content?: unknown
					reasoning?: unknown
					reasoning_content?: unknown
					tool_calls?: {
						index?: number
						id?: string
						function?: { name?: string; arguments?: string }
					}[]
					annotations?: {
						type?: unknown
						url_citation?: { url?: unknown; title?: unknown }
					}[]
				}
				finish_reason?: unknown
			}[]
		};
		const chunkUsage = buildUsage(chunk.usage);
		if (chunkUsage) {
			usage = {
				...usage,
				...chunkUsage,
			};
		}
		const choice = chunk.choices?.[0];
		if (!choice) {
			continue;
		}
		const delta = choice.delta ?? {};
		const reasoning =
			typeof delta.reasoning === 'string'
				? delta.reasoning
				: typeof delta.reasoning_content === 'string'
					? delta.reasoning_content
					: '';
		if (reasoning) {
			if (currentType !== 'thinking') {
				const stop = closeCurrent();
				if (stop) {
					yield stop;
				}
				currentIndex = nextBlockIndex++;
				currentType = 'thinking';
				yield {
					type: 'content_block_start',
					index: currentIndex,
					content_block: { type: 'thinking', thinking: '', signature: '' },
				};
			}
			yield {
				type: 'content_block_delta',
				index: currentIndex as number,
				delta: { type: 'thinking_delta', thinking: reasoning },
			};
		}
		const text = typeof delta.content === 'string' ? delta.content : '';
		const annotations = Array.isArray(delta.annotations) ? delta.annotations : [];
		if (text || annotations.length > 0) {
			if (currentType !== 'text') {
				const stop = closeCurrent();
				if (stop) {
					yield stop;
				}
				currentIndex = nextBlockIndex++;
				currentType = 'text';
				currentText = '';
				citationUrls.clear();
				yield {
					type: 'content_block_start',
					index: currentIndex,
					content_block: { type: 'text', text: '' },
				};
			}
			if (text) {
				currentText += text;
				yield {
					type: 'content_block_delta',
					index: currentIndex as number,
					delta: { type: 'text_delta', text },
				};
			}
			for (const annotation of annotations) {
				const citation = annotation.url_citation;
				const url = typeof citation?.url === 'string' ? citation.url.trim() : '';
				if (annotation.type !== 'url_citation' || !url || citationUrls.has(url)) {
					continue;
				}
				citationUrls.add(url);
				yield {
					type: 'content_block_delta',
					index: currentIndex as number,
					delta: {
						type: 'citations_delta',
						citation: {
							type: 'web_search_result_location',
							url,
							title:
								typeof citation?.title === 'string' && citation.title.trim()
									? citation.title.trim()
									: null,
							cited_text: currentText,
							encrypted_index: '',
						},
					},
				};
			}
		}
		if (Array.isArray(delta.tool_calls)) {
			for (const call of delta.tool_calls) {
				const index = typeof call.index === 'number' ? call.index : 0;
				const entry = toolCalls.get(index) ?? {
					id: '',
					name: '',
					arguments: '',
				};
				if (call.id) {
					entry.id = call.id;
				}
				if (call.function?.name && call.function.name !== entry.name) {
					entry.name += call.function.name;
				}
				if (call.function?.arguments) {
					entry.arguments += call.function.arguments;
				}
				toolCalls.set(index, entry);
			}
		}
		if (choice.finish_reason !== undefined && choice.finish_reason !== null) {
			finishReason = choice.finish_reason;
		}
	}

	const stop = closeCurrent();
	if (stop) {
		yield stop;
	}
	const orderedToolCalls = [...toolCalls.entries()].sort(([a], [b]) => a - b);
	for (const [mapIndex, call] of orderedToolCalls) {
		const id =
			call.id ||
			(typeof crypto !== 'undefined' && 'randomUUID' in crypto
				? `call_${crypto.randomUUID()}`
				: `call_${mapIndex}_${Date.now()}`);
		const index = nextBlockIndex++;
		yield {
			type: 'content_block_start',
			index,
			content_block: {
				type: 'tool_use',
				id,
				name: call.name,
				input: {},
			},
		};
		yield {
			type: 'content_block_delta',
			index,
			delta: {
				type: 'input_json_delta',
				partial_json: call.arguments || '{}',
			},
		};
		yield { type: 'content_block_stop', index };
	}
	const title = deriveTitle(body);
	yield {
		type: 'message_delta',
		delta: {
			stop_reason: mapFinishReason(finishReason, orderedToolCalls.length > 0),
			stop_sequence: null,
			...(title ? { title } : {}),
		},
		...(usage ? { usage } : {}),
	};
	yield { type: 'message_stop' };
}
