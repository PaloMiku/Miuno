/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import type {
	AssistantBlockParam,
	MessageParam,
	MessageStreamEvent,
	OutputBlockStart,
	TextBlockParam,
	ToolResultBlockParam,
	ToolResultContentParam,
} from '../providers/types.js';
import type {
	AssistantMessage,
	ClientToolUsePart,
	FileAttachment,
	Message,
	ReplyBlock,
	ReplyStatus,
	Session,
	UserMessage,
} from './types.js';

const toFileBlocks = (files: FileAttachment[]): TextBlockParam[] =>
	files.flatMap(({ name, text }) =>
		text ? [{ type: 'text' as const, text: `[Document: ${name}]\n\n${text}` }] : [],
	);

const toReplyBlock = (block: OutputBlockStart, now: number): ReplyBlock | null => {
	switch (block.type) {
		case 'text':
			return { type: 'text', text: block.text, citations: block.citations ?? [] };
		case 'thinking':
			return {
				type: 'thinking',
				thinking: block.thinking,
				signature: block.signature,
				startedAt: now,
			};
		case 'server_tool_use':
		case 'web_search_tool_result':
		case 'web_fetch_tool_result':
			return block;
		case 'tool_use':
			return { type: 'tool_use', id: block.id, name: block.name, input: block.input };
		default:
			return null;
	}
};

const updateBlock = (
	reply: AssistantMessage,
	index: number,
	update: (block: ReplyBlock) => ReplyBlock,
): AssistantMessage => {
	const block = reply.blocks[index];
	if (!block) {
		return reply;
	}
	const blocks = [...reply.blocks];
	blocks[index] = update(block);
	return { ...reply, blocks };
};

/**
 * 把一个流式事件合并进回复：只追加可识别的内容块，用本次请求的临时索引映射处理增量。
 * 跳过的块不占位；续写直接追加到已有内容之后，message_delta 更新结束原因与累计用量。
 */
export const applyEvent = (
	reply: AssistantMessage,
	event: MessageStreamEvent,
	now: number,
	blockIndexes: Map<number, number>,
): AssistantMessage => {
	const next: AssistantMessage =
		reply.status === 'streaming' ? reply : { ...reply, status: 'streaming' };
	switch (event.type) {
		case 'message_start':
			return { ...next, usage: event.message.usage ?? next.usage };
		case 'content_block_start': {
			blockIndexes.delete(event.index);
			const block = toReplyBlock(event.content_block, now);
			if (!block) {
				return next;
			}
			blockIndexes.set(event.index, next.blocks.length);
			return {
				...next,
				...(block.type === 'tool_use' ? { prefix: false } : {}),
				blocks: [...next.blocks, block],
			};
		}
		case 'content_block_delta': {
			const index = blockIndexes.get(event.index);
			if (index === undefined) {
				return next;
			}
			const { delta } = event;
			return updateBlock(next, index, (block) => {
				if (block.type === 'text' && delta.type === 'text_delta') {
					return { ...block, text: block.text + delta.text };
				}
				if (block.type === 'thinking' && delta.type === 'thinking_delta') {
					return { ...block, thinking: block.thinking + delta.thinking };
				}
				if (block.type === 'thinking' && delta.type === 'signature_delta') {
					return { ...block, signature: (block.signature ?? '') + delta.signature };
				}
				if (block.type === 'text' && delta.type === 'citations_delta') {
					return { ...block, citations: [...(block.citations ?? []), delta.citation] };
				}
				if (block.type === 'tool_use' && delta.type === 'input_json_delta') {
					return { ...block, inputJson: (block.inputJson ?? '') + delta.partial_json };
				}
				return block;
			});
		}
		case 'content_block_stop': {
			const index = blockIndexes.get(event.index);
			if (index === undefined) {
				return next;
			}
			blockIndexes.delete(event.index);
			return updateBlock(next, index, (block) => {
				if (block.type === 'thinking' && block.startedAt !== undefined && block.endedAt === undefined) {
					return { ...block, endedAt: now };
				}
				if (block.type === 'tool_use' && block.inputJson !== undefined) {
					const { inputJson, ...rest } = block;
					let input: unknown = rest.input;
					try {
						input = JSON.parse(inputJson || '{}');
					} catch {
						input = {};
					}
					return { ...rest, input } as ClientToolUsePart;
				}
				return block;
			});
		}
		case 'message_delta':
			return {
				...next,
				stopReason: event.delta.stop_reason,
				stopDetails: event.delta.stop_details,
				usage: event.usage ?? next.usage,
			};
		default:
			return next;
	}
};

/**
 * 回复结束：未结束的思考块以当前时间收尾。
 * 安全拒绝（stop_reason: refusal）时已下发的思考与正文不能撤回，按协议要求由客户端丢弃，只保留工具块。
 */
export const settleReply = (
	reply: AssistantMessage,
	status: Extract<ReplyStatus, 'done' | 'stopped' | 'error'>,
	now: number,
	error?: AssistantMessage['error'],
): AssistantMessage => ({
	...reply,
	status,
	error,
	blocks: reply.blocks.flatMap((block): ReplyBlock[] => {
		if (reply.stopReason === 'refusal' && (block.type === 'thinking' || block.type === 'text')) {
			return [];
		}
		return block.type === 'thinking' && block.startedAt !== undefined && block.endedAt === undefined
			? [{ ...block, endedAt: now }]
			: [block];
	}),
});

/** 回复里所有文本块拼起来，用于复制与判断是否有回答 */
export const getReplyText = (reply: AssistantMessage) =>
	reply.blocks.map((block) => (block.type === 'text' ? block.text : '')).join('');

/**
 * 只有正常达到输出上限或被停止的回复可续写，报错回复不能续写。
 * 末条限制由调用方判断，拒绝和客户端工具调用不能续写。
 * 本轮含服务端工具调用或结果（含 READ_LINK 和孤立结果块）的回复不能续写。
 * 服务端模板提示不能作为续写前缀。
 */
export const canContinueReply = (reply: AssistantMessage): boolean => {
	if (
		!reply.prefix ||
    reply.stopReason === 'refusal' ||
    reply.stopReason === 'tool_use' ||
    reply.blocks.some(
    	(block) =>
    		block.type === 'server_tool_use' ||
        block.type === 'web_search_tool_result' ||
        block.type === 'web_fetch_tool_result' ||
        block.type === 'tool_use' ||
        block.type === 'tool_result' ||
        (block.type === 'text' && block.isTemplate),
    )
	) {
		return false;
	}
	return (
		reply.status === 'stopped' || (reply.status === 'done' && reply.stopReason === 'max_tokens')
	);
};

/**
 * 已结束或停止且有回答文本的回复才放进上下文；被安全拒绝的轮次不回传。
 * 服务端模板提示不进入上下文。
 */
const isUsableReply = (message: Message): message is AssistantMessage =>
	message.role === 'assistant' &&
  (message.status === 'done' || message.status === 'stopped') &&
  message.stopReason !== 'refusal' &&
  !message.blocks.some((block) => block.type === 'text' && block.isTemplate) &&
  getReplyText(message) !== '';

/** 附件正文和用户输入按顺序作为文本块发送 */
const toUserParam = ({ content, files }: UserMessage): MessageParam => {
	const blocks = toFileBlocks(files);
	return blocks.length === 0
		? { role: 'user', content }
		: {
			role: 'user',
			content: [...blocks, ...(content ? [{ type: 'text' as const, text: content }] : [])],
		};
};

/**
 * assistant 的内容块按历史与续写场景转换：
 * - 历史思考及其签名不回传；开启思考时续写只保留本轮非空白思考及其签名；
 * - 文本块去掉 citations（服务端忽略）。相邻文本直接拼接，被思考或工具隔开的文本用空行连接；
 *   省略历史思考后仍保留其前后正文的空行；
 * - 工具调用和结果只保留 kind 为 read_link 的块，其他历史工具块不回传；
 * - 阅读链接结果原样回传，保留 signature：服务端解密后将页面拼回该轮提问末尾；
 */
const toAssistantParam = (
	{ blocks }: AssistantMessage,
	prefix = false,
	thinking = false,
): Extract<MessageParam, { role: 'assistant' }> => {
	const content: AssistantBlockParam[] = [];
	// 成功阅读的网页靠签名恢复正文；缺少有效签名时，调用与结果都不回传。
	const unsignedReadLinks = new Set(
		blocks.flatMap((block) =>
			block.type === 'web_fetch_tool_result' &&
      block.kind === 'read_link' &&
      block.content.type === 'web_fetch_result' &&
      !block.signature?.trim()
				? [block.tool_use_id]
				: [],
		),
	);
	/** 正在拼接的文本块；遇到任何非文本块（含不回传的思考块）就结束 */
	let text: TextBlockParam | null = null;
	for (const block of blocks) {
		// 空思考不改变续写位置，也不应把两段正文隔开，导致后端额外插入空行。
		if (prefix && block.type === 'thinking' && !block.thinking.trim()) {
			continue;
		}
		if (block.type === 'text') {
			if (text) {
				text.text += block.text;
			} else {
				const previous = content.at(-1);
				text = {
					type: 'text',
					text: `${previous?.type === 'text' ? '\n\n' : ''}${block.text}`,
				};
				content.push(text);
			}
			continue;
		}
		text = null;
		if (prefix && thinking && block.type === 'thinking') {
			// 续写保留本轮思考，历史轮次的思考省略。
			const { type, thinking, signature } = block;
			content.push({ type, thinking, signature: signature ?? '' });
		} else if (
			block.type === 'server_tool_use' &&
      block.kind === 'read_link' &&
      !unsignedReadLinks.has(block.id)
		) {
			const { type, id, name, input, kind } = block;
			content.push({ type, id, name, input, kind });
		} else if (
			block.type === 'web_fetch_tool_result' &&
      block.kind === 'read_link' &&
      !unsignedReadLinks.has(block.tool_use_id)
		) {
			content.push(block);
		}
	}
	return {
		role: 'assistant',
		content: content.filter((block) => block.type !== 'text' || block.text !== ''),
	};
};

/** 客户端工具往返中，把本轮 assistant 内容（含 tool_use）按协议回传。 */
export const toToolAssistantParam = (
	blocks: ReplyBlock[],
	thinking: boolean,
): Extract<MessageParam, { role: 'assistant' }> => {
	const content: AssistantBlockParam[] = [];
	for (const block of blocks) {
		if (block.type === 'text') {
			if (block.text) content.push({ type: 'text', text: block.text });
		} else if (block.type === 'thinking') {
			if (thinking && block.thinking.trim()) {
				content.push({ type: 'thinking', thinking: block.thinking, signature: block.signature ?? '' });
			}
		} else if (block.type === 'tool_use') {
			const input =
				block.input !== null && typeof block.input === 'object' && !Array.isArray(block.input)
					? (block.input as Record<string, unknown>)
					: {};
			content.push({ type: 'tool_use', id: block.id, name: block.name, input });
		} else if (block.type === 'server_tool_use' && block.kind === 'read_link') {
			const { type, id, name, input, kind } = block;
			content.push({ type, id, name, input, kind });
		} else if (block.type === 'web_fetch_tool_result' && block.kind === 'read_link') {
			content.push(block);
		}
	}
	return { role: 'assistant', content };
};

/** 回放给模型的单条工具结果上限；更长内容会截断并注明省略的字符数。 */
export const MAX_TOOL_RESULT_CHARS = 12_000;

const truncateToolText = (text: string): string => {
	if (text.length <= MAX_TOOL_RESULT_CHARS) {
		return text;
	}
	const omitted = text.length - MAX_TOOL_RESULT_CHARS;
	return `${text.slice(0, MAX_TOOL_RESULT_CHARS)}\n\n[内容已截断，省略 ${omitted} 个字符]`;
};

export const limitToolResultContent = (
	content: ToolResultContentParam,
): ToolResultContentParam => {
	if (typeof content === 'string') {
		return truncateToolText(content);
	}
	let changed = false;
	const parts = content.map((part) => {
		if (part.type !== 'text') return part;
		const text = truncateToolText(part.text);
		if (text === part.text) return part;
		changed = true;
		return { ...part, text };
	});
	return changed ? parts : content;
};

/** 旧版本可能保存了未截断的客户端工具结果；读取时统一收紧并保留原对象引用以便跳过落盘。 */
export const limitSessionToolResults = (session: Session): Session => {
	let changed = false;
	const messages = session.messages.map((message): Message => {
		if (message.role !== 'assistant') return message;
		let blocksChanged = false;
		const blocks = message.blocks.map((block) => {
			if (block.type !== 'tool_result') return block;
			const content = limitToolResultContent(block.content);
			if (content === block.content) return block;
			blocksChanged = true;
			return { ...block, content };
		});
		if (!blocksChanged) return message;
		changed = true;
		return { ...message, blocks };
	});
	return changed ? { ...session, messages } : session;
};

export const toToolResultParam = (
	toolUseId: string,
	content: ToolResultContentParam,
	isError = false,
): ToolResultBlockParam => ({
	type: 'tool_result',
	tool_use_id: toolUseId,
	content: limitToolResultContent(content),
	...(isError ? { is_error: true } : {}),
});

const isToolInput = (input: unknown): Record<string, unknown> =>
	input !== null && typeof input === 'object' && !Array.isArray(input)
		? (input as Record<string, unknown>)
		: {};

const hasClientToolBlocks = (reply: AssistantMessage) =>
	reply.blocks.some((block) => block.type === 'tool_use' || block.type === 'tool_result');

/**
 * 把含客户端工具调用的历史回复还原为协议消息序列：
 * assistant（text / read_link / tool_use）→ user（tool_result）→ … → assistant（最终正文）。
 * 未完成的工具调用与孤立结果不回传，避免破坏调用配对。
 */
export const toClientToolHistoryMessages = (blocks: ReplyBlock[]): MessageParam[] => {
	const useIds = new Set(
		blocks.flatMap((block) => (block.type === 'tool_use' ? [block.id] : [])),
	);
	const resultIds = new Set(
		blocks.flatMap((block) => (block.type === 'tool_result' ? [block.tool_use_id] : [])),
	);
	const unsignedReadLinks = new Set(
		blocks.flatMap((block) =>
			block.type === 'web_fetch_tool_result' &&
      block.kind === 'read_link' &&
      block.content.type === 'web_fetch_result' &&
      !block.signature?.trim()
				? [block.tool_use_id]
				: [],
		),
	);
	const messages: MessageParam[] = [];
	let assistant: AssistantBlockParam[] = [];
	let results: ToolResultBlockParam[] = [];
	const flushAssistant = () => {
		if (assistant.length > 0) {
			messages.push({ role: 'assistant', content: assistant });
			assistant = [];
		}
	};
	const flushResults = () => {
		if (results.length > 0) {
			messages.push({ role: 'user', content: results });
			results = [];
		}
	};
	for (const block of blocks) {
		if (block.type === 'text') {
			if (!block.text) continue;
			flushResults();
			assistant.push({ type: 'text', text: block.text });
		} else if (block.type === 'tool_use') {
			if (!resultIds.has(block.id)) continue;
			flushResults();
			assistant.push({
				type: 'tool_use',
				id: block.id,
				name: block.name,
				input: isToolInput(block.input),
			});
		} else if (block.type === 'tool_result') {
			if (!useIds.has(block.tool_use_id)) continue;
			flushAssistant();
			results.push(toToolResultParam(block.tool_use_id, block.content, block.is_error ?? false));
		} else if (
			block.type === 'server_tool_use' &&
      block.kind === 'read_link' &&
      !unsignedReadLinks.has(block.id)
		) {
			flushResults();
			const { type, id, name, input, kind } = block;
			assistant.push({ type, id, name, input, kind });
		} else if (
			block.type === 'web_fetch_tool_result' &&
      block.kind === 'read_link' &&
      !unsignedReadLinks.has(block.tool_use_id)
		) {
			flushResults();
			assistant.push(block);
		}
	}
	flushAssistant();
	flushResults();
	return messages;
};

/** 历史中会进入请求上下文的轮次：提问后紧跟可用回答的才保留 */
export const getContextRounds = (history: Message[]): [UserMessage, AssistantMessage][] => {
	const rounds: [UserMessage, AssistantMessage][] = [];
	for (let i = 0; i + 1 < history.length; i++) {
		const [user, reply] = [history[i], history[i + 1]];
		if (user.role === 'user' && isUsableReply(reply)) {
			rounds.push([user, reply]);
			i++;
		}
	}
	return rounds;
};

/**
 * 把会话转成请求的 messages：只保留「提问 + 有回答的回复」成对的轮次，最后接上本轮提问。
 * 失败或没有回答的轮次不进上下文。续写时末尾再带上本轮 assistant。
 */
export const toRequestMessages = (
	history: Message[],
	question: UserMessage,
	prefix?: AssistantMessage,
	thinking = prefix?.thinking ?? false,
	latestReminder?: string,
	replayClientTools = false,
): MessageParam[] => {
	const messages: MessageParam[] = [];
	let previousReminder: string | undefined;
	const appendReminder = (reminder: string | undefined) => {
		// 仅在当前分支首次出现或内容变化时插入快照；缺少快照的消息保持原有内容。
		if (reminder && reminder !== previousReminder) {
			messages.push({ role: 'latest_reminder', content: reminder });
			previousReminder = reminder;
		}
	};
	for (const [user, reply] of getContextRounds(history)) {
		if (!user.content && toFileBlocks(user.files).length === 0) {
			continue;
		}
		appendReminder(reply.latestReminder);
		messages.push(toUserParam(user));
		if (replayClientTools && hasClientToolBlocks(reply)) {
			messages.push(...toClientToolHistoryMessages(reply.blocks));
		} else {
			messages.push(toAssistantParam(reply));
		}
	}
	appendReminder(latestReminder);
	messages.push(toUserParam(question));
	if (prefix?.prefix) {
		const assistant = toAssistantParam(prefix, true, thinking);
		// 没有非空白正文或有效思考时直接重发原问题，避免服务端拒绝空 Prefill。
		if (
			assistant.content.some(
				(block) =>
					(block.type === 'text' && block.text.trim()) ||
          (block.type === 'thinking' && block.thinking.trim()),
			)
		) {
			messages.push(assistant);
		}
	}
	return messages;
};

/** 思考用时（秒），至少 1 秒 */
export const getThinkingSeconds = (startedAt: number, endedAt: number) =>
	Math.max(1, Math.round((endedAt - startedAt) / 1000));
