/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { embeddedHtmlPrompt } from '../embeddedHtmlPrompt.js';
import { intelligentUiPrompt } from '../intelligent-ui/prompt.js';
import { useSettings } from '../settings.js';
import { getStorageName } from '../storage.js';
import { createClientToolGroups, selectClientTools } from '../tools/registry.js';
import { getVisibleMessages } from './branches.js';
import { getContextRounds } from './reply.js';
import type { CreateMessageRequest } from '../api/types.js';
import type {
	AssistantMessage,
	ContextSummary,
	Message,
	ReplyBlock,
	Session,
	UserMessage,
} from './types.js';

/** 每轮聊天都携带的助手身份和交流风格 */
export const SYSTEM_PROMPT = `你是 Miu，Miuno 内置的 AI 助手。像朋友一样聊天，亲切、直率，偶尔俏皮。用用户的语言，倾听时先回应感受。
先说重点，按需展开。少客套，不重复，不确定就直说。
写动态或润色时，保留用户的口吻，直接给成稿。
Miuno 的自定义表情写作 :名称:；读取到实例表情后可在回复中自然使用。`;

/** 阅读链接始终开启，智能搜索开关控制是否另行声明搜索工具（含边想边搜）。 */
export const serverTools = (search: boolean): CreateMessageRequest['tools'] => {
	const tools: CreateMessageRequest['tools'] = [
		{ type: 'deepseek_read_url', name: 'deepseek_read_url' },
	];
	if (search) {
		tools.push({ type: 'deepseek_web_search', name: 'deepseek_web_search' });
	}
	return tools;
};

/** 服务端工具始终可用，客户端工具只附带本次请求命中的分组，避免干扰联网搜索等普通对话。 */
export const requestTools = (
	search: boolean,
	clientTools: CreateMessageRequest['tools'],
): CreateMessageRequest['tools'] => [...serverTools(search), ...clientTools];

export type ContextSettings = {
	search: boolean
	miunoCapabilities: boolean
	miunoRead: boolean
	miunoNotifications: boolean
	miunoSettings: boolean
	miunoEmojis: boolean
	miunoPlugins: boolean
	intelligentUi: boolean
	embeddedHtml: boolean
};

export const buildSystemPrompt = (
	options: { intelligentUi?: boolean; embeddedHtml?: boolean },
	summary?: string,
): string =>
	[
		SYSTEM_PROMPT,
		options.intelligentUi ? intelligentUiPrompt : '',
		options.embeddedHtml ? embeddedHtmlPrompt : '',
		summary ? `以下是较早对话的摘要，供继续对话参考：\n${summary}` : '',
	]
		.filter(Boolean)
		.join('\n\n');

export type ContextCategoryId = 'system' | 'tools' | 'user' | 'reminder' | 'assistant' | 'tool';

export type ContextCategory = {
	id: ContextCategoryId
	tokens: number
};

export type ContextUsage = {
	used: number
	total: number
	percent: number
	categories: ContextCategory[]
	/** 是否来自最近一次请求的真实用量 */
	hasActualUsage: boolean
	sessionId: string | null
	input: number
	cacheWrite: number
	cacheRead: number
	output: number
};

/** 估算文本的 token 数量：ASCII 约 4 字符一个 token，非 ASCII 按每字符一个 token。 */
export const estimateTokens = (text: string): number => {
	if (!text) {
		return 0;
	}
	let ascii = 0;
	let wide = 0;
	for (const char of text) {
		if ((char.codePointAt(0) ?? 0) < 0x80) {
			ascii++;
		} else {
			wide++;
		}
	}
	return Math.ceil(ascii / 4 + wide);
};

const contentText = (content: unknown): string => {
	if (typeof content === 'string') {
		return content;
	}
	return JSON.stringify(content ?? '');
};

const userMessageTokens = (message: UserMessage): number =>
	estimateTokens(message.content) +
	message.files.reduce(
		(sum, file) => sum + estimateTokens(file.text ? `[Document: ${file.name}]\n\n${file.text}` : ''),
		0,
	);

const assistantBlockText = (block: ReplyBlock): number => {
	if (block.type === 'text') {
		return block.isTemplate ? 0 : estimateTokens(block.text);
	}
	if (block.type === 'thinking') {
		return 0;
	}
	if (block.type === 'tool_result') {
		return estimateTokens(contentText(block.content));
	}
	return estimateTokens(JSON.stringify(block));
};

const assistantTokens = (message: AssistantMessage) => {
	let text = 0;
	let tool = 0;
	for (const block of message.blocks) {
		if (block.type === 'text') {
			text += block.isTemplate ? 0 : estimateTokens(block.text);
		} else if (block.type !== 'thinking') {
			tool += assistantBlockText(block);
		}
	}
	return { text, tool };
};

export const activeContextSummary = (
	session: Session | undefined,
): ContextSummary | undefined => {
	const summary = session?.contextSummary;
	if (!summary) {
		return undefined;
	}
	return getVisibleMessages(session!).some((message) => message.id === summary.throughId)
		? summary
		: undefined;
};

/**
 * 将请求历史中已被摘要覆盖的前缀裁掉。
 * history 应是当前分支从开头起的一段前缀；不一致时放弃摘要，避免遗漏或重复上下文。
 */
export const applyContextSummary = (
	session: Session | undefined,
	history: Message[],
): { history: Message[]; summary?: ContextSummary } => {
	const summary = activeContextSummary(session);
	if (!summary || !session) {
		return { history };
	}
	const path = getVisibleMessages(session);
	const throughIndex = path.findIndex((message) => message.id === summary.throughId);
	if (throughIndex < 0) {
		return { history };
	}
	const covered = Math.min(history.length, throughIndex + 1);
	for (let index = 0; index < covered; index++) {
		if (history[index]?.id !== path[index]?.id) {
			return { history };
		}
	}
	return { history: history.slice(covered), summary };
};

const toTokens = (text: string) => estimateTokens(text);

const contextTools = (settings: ContextSettings) => {
	const groups = createClientToolGroups({
		miunoRead: settings.miunoCapabilities && settings.miunoRead,
		miunoNotifications: settings.miunoCapabilities && settings.miunoNotifications,
		miunoSettings: settings.miunoCapabilities && settings.miunoSettings,
		miunoEmojis: settings.miunoCapabilities && settings.miunoEmojis,
		miunoPlugins: settings.miunoCapabilities && settings.miunoPlugins,
	});
	const selected = selectClientTools(groups);
	return requestTools(settings.search, selected.tools);
};

/**
 * 估算当前会话的上下文占用。
 * 有摘要时只统计摘要之后的对话；分类数值为估算，存在真实用量时按比例缩放使总和一致。
 */
export const computeContextUsage = (session: Session | undefined): ContextUsage => {
	const settings = useSettings.getState();
	const summary = activeContextSummary(session);
	const path = session ? getVisibleMessages(session) : [];
	const throughIndex = summary ? path.findIndex((message) => message.id === summary.throughId) : -1;
	const remaining = throughIndex >= 0 ? path.slice(throughIndex + 1) : path;

	const categories: Record<ContextCategoryId, number> = {
		system: toTokens(buildSystemPrompt(settings)),
		tools: toTokens(JSON.stringify(contextTools(settings))),
		user: 0,
		reminder: 0,
		assistant: summary ? toTokens(summary.text) + 32 : 0,
		tool: 0,
	};

	let previousReminder: string | undefined;
	for (const [user, reply] of getContextRounds(remaining)) {
		categories.user += userMessageTokens(user);
		const counts = assistantTokens(reply);
		categories.assistant += counts.text;
		categories.tool += counts.tool;
		if (reply.latestReminder && reply.latestReminder !== previousReminder) {
			previousReminder = reply.latestReminder;
			categories.reminder += toTokens(reply.latestReminder);
		}
	}

	let actual: { input: number; cacheWrite: number; cacheRead: number; output: number } | undefined;
	for (let index = remaining.length - 1; index >= 0; index--) {
		const message = remaining[index];
		if (message?.role === 'assistant' && message.usage) {
			actual = {
				input: message.usage.input_tokens,
				cacheWrite: message.usage.cache_creation_input_tokens,
				cacheRead: message.usage.cache_read_input_tokens,
				output: message.usage.output_tokens,
			};
			break;
		}
	}

	const rawSum = Object.values(categories).reduce((sum, value) => sum + value, 0);
	const actualUsed = actual
		? actual.input + actual.cacheWrite + actual.cacheRead + actual.output
		: 0;
	const used = actual ? actualUsed : rawSum;
	const items: ContextCategory[] = (
		['system', 'tools', 'user', 'reminder', 'assistant', 'tool'] as const
	).map((id) => ({
		id,
		tokens: actual && rawSum > 0 ? Math.round((categories[id] * actualUsed) / rawSum) : categories[id],
	}));
	if (actual && rawSum > 0) {
		const scaledSum = items.reduce((sum, item) => sum + item.tokens, 0);
		const last = items[items.length - 1];
		if (last) {
			last.tokens += actualUsed - scaledSum;
		}
	}

	const total = settings.contextWindow;
	return {
		used,
		total,
		percent: total > 0 ? Math.min(100, Math.round((used / total) * 100)) : 0,
		categories: items,
		hasActualUsage: actual !== undefined,
		sessionId: session?.id ?? null,
		input: actual?.input ?? 0,
		cacheWrite: actual?.cacheWrite ?? 0,
		cacheRead: actual?.cacheRead ?? 0,
		output: actual?.output ?? 0,
	};
};

const promptKey = (sessionId: string) => `${getStorageName()}:context-compress-prompt:${sessionId}`;

export const shouldPromptCompression = (sessionId: string): boolean => {
	try {
		return localStorage.getItem(promptKey(sessionId)) === null;
	} catch {
		return true;
	}
};

export const markCompressionPrompted = (sessionId: string) => {
	try {
		localStorage.setItem(promptKey(sessionId), '1');
	} catch {
		// 存储不可用时仅本次会话提示
	}
};

export const clearCompressionPrompted = (sessionId: string) => {
	try {
		localStorage.removeItem(promptKey(sessionId));
	} catch {
		// 忽略存储错误
	}
};
